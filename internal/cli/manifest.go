package cli

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/riidii-md/pakuvalnia-go/internal/manifest"
)

func loadManifest(root, file string) (string, manifest.ManifestV1, error) {
	var m manifest.ManifestV1
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", m, manifest.Invalid("root", "cannot resolve checkout")
	}
	resolvedRoot, err = filepath.Abs(resolvedRoot)
	if err != nil {
		return "", m, manifest.Invalid("root", "cannot resolve checkout")
	}
	if filepath.IsAbs(file) || strings.Contains(file, "\\") {
		return "", m, manifest.Invalid("manifest", "must be a checkout-relative file")
	}
	for _, part := range strings.Split(file, "/") {
		if part == ".." {
			return "", m, manifest.Invalid("manifest", "parent traversal is not supported")
		}
	}
	filename, err := filepath.EvalSymlinks(filepath.Join(resolvedRoot, file))
	if err != nil {
		return "", m, manifest.Invalid("manifest", "cannot resolve manifest file")
	}
	rel, err := filepath.Rel(resolvedRoot, filename)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", m, manifest.Invalid("manifest", "file escapes checkout")
	}
	checkout, err := os.OpenRoot(resolvedRoot)
	if err != nil {
		return "", m, manifest.Invalid("root", "cannot open checkout")
	}
	defer checkout.Close()
	info, err := checkout.Stat(rel)
	if err != nil || !info.Mode().IsRegular() {
		return "", m, manifest.Invalid("manifest", "must be a regular file inside checkout")
	}
	f, err := checkout.Open(rel)
	if err != nil {
		return "", m, manifest.Invalid("manifest", "cannot open manifest file")
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", m, manifest.Invalid("manifest", "must be a regular file")
	}
	m, err = manifest.LoadManifest(f)
	return resolvedRoot, m, err
}
