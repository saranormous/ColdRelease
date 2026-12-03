package recovery

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata/trustedmetadata"
)

const stateFile = "state.json"

type state struct {
	Policy      Policy            `json:"policy"`
	Metadata    map[string][]byte `json:"metadata"`
	LastChecked time.Time         `json:"last_checked"`
	Sequence    int64             `json:"sequence"`
	SHA512      string            `json:"sha512"`
}

// Status reports the local checkpoint. Verify must succeed to authorize an image.
type Status struct {
	Policy      Policy    `json:"policy"`
	RootVersion int64     `json:"root_version"`
	RootExpires time.Time `json:"root_expires"`
	LastChecked time.Time `json:"last_checked"`
	Sequence    int64     `json:"last_verified_sequence,omitempty"`
	SHA512      string    `json:"last_verified_sha512,omitempty"`
}

// Init provisions a new state directory from an independently authenticated kit.
func Init(kitDir, stateDir string) error {
	kit, err := os.OpenRoot(kitDir)
	if err != nil {
		return fmt.Errorf("open trust kit: %w", err)
	}
	defer kit.Close()

	policyBytes, err := readLimited(kit, "policy.json", 4096)
	if err != nil {
		return fmt.Errorf("read trust kit policy: %w", err)
	}
	var s state
	if err := decodeDocument(policyBytes, &s.Policy, "version", "project", "target", "minimum_sequence"); err != nil {
		return fmt.Errorf("read trust kit policy: %w", err)
	}
	if err := s.Policy.validate(); err != nil {
		return err
	}
	root, err := readLimited(kit, "root.json", metadataLimit)
	if err != nil {
		return fmt.Errorf("read trust kit root: %w", err)
	}
	if _, err := checkRoot(root); err != nil {
		return err
	}
	if _, err := trustedmetadata.New(root); err != nil {
		return fmt.Errorf("authenticate provisioned root against its configured threshold: %w", err)
	}
	s.Metadata = map[string][]byte{"root.json": root}
	if err := os.Mkdir(stateDir, 0700); err != nil {
		return fmt.Errorf("create new state directory (choose an unused path): %w", err)
	}
	if err := s.save(stateDir); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	if err := syncDir(filepath.Dir(filepath.Clean(stateDir))); err != nil {
		return fmt.Errorf("sync state directory entry: %w", err)
	}
	return nil
}

// Lock the state directory itself so no lock file can be deleted or replaced.
// The directory and its parent are part of the operator's trusted environment.
func openState(dir string) (*os.File, state, error) {
	var s state
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, s, fmt.Errorf("open private state directory (restore from an authenticated kit if lost): %w", err)
	}
	lock := os.NewFile(uintptr(fd), dir)
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, s, fmt.Errorf("lock state (retry after any other ColdRelease command finishes): %w", err)
	}
	err = s.load(dir, fd)
	if err != nil {
		lock.Close()
		return nil, s, fmt.Errorf("read trusted state: %w", err)
	}
	return lock, s, nil
}

func (s *state) load(dir string, fd int) error {
	var info syscall.Stat_t
	if err := syscall.Fstat(fd, &info); err != nil {
		return err
	}
	if info.Uid != uint32(os.Geteuid()) || info.Mode&0077 != 0 {
		return errors.New("state directory must belong to you and have mode 0700")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	raw, err := readLimited(root, stateFile, 6*metadataLimit)
	if err != nil {
		return err
	}
	if err := decodeJSON(raw, s); err != nil {
		return err
	}
	if err := s.Policy.validate(); err != nil {
		return err
	}
	for _, data := range s.Metadata {
		if len(data) > metadataLimit {
			return errors.New("stored TUF metadata exceeds limit")
		}
	}
	if s.Sequence != 0 || s.SHA512 != "" {
		digest, err := hex.DecodeString(s.SHA512)
		if err != nil || len(digest) != 64 || s.Sequence < s.Policy.MinimumSequence || s.Sequence > maxSequence || s.LastChecked.IsZero() {
			return errors.New("invalid verification checkpoint")
		}
	}
	return nil
}

func (s state) save(dir string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return replaceFile(dir, stateFile, data)
}

func Inspect(dir string) (Status, error) {
	lock, s, err := openState(dir)
	if err != nil {
		return Status{}, err
	}
	defer lock.Close()
	root, err := checkRoot(s.Metadata["root.json"])
	if err != nil {
		return Status{}, err
	}
	return Status{
		Policy: s.Policy, RootVersion: root.Signed.Version, RootExpires: root.Signed.Expires.UTC(),
		LastChecked: s.LastChecked, Sequence: s.Sequence, SHA512: s.SHA512,
	}, nil
}
