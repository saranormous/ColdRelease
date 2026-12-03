// Package testrepo builds disposable TUF repositories for tests and drills.
package testrepo

import (
	"crypto"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sigstore/sigstore/pkg/signature"
	"github.com/theupdateframework/go-tuf/v2/metadata"
)

const (
	Project      = "example-recovery"
	Target       = "recovery.img"
	Data         = "ColdRelease exercise image. This is inert sample data.\n"
	manifestName = "coldrelease.json"
)

type Repository struct {
	Root    *metadata.Metadata[metadata.RootType]
	Signers map[string][]signature.Signer
}

func New(expiry time.Time) (*Repository, error) {
	repo := &Repository{
		Root:    metadata.Root(expiry),
		Signers: make(map[string][]signature.Signer),
	}
	for _, role := range []string{metadata.ROOT, metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		total, threshold := 1, 1
		if role == metadata.ROOT || role == metadata.TARGETS {
			total, threshold = 3, 2
		}
		repo.Root.Signed.Roles[role].Threshold = threshold
		for range total {
			key, signer, err := newKey()
			if err != nil {
				return nil, err
			}
			if err := repo.Root.Signed.AddKey(key, role); err != nil {
				return nil, err
			}
			repo.Signers[role] = append(repo.Signers[role], signer)
		}
	}
	return repo, nil
}

func newKey() (*metadata.Key, signature.Signer, error) {
	private, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, nil, err
	}
	key, err := metadata.KeyFromPublicKey(private.PublicKey())
	if err != nil {
		return nil, nil, err
	}
	signer, err := signature.LoadSignerVerifier(private, crypto.Hash(0))
	return key, signer, err
}

// RotateTargets replaces the targets signing keys and advances root. The root
// signing threshold is unchanged, so its signatures satisfy old and new roots.
func (r *Repository) RotateTargets() error {
	role := r.Root.Signed.Roles[metadata.TARGETS]
	for _, id := range append([]string(nil), role.KeyIDs...) {
		if err := r.Root.Signed.RevokeKey(id, metadata.TARGETS); err != nil {
			return err
		}
	}
	r.Signers[metadata.TARGETS] = nil
	for range 3 {
		key, signer, err := newKey()
		if err != nil {
			return err
		}
		if err := r.Root.Signed.AddKey(key, metadata.TARGETS); err != nil {
			return err
		}
		r.Signers[metadata.TARGETS] = append(r.Signers[metadata.TARGETS], signer)
	}
	r.Root.Signed.Version++
	r.Root.ClearSignatures()
	return nil
}

func (r *Repository) WriteKit(dir string, floor int64) error {
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	root, err := sign(r.Root, r.Signers[metadata.ROOT][:2])
	if err != nil {
		return err
	}
	policy := fmt.Appendf(nil, "{\"version\":1,\"project\":%q,\"target\":%q,\"minimum_sequence\":%d}\n", Project, Target, floor)
	if err := os.WriteFile(filepath.Join(dir, "policy.json"), policy, 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "root.json"), root, 0600)
}

type Release struct {
	Version        int64
	Sequence       int64
	Project        string
	Expires        time.Time
	Image          []byte
	TargetsVotes   int
	ManifestSHA512 string
}

// WriteRelease signs inert image bytes and returns the image path in the mirror.
func (r *Repository) WriteRelease(dir string, release Release) (string, error) {
	metaDir, imageDir := filepath.Join(dir, "metadata"), filepath.Join(dir, "targets")
	for _, subdir := range []string{metaDir, imageDir} {
		if err := os.MkdirAll(subdir, 0700); err != nil {
			return "", err
		}
	}
	target, err := metadata.TargetFile().FromBytes(Target, release.Image, "sha256", "sha512")
	if err != nil {
		return "", err
	}
	if release.Project == "" {
		release.Project = Project
	}
	digest := sha512.Sum512(release.Image)
	if release.ManifestSHA512 == "" {
		release.ManifestSHA512 = hex.EncodeToString(digest[:])
	}
	manifest := fmt.Appendf(nil, "{\"project\":%q,\"sequence\":%d,\"target\":%q,\"sha512\":%q}\n",
		release.Project, release.Sequence, Target, release.ManifestSHA512)
	manifestTarget, err := metadata.TargetFile().FromBytes(manifestName, manifest, "sha256")
	if err != nil {
		return "", err
	}
	targets := metadata.Targets(release.Expires)
	targets.Signed.Version = release.Version
	targets.Signed.Targets[Target] = target
	targets.Signed.Targets[manifestName] = manifestTarget
	if release.TargetsVotes == 0 {
		release.TargetsVotes = 2
	}
	targetBytes, err := sign(targets, r.Signers[metadata.TARGETS][:release.TargetsVotes])
	if err != nil {
		return "", err
	}
	snapshot := metadata.Snapshot(release.Expires)
	snapshot.Signed.Version = release.Version
	snapshot.Signed.Meta["targets.json"] = metaFile(release.Version, targetBytes)
	snapshotBytes, err := sign(snapshot, r.Signers[metadata.SNAPSHOT])
	if err != nil {
		return "", err
	}
	timestamp := metadata.Timestamp(release.Expires)
	timestamp.Signed.Version = release.Version
	timestamp.Signed.Meta["snapshot.json"] = metaFile(release.Version, snapshotBytes)
	timestampBytes, err := sign(timestamp, r.Signers[metadata.TIMESTAMP])
	if err != nil {
		return "", err
	}
	rootBytes, err := sign(r.Root, r.Signers[metadata.ROOT][:2])
	if err != nil {
		return "", err
	}

	targetFile := Target
	manifestFile := manifestName
	snapshotFile, targetsFile := "snapshot.json", "targets.json"
	if r.Root.Signed.ConsistentSnapshot {
		targetFile = hex.EncodeToString(target.Hashes["sha256"]) + "." + Target
		manifestFile = hex.EncodeToString(manifestTarget.Hashes["sha256"]) + "." + manifestName
		snapshotFile = fmt.Sprintf("%d.%s", release.Version, snapshotFile)
		targetsFile = fmt.Sprintf("%d.%s", release.Version, targetsFile)
	}
	for name, data := range map[string][]byte{
		fmt.Sprintf("%d.root.json", r.Root.Signed.Version): rootBytes, "timestamp.json": timestampBytes,
		snapshotFile: snapshotBytes, targetsFile: targetBytes,
	} {
		if err := os.WriteFile(filepath.Join(metaDir, name), data, 0600); err != nil {
			return "", err
		}
	}
	if err := os.WriteFile(filepath.Join(imageDir, manifestFile), manifest, 0600); err != nil {
		return "", err
	}
	imagePath := filepath.Join(imageDir, targetFile)
	return imagePath, os.WriteFile(imagePath, release.Image, 0600)
}

func sign[T metadata.Roles](m *metadata.Metadata[T], signers []signature.Signer) ([]byte, error) {
	for _, signer := range signers {
		if _, err := m.Sign(signer); err != nil {
			return nil, err
		}
	}
	return m.ToBytes(false)
}

func metaFile(version int64, data []byte) *metadata.MetaFiles {
	digest := sha256.Sum256(data)
	return &metadata.MetaFiles{
		Version: version,
		Length:  int64(len(data)),
		Hashes:  metadata.Hashes{"sha256": digest[:]},
	}
}
