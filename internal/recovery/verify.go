package recovery

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

type Receipt struct {
	Project     string    `json:"project"`
	Sequence    int64     `json:"sequence"`
	SHA512      string    `json:"sha512"`
	Size        int64     `json:"size"`
	Path        string    `json:"path"`
	RootVersion int64     `json:"root_version"`
	Expires     time.Time `json:"metadata_expires"`
}

// Verify authenticates one image and gives the operator a path to the
// verified copy only after the durable release checkpoint is in place.
func Verify(stateDir, repoDir string) (Receipt, error) {
	return VerifyMirrors(stateDir, []string{repoDir}, 0, nil)
}

// A mirror rejection permits another candidate. Local state, clock, and
// publication errors stop the entire operation.
type mirrorRejection struct{ error }

func (e mirrorRejection) Unwrap() error { return e.error }

// VerifyMirrors tries local repositories in order under one state lock.
// minimumSequence is an optional additional floor for this invocation.
// onFallback runs before trying another repository after a candidate rejection.
func VerifyMirrors(stateDir string, repos []string, minimumSequence int64, onFallback func(string, error)) (Receipt, error) {
	var receipt Receipt
	if len(repos) == 0 {
		return receipt, errors.New("at least one repository is required")
	}
	if minimumSequence < 0 || minimumSequence > maxSequence {
		return receipt, fmt.Errorf("minimum sequence must be between 0 and %d", maxSequence)
	}
	dir, err := filepath.Abs(stateDir)
	if err != nil {
		return receipt, err
	}
	lock, s, err := openState(dir)
	if err != nil {
		return receipt, err
	}
	defer lock.Close()

	var lastErr error
	for i, repoDir := range repos {
		receipt, err := verifyMirror(dir, repoDir, &s, minimumSequence)
		if err == nil {
			return receipt, nil
		}
		var rejection mirrorRejection
		if !errors.As(err, &rejection) || len(repos) == 1 {
			return Receipt{}, err
		}
		lastErr = fmt.Errorf("repository %q: %w", repoDir, err)
		if onFallback != nil && i+1 < len(repos) {
			onFallback(repoDir, err)
		}
	}
	return Receipt{}, lastErr
}

func verifyMirror(dir, repoDir string, s *state, minimumSequence int64) (Receipt, error) {
	var receipt Receipt
	checked := time.Now().UTC()
	if checked.Before(s.LastChecked) {
		return receipt, errors.New("clock moved backwards since the last verification; establish trusted time before retrying")
	}
	bundle, err := os.OpenRoot(repoDir)
	if err != nil {
		return receipt, mirrorRejection{fmt.Errorf("open repository: %w", err)}
	}
	defer bundle.Close()
	client, err := refresh(&localRepository{root: bundle}, dir, s, checked)
	if err != nil {
		return receipt, err
	}

	trusted := client.GetTrustedMetadataSet()
	if trusted.Targets[metadata.TARGETS].Signed.Delegations != nil {
		return receipt, mirrorRejection{errors.New("recovery repositories must publish the image in top-level targets without delegations")}
	}
	targets := client.GetTopLevelTargets()
	target := targets[s.Policy.Target]
	if target == nil {
		return receipt, mirrorRejection{fmt.Errorf("top-level targets does not contain %q", s.Policy.Target)}
	}
	manifest := targets[releaseName]
	if manifest == nil {
		return receipt, mirrorRejection{fmt.Errorf("top-level targets does not contain %q", releaseName)}
	}
	consistent := trusted.Root.Signed.ConsistentSnapshot
	info, err := readRelease(bundle, manifest, s.Policy, consistent)
	if err != nil {
		return receipt, mirrorRejection{err}
	}
	if info.Sequence < s.Sequence {
		return receipt, mirrorRejection{fmt.Errorf("release rollback: sequence %d is below previously verified sequence %d", info.Sequence, s.Sequence)}
	}
	if info.Sequence < minimumSequence {
		return receipt, mirrorRejection{fmt.Errorf("release sequence %d is below requested minimum %d", info.Sequence, minimumSequence)}
	}

	file, digest, err := stageImage(bundle, dir, s.Policy.Target, target, consistent)
	if err != nil {
		return receipt, err
	}
	defer os.Remove(file)
	if info.SHA512 != digest {
		return receipt, mirrorRejection{errors.New("image SHA-512 digest differs from the authenticated release manifest")}
	}
	expires := earliest(trusted.Root.Signed.Expires, trusted.Timestamp.Signed.Expires,
		trusted.Snapshot.Signed.Expires, trusted.Targets[metadata.TARGETS].Signed.Expires)
	finished := time.Now().UTC()
	if finished.Before(checked) {
		return receipt, errors.New("trusted clock moved backwards during image verification")
	}
	if !finished.Before(expires) {
		return receipt, mirrorRejection{errors.New("metadata expired during image verification")}
	}
	if info.Sequence == s.Sequence && digest != s.SHA512 {
		return receipt, mirrorRejection{fmt.Errorf("release sequence %d was already used for different image bytes", info.Sequence)}
	}
	s.Sequence = info.Sequence
	s.SHA512 = digest
	s.LastChecked = finished
	if err := s.save(dir); err != nil {
		return receipt, fmt.Errorf("persist release checkpoint: %w", err)
	}

	verifiedPath := filepath.Join(dir, "verified-"+digest+".img")
	if err := os.Rename(file, verifiedPath); err != nil {
		return receipt, fmt.Errorf("publish verified image (retry with the same release): %w", err)
	}
	if err := syncDir(dir); err != nil {
		return receipt, fmt.Errorf("sync verified image: %w", err)
	}
	return Receipt{
		Project: info.Project, Sequence: info.Sequence, SHA512: digest, Size: target.Length,
		Path: verifiedPath, RootVersion: trusted.Root.Signed.Version, Expires: expires,
	}, nil
}

