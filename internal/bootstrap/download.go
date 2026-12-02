package bootstrap

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxDownloadBytes = 512 * 1024 * 1024
const maxExecutableBytes = 256 * 1024 * 1024

func allowedURL(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && (u.Hostname() == "github.com" || strings.HasSuffix(u.Hostname(), ".githubusercontent.com"))
}

func downloadTool(ctx context.Context, client *http.Client, source, digest, destination, binary string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil || !allowedURL(request.URL) {
		return errors.New("unsupported public tool download URL")
	}
	if bytes, err := hex.DecodeString(digest); err != nil || len(bytes) != 32 {
		return errors.New("invalid pinned download checksum")
	}
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}
	bounded := *client
	bounded.CheckRedirect = func(request *http.Request, via []*http.Request) error {
		if len(via) > 10 || !allowedURL(request.URL) {
			return errors.New("unsupported tool download redirect")
		}
		return nil
	}
	response, err := bounded.Do(request)
	if err != nil {
		return errors.New("public tool download failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > maxDownloadBytes {
		return errors.New("public tool download returned an error or oversized response")
	}
	file, err := os.CreateTemp(filepath.Dir(destination), ".pakuvalnia-download-")
	if err != nil {
		return errors.New("cannot create private download")
	}
	defer os.Remove(file.Name())
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(response.Body, maxDownloadBytes+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || n > maxDownloadBytes || hex.EncodeToString(hash.Sum(nil)) != digest {
		return errors.New("download does not match pinned SHA-256")
	}
	if strings.HasSuffix(source, ".zip") {
		archive, err := zip.OpenReader(file.Name())
		if err != nil {
			return errors.New("invalid tool zip")
		}
		defer archive.Close()
		for _, entry := range archive.File {
			if entry.Name == binary {
				if !entry.Mode().IsRegular() || entry.UncompressedSize64 > maxExecutableBytes {
					return errors.New("tool archive binary is not a bounded regular file")
				}
				r, err := entry.Open()
				if err != nil {
					return errors.New("cannot read tool binary")
				}
				defer r.Close()
				return writeExecutable(destination, r, int64(entry.UncompressedSize64))
			}
		}
	} else {
		f, err := os.Open(file.Name())
		if err != nil {
			return errors.New("cannot read verified download")
		}
		defer f.Close()
		compressed, err := gzip.NewReader(f)
		if err != nil {
			return errors.New("invalid tool gzip")
		}
		defer compressed.Close()
		archive := tar.NewReader(compressed)
		for {
			entry, err := archive.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return errors.New("invalid tool tar")
			}
			if entry.Name == binary {
				if entry.Typeflag != tar.TypeReg || entry.Size < 0 || entry.Size > maxExecutableBytes {
					return errors.New("tool archive binary is not a bounded regular file")
				}
				return writeExecutable(destination, archive, entry.Size)
			}
		}
	}
	return errors.New("verified archive lacks expected tool binary")
}

func writeExecutable(destination string, r io.Reader, size int64) error {
	file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return errors.New("cannot install tool without overwriting existing file")
	}
	n, copyErr := io.Copy(file, io.LimitReader(r, size+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || n != size {
		return errors.New("cannot write complete verified tool")
	}
	return nil
}
