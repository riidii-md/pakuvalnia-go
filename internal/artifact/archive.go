package artifact

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"debug/buildinfo"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"unicode"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
	"github.com/riidii-md/pakuvalnia-go/internal/releaseplan"
)

const maxEntryBytes = 128 * 1024 * 1024
const maxUnpackedBytes = 512 * 1024 * 1024

func invalid(field, message string) error {
	return &manifest.Diagnostic{Code: "invalid_artifact", Field: field, Message: message}
}

type entry struct {
	name string
	mode fs.FileMode
	data []byte
}

func safeName(name string) bool {
	trimmed := strings.TrimSuffix(name, "/")
	return trimmed != "" && !path.IsAbs(name) && !strings.ContainsAny(name, "\\:") && strings.IndexFunc(name, unicode.IsControl) < 0 && path.Clean(trimmed) == trimmed && trimmed != ".." && !strings.HasPrefix(trimmed, "../")
}

func walkArchive(filename, format string, visit func(entry) error) error {
	seen := map[string]bool{}
	var total int64
	consume := func(name string, mode fs.FileMode, size int64, r io.Reader) error {
		if !safeName(name) {
			return invalid("archive.path", "unsafe or noncanonical archive path")
		}
		name = strings.TrimSuffix(name, "/")
		if seen[name] {
			return invalid("archive.entry", "duplicate archive entry")
		}
		seen[name] = true
		if len(seen) > 10000 || size < 0 || size > maxEntryBytes || total+size > maxUnpackedBytes {
			return invalid("archive.entry", "archive limits exceeded")
		}
		total += size
		if !mode.IsRegular() && !mode.IsDir() || mode&(fs.ModeSetuid|fs.ModeSetgid) != 0 {
			return invalid("archive.entry", "only regular files and directories are supported")
		}
		var data []byte
		if mode.IsRegular() {
			var err error
			data, err = io.ReadAll(io.LimitReader(r, size+1))
			if err != nil || int64(len(data)) != size {
				return invalid("archive.entry", "truncated or unreadable archive entry")
			}
		}
		return visit(entry{name: name, mode: mode, data: data})
	}
	if format == "zip" {
		r, err := zip.OpenReader(filename)
		if err != nil {
			return invalid("archive", "invalid zip archive")
		}
		defer r.Close()
		for _, file := range r.File {
			if file.UncompressedSize64 > maxEntryBytes {
				return invalid("archive.entry", "archive limits exceeded")
			}
			reader, err := file.Open()
			if err != nil {
				return invalid("archive.entry", "cannot read zip entry")
			}
			err = consume(file.Name, file.Mode(), int64(file.UncompressedSize64), reader)
			closeErr := reader.Close()
			if err != nil {
				return err
			}
			if closeErr != nil {
				return invalid("archive.entry", "invalid zip checksum")
			}
		}
		return nil
	}
	f, err := os.Open(filename)
	if err != nil {
		return invalid("archive", "cannot read archive")
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		return invalid("archive", "invalid gzip archive")
	}
	defer g.Close()
	r := tar.NewReader(g)
	for {
		h, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return invalid("archive", "invalid tar archive")
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			if h.Name != "pax_global_header" || h.Size > 4096 {
				return invalid("archive.entry", "invalid global archive header")
			}
			continue
		}
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA && h.Typeflag != tar.TypeDir {
			if !safeName(h.Name) {
				return invalid("archive.path", "unsafe archive path")
			}
			return invalid("archive.entry", "links and special files are not supported")
		}
		if err := consume(h.Name, h.FileInfo().Mode(), h.Size, r); err != nil {
			return err
		}
	}
	n, err := io.Copy(io.Discard, io.LimitReader(g, maxEntryBytes+1))
	if err != nil {
		return invalid("archive", "invalid gzip checksum")
	}
	if n > maxEntryBytes || total+n > maxUnpackedBytes {
		return invalid("archive.entry", "archive limits exceeded after tar end marker")
	}
	return nil
}

func inspectArchive(filename string, target releaseplan.Target, plan releaseplan.ReleasePlan) ([]byte, error) {
	name := plan.Build.Binary
	if target.OS == "windows" {
		name += ".exe"
	}
	var binary []byte
	err := walkArchive(filename, target.Format, func(e entry) error {
		if e.mode.IsDir() {
			return invalid("archive.entry", "executable archives must not contain directories")
		}
		switch e.name {
		case name:
			if target.OS != "windows" && e.mode.Perm()&0111 == 0 {
				return invalid("archive.mode", "Unix binary must be executable")
			}
			if err := inspectBinary(e.data, target); err != nil {
				return err
			}
			binary = e.data
		case "LICENSE", "README.md":
		default:
			return invalid("archive.entry", "unexpected executable archive entry")
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if binary == nil {
		return nil, invalid("archive.binary", "expected binary is missing")
	}
	return binary, nil
}

func inspectBinary(data []byte, target releaseplan.Target) error {
	reader := bytes.NewReader(data)
	validMachine := false
	switch target.OS {
	case "linux":
		f, err := elf.NewFile(reader)
		if err == nil {
			defer f.Close()
			validMachine = target.Arch == "amd64" && f.Machine == elf.EM_X86_64 || target.Arch == "arm64" && f.Machine == elf.EM_AARCH64
		}
	case "darwin":
		f, err := macho.NewFile(reader)
		if err == nil {
			defer f.Close()
			validMachine = target.Arch == "amd64" && f.Cpu == macho.CpuAmd64 || target.Arch == "arm64" && f.Cpu == macho.CpuArm64
		}
	case "windows":
		f, err := pe.NewFile(reader)
		if err == nil {
			defer f.Close()
			validMachine = target.Arch == "amd64" && f.Machine == pe.IMAGE_FILE_MACHINE_AMD64 || target.Arch == "arm64" && f.Machine == pe.IMAGE_FILE_MACHINE_ARM64
		}
	}
	if !validMachine {
		return invalid("archive.binary", "binary format or architecture does not match target")
	}
	info, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil {
		return invalid("archive.binary", "Go build information is missing")
	}
	settings := map[string]string{}
	for _, s := range info.Settings {
		settings[s.Key] = s.Value
	}
	if settings["GOOS"] != target.OS || settings["GOARCH"] != target.Arch || settings["CGO_ENABLED"] != "0" {
		return invalid("archive.binary", "Go target or CGO policy does not match")
	}
	return nil
}

func inspectSource(filename string, plan releaseplan.ReleasePlan) error {
	prefix := plan.Project.Name + "_" + strings.TrimPrefix(plan.Version.Tag, "v")
	mainDir := path.Join(prefix, plan.Build.Main)
	module, main := false, false
	err := walkArchive(filename, "tar.gz", func(e entry) error {
		if e.name != prefix && !strings.HasPrefix(e.name, prefix+"/") {
			return invalid("source", "unexpected source archive prefix")
		}
		if e.name == prefix+"/go.mod" && e.mode.IsRegular() {
			module = true
		}
		if e.mode.IsRegular() && path.Dir(e.name) == mainDir && strings.HasSuffix(e.name, ".go") {
			main = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !module || !main {
		return invalid("source", "source archive lacks module or main package files")
	}
	return nil
}
