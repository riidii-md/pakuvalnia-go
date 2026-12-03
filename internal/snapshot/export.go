package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"

	"github.com/riidii-md/pakuvalnia-go/internal/artifact"
)

func copyArtifact(source, destination *os.Root, item artifact.Artifact) error {
	info, err := source.Lstat(item.Name)
	if err != nil || !info.Mode().IsRegular() || item.Size < 0 || info.Size() != item.Size {
		return errors.New("verified artifact changed before export")
	}
	input, err := source.Open(item.Name)
	if err != nil {
		return errors.New("cannot open contained artifact")
	}
	defer input.Close()
	info, err = input.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != item.Size {
		return errors.New("verified artifact changed while opening")
	}
	file, err := destination.OpenFile(item.Name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return errors.New("cannot create artifact without overwriting")
	}
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(file, hash), io.LimitReader(input, item.Size+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || n != item.Size || hex.EncodeToString(hash.Sum(nil)) != item.SHA256 {
		return errors.New("exported artifact does not match verified inventory")
	}
	return nil
}
