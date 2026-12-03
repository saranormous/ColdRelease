package recovery

import (
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// DescribeImage creates an unsigned manifest to submit to the TUF publisher
// alongside the same image. It never reads or creates a signing key.
func DescribeImage(project string, sequence int64, path, target string) (Manifest, error) {
	if !projectName.MatchString(project) {
		return Manifest{}, errors.New("invalid project name (use lowercase letters, digits, dots, underscores or hyphens)")
	}
	if sequence < 1 || sequence > maxSequence {
		return Manifest{}, fmt.Errorf("release sequence must be between 1 and %d", maxSequence)
	}
	name := filepath.Base(path)
	if target == "" {
		target = name
	}
	if !validImageName(target) {
		return Manifest{}, errors.New("target must be a single image filename distinct from coldrelease.json")
	}

	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return Manifest{}, fmt.Errorf("open image directory: %w", err)
	}
	defer dir.Close()
	file, err := openRegular(dir, name)
	if err != nil {
		return Manifest{}, fmt.Errorf("open image: %w", err)
	}
	defer file.Close()

	before, err := file.Stat()
	if err != nil {
		return Manifest{}, fmt.Errorf("read image size: %w", err)
	}
	if before.Size() < 1 || before.Size() > imageLimit {
		return Manifest{}, errors.New("image size must be between 1 byte and 16 GiB")
	}
	hasher := sha512.New()
	read, err := io.Copy(hasher, io.LimitReader(file, before.Size()+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("hash image: %w", err)
	}
	after, err := file.Stat()
	if err != nil {
		return Manifest{}, fmt.Errorf("check image after hashing: %w", err)
	}
	if read != before.Size() || after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		return Manifest{}, errors.New("image changed while hashing; retry with a finished build artifact")
	}
	return Manifest{Project: project, Sequence: sequence, Target: target, SHA512: hex.EncodeToString(hasher.Sum(nil))}, nil
}
