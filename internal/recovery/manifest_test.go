package recovery

import (
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestDescribeImageUsesVerifierManifest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actual image.img")
	image := []byte("provider fixture\n")
	must(t, os.WriteFile(path, image, 0600))

	manifest, err := DescribeImage("example-recovery", 7, path, "recovery.img")
	must(t, err)
	expected := fmt.Sprintf("%x", sha512.Sum512(image))
	data, err := json.Marshal(manifest)
	must(t, err)
	parsed, err := parseRelease(data, Policy{Project: "example-recovery", MinimumSequence: 7, Target: "recovery.img"})
	must(t, err)
	if parsed != manifest || manifest.SHA512 != expected {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
}

func TestDescribeImageRejectsInvalidIdentityAndSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "recovery.img")
	must(t, os.WriteFile(path, nil, 0600))

	_, err := DescribeImage("example-recovery", 1, path, "")
	requireError(t, err, "image size")
	must(t, os.WriteFile(path, []byte("image"), 0600))
	_, err = DescribeImage("example-recovery", 1, path, "coldrelease.json")
	requireError(t, err, "single image filename")
	_, err = DescribeImage("bad project", 1, path, "")
	requireError(t, err, "project name")
	_, err = DescribeImage("example-recovery", maxSequence+1, path, "")
	requireError(t, err, "release sequence")
	directory := filepath.Dir(path)
	_, err = DescribeImage("example-recovery", 1, directory, "")
	requireError(t, err, "regular file")
	defaultTarget, err := DescribeImage("example-recovery", 1, path, "")
	must(t, err)
	if defaultTarget.Target != "recovery.img" {
		t.Fatalf("default target %q does not match image basename", defaultTarget.Target)
	}
}
