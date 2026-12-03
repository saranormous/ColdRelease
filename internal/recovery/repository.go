package recovery

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
	"github.com/theupdateframework/go-tuf/v2/metadata/config"
	"github.com/theupdateframework/go-tuf/v2/metadata/updater"
)

const metadataURL = "https://offline.invalid/metadata/"

var metadataName = regexp.MustCompile(`^(?:[1-9][0-9]*\.)?root\.json$|^(?:[1-9][0-9]*\.)?(?:snapshot|targets)\.json$|^timestamp\.json$`)

type localRepository struct {
	root       *os.Root
	reachedEnd bool
}

// DownloadFile implements go-tuf's fetcher entirely via the supplied filesystem.
// The synthetic URL is an address within that filesystem.
func (repo *localRepository) DownloadFile(address string, limit int64, _ time.Duration) ([]byte, error) {
	name, ok := bytes.CutPrefix([]byte(address), []byte(metadataURL))
	if !ok || !metadataName.Match(name) {
		return nil, fmt.Errorf("unexpected repository metadata address %q", address)
	}
	path := "metadata/" + string(name)
	if limit <= 0 || limit > metadataLimit {
		return nil, fmt.Errorf("%s requests an unsupported metadata size", path)
	}
	isRoot := bytes.HasSuffix(name, []byte(".root.json"))
	data, err := readLimited(repo.root, path, limit)
	if errors.Is(err, os.ErrNotExist) {
		if isRoot {
			repo.reachedEnd = true
		}
		return nil, &metadata.ErrDownloadHTTP{StatusCode: http.StatusNotFound, URL: path}
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if isRoot {
		if _, err := checkRoot(data); err != nil {
			return nil, fmt.Errorf("reject candidate %s: %w", path, err)
		}
	}
	return data, nil
}

// refresh moves go-tuf's trusted cache through a private working directory.
// Keep newly authenticated metadata even when the mirror has withheld later
// files or the image is invalid. This preserves observed root revocations.
func refresh(repo *localRepository, dir string, s *state, checked time.Time) (*updater.Updater, error) {
	if _, err := checkRoot(s.Metadata["root.json"]); err != nil {
		return nil, err
	}
	working, err := os.MkdirTemp(dir, ".tuf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(working)
	for _, name := range roleFiles {
		if data := s.Metadata[name]; len(data) > 0 {
			if err := os.WriteFile(filepath.Join(working, name), data, 0600); err != nil {
				return nil, err
			}
		}
	}
	cfg, err := config.New(metadataURL, s.Metadata["root.json"])
	if err != nil {
		return nil, err
	}
	cfg.Fetcher = repo
	cfg.LocalMetadataDir = working
	cfg.LocalTargetsDir = working
	cfg.MaxRootRotations = 32
	cfg.RootMaxLength = metadataLimit
	cfg.TimestampMaxLength = metadataLimit
	cfg.SnapshotMaxLength = metadataLimit
	cfg.TargetsMaxLength = metadataLimit
	client, err := updater.New(cfg)
	if err != nil {
		return nil, err
	}

	refreshErr := client.Refresh()
	changed := false
	for _, name := range roleFiles {
		data, err := os.ReadFile(filepath.Join(working, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, errors.Join(refreshErr, err)
		}
		if !bytes.Equal(data, s.Metadata[name]) {
			s.Metadata[name] = data
			changed = true
		}
	}
	if changed || refreshErr == nil {
		s.LastChecked = checked
		if err := s.save(dir); err != nil {
			return nil, fmt.Errorf("persist authenticated metadata: %w", err)
		}
	}
	if refreshErr != nil {
		err := fmt.Errorf("verify TUF metadata (check the source and trusted clock): %w", refreshErr)
		// go-tuf also writes the private working cache during Refresh.
		prefix := working + string(os.PathSeparator)
		var pathErr *os.PathError
		var linkErr *os.LinkError
		if (errors.As(refreshErr, &pathErr) && strings.HasPrefix(pathErr.Path, prefix)) ||
			(errors.As(refreshErr, &linkErr) && strings.HasPrefix(linkErr.New, prefix)) {
			return nil, err
		}
		return nil, mirrorRejection{err}
	}
	if !repo.reachedEnd {
		return nil, errors.New("root rotation limit reached; retry to continue from the saved root")
	}
	return client, nil
}
