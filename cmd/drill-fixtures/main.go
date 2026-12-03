// drill-fixtures generates disposable exercise data. It never stores signing keys.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"coldrelease/internal/testrepo"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "Usage: drill-fixtures NEW_DIR")
		os.Exit(2)
	}
	if err := generate(os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "drill-fixtures: %v\n", err)
		os.Exit(1)
	}
}

func generate(dir string) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	now := time.Now().UTC()
	repo, err := testrepo.New(now.Add(365 * 24 * time.Hour))
	if err != nil {
		return err
	}
	if err := repo.WriteKit(filepath.Join(dir, "kit"), 2); err != nil {
		return err
	}
	for _, example := range []struct {
		name     string
		sequence int64
		expiry   time.Time
	}{
		{"current", 2, now.Add(24 * time.Hour)},
		{"tampered", 2, now.Add(24 * time.Hour)},
		{"old", 1, now.Add(24 * time.Hour)},
		{"expired", 2, now.Add(-time.Hour)},
	} {
		path, err := repo.WriteRelease(filepath.Join(dir, example.name), testrepo.Release{
			Version: example.sequence, Sequence: example.sequence, Expires: example.expiry, Image: []byte(testrepo.Data),
		})
		if err != nil {
			return err
		}
		if example.name == "tampered" {
			image := []byte(testrepo.Data)
			image[0] = 'X'
			if err := os.WriteFile(path, image, 0600); err != nil {
				return err
			}
		}
	}
	return nil
}