func readRelease(bundle *os.Root, manifest *metadata.TargetFiles, policy Policy, consistent bool) (Manifest, error) {
	if manifest.Length < 1 || manifest.Length > 4096 {
		return Manifest{}, errors.New("signed release manifest must be between 1 and 4096 bytes")
	}
	if err := validateHashes(manifest.Hashes); err != nil {
		return Manifest{}, err
	}
	file, err := openTarget(bundle, releaseName, manifest.Hashes, consistent)
	if err != nil {
		return Manifest{}, fmt.Errorf("open authenticated release manifest: %w", err)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, manifest.Length+1))
	if err != nil {
		return Manifest{}, fmt.Errorf("read authenticated release manifest: %w", err)
	}
	if err := manifest.VerifyLengthHashes(data); err != nil {
		return Manifest{}, fmt.Errorf("verify release manifest: %w", err)
	}
	return parseRelease(data, policy)
}

func validateHashes(hashes metadata.Hashes) error {
	if len(hashes) == 0 {
		return errors.New("signed target must include SHA-256 or SHA-512")
	}
	for algorithm, expected := range hashes {
		if (algorithm != "sha256" || len(expected) != sha256.Size) &&
			(algorithm != "sha512" || len(expected) != sha512.Size) {
			return fmt.Errorf("invalid or unsupported signed digest %q", algorithm)
		}
	}
	return nil
}

func stageImage(bundle *os.Root, dir, targetName string, target *metadata.TargetFiles, consistent bool) (string, string, error) {
	if target.Length < 1 || target.Length > imageLimit {
		return "", "", mirrorRejection{errors.New("signed image size must be between 1 byte and 16 GiB")}
	}
	if err := validateHashes(target.Hashes); err != nil {
		return "", "", mirrorRejection{err}
	}
	source, err := openTarget(bundle, targetName, target.Hashes, consistent)
	if err != nil {
		return "", "", mirrorRejection{fmt.Errorf("open image in repository: %w", err)}
	}
	defer source.Close()

	output, err := os.CreateTemp(dir, ".image-*")
	if err != nil {
		return "", "", err
	}
	defer output.Close()
	defer func() {
		if err != nil {
			os.Remove(output.Name())
		}
	}()
	sha512Hash := sha512.New()
	hashes := map[string]hash.Hash{"sha256": sha256.New(), "sha512": sha512Hash}
	n, err := io.Copy(io.MultiWriter(output, hashes["sha256"], sha512Hash), io.LimitReader(source, target.Length+1))
	if err != nil {
		var readErr *os.PathError
		if errors.As(err, &readErr) && readErr.Op == "read" {
			return "", "", mirrorRejection{fmt.Errorf("read image from repository: %w", err)}
		}
		return "", "", fmt.Errorf("copy image: %w", err)
	}
	if n != target.Length {
		err = fmt.Errorf("image length mismatch: read %d bytes, expected %d", n, target.Length)
		return "", "", mirrorRejection{err}
	}
	for algorithm, expected := range target.Hashes {
		if !bytes.Equal(expected, hashes[algorithm].Sum(nil)) {
			err = fmt.Errorf("image %s digest mismatch", algorithm)
			return "", "", mirrorRejection{err}
		}
	}
	err = errors.Join(output.Chmod(0400), output.Sync(), output.Close())
	if err != nil {
		return "", "", fmt.Errorf("flush verified image: %w", err)
	}
	return output.Name(), hex.EncodeToString(sha512Hash.Sum(nil)), nil
}

func openTarget(bundle *os.Root, name string, hashes metadata.Hashes, consistent bool) (*os.File, error) {
	if !consistent {
		return openRegular(bundle, "targets/"+name)
	}
	for _, algorithm := range []string{"sha256", "sha512"} {
		if digest := hashes[algorithm]; len(digest) > 0 {
			file, err := openRegular(bundle, "targets/"+hex.EncodeToString(digest)+"."+name)
			if !errors.Is(err, os.ErrNotExist) {
				return file, err
			}
		}
	}
	return nil, fmt.Errorf("missing hash-prefixed target %q", name)
}

func earliest(first time.Time, rest ...time.Time) time.Time {
	for _, time := range rest {
		if time.Before(first) {
			first = time
		}
	}
	return first
}
