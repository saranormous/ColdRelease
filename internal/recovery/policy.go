package recovery

import (
	"bytes"
	"crypto/mldsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"

	"github.com/theupdateframework/go-tuf/v2/metadata"
)

const (
	formatVersion = 1
	maxSequence   = 1<<53 - 1
	metadataLimit = 1 << 20
	imageLimit    = 16 << 30
	releaseName   = "coldrelease.json"
)

var (
	projectName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	imageName   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,119}$`)
	roleFiles   = []string{"root.json", "timestamp.json", "snapshot.json", "targets.json"}
)

// Policy travels with the root on authenticated media, outside the mirror.
type Policy struct {
	Version         int    `json:"version"`
	Project         string `json:"project"`
	Target          string `json:"target"`
	MinimumSequence int64  `json:"minimum_sequence"`
}

// Manifest binds the app-level release sequence to an exact image.
type Manifest struct {
	Project  string `json:"project"`
	Sequence int64  `json:"sequence"`
	Target   string `json:"target"`
	SHA512   string `json:"sha512"`
}

func (p Policy) validate() error {
	if p.Version != formatVersion || !projectName.MatchString(p.Project) || !validImageName(p.Target) ||
		p.MinimumSequence < 1 || p.MinimumSequence > maxSequence {
		return errors.New("invalid policy: use version 1, a project name, one target filename, and a positive minimum_sequence")
	}
	return nil
}

func validImageName(name string) bool {
	return imageName.MatchString(name) && name != releaseName
}

func decodeJSON(data []byte, dst any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected data after JSON document")
	}
	return nil
}

// The small public documents use one spelling for each field so operator
// review and the verifier cannot pick different values from the same file.
func decodeDocument(data []byte, dst any, fields ...string) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return errors.New("expected a JSON object")
	}
	seen := make(map[string]bool, len(fields))
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok || !slices.Contains(fields, name) {
			return fmt.Errorf("unexpected JSON field %q", token)
		}
		if seen[name] {
			return fmt.Errorf("duplicate JSON field %q", name)
		}
		seen[name] = true
		if err := decoder.Decode(new(json.RawMessage)); err != nil {
			return err
		}
	}
	return decodeJSON(data, dst)
}

func parseRelease(data []byte, policy Policy) (Manifest, error) {
	var info Manifest
	if err := decodeDocument(data, &info, "project", "sequence", "target", "sha512"); err != nil {
		return info, fmt.Errorf("read authenticated release manifest: %w", err)
	}
	if info.Project != policy.Project {
		return info, fmt.Errorf("signed target is for project %q, expected %q", info.Project, policy.Project)
	}
	if info.Sequence < policy.MinimumSequence || info.Sequence > maxSequence {
		return info, fmt.Errorf("signed release sequence %d falls outside the trust kit policy (minimum %d)", info.Sequence, policy.MinimumSequence)
	}
	digest, err := hex.DecodeString(info.SHA512)
	if info.Target != policy.Target || err != nil || len(digest) != 64 || hex.EncodeToString(digest) != info.SHA512 {
		return info, errors.New("authenticated release manifest must name the configured target and its lowercase SHA-512 digest")
	}
	return info, nil
}

// Validate every candidate root before giving it to TUF, which authenticates
// the root and authorizes each rotation under both the old and new thresholds.
func checkRoot(data []byte) (*metadata.Metadata[metadata.RootType], error) {
	root, err := metadata.Root().FromBytes(data)
	if err != nil {
		return nil, fmt.Errorf("parse root metadata: %w", err)
	}
	minThreshold := map[string]int{metadata.ROOT: 2, metadata.TARGETS: 2, metadata.SNAPSHOT: 1, metadata.TIMESTAMP: 1}
	if len(root.Signed.Roles) != len(minThreshold) || root.Signed.Version > maxSequence {
		return nil, errors.New("root must use the four top-level TUF roles and a supported version")
	}
	addresses := make(map[string]string)
	for _, name := range []string{metadata.ROOT, metadata.TARGETS, metadata.SNAPSHOT, metadata.TIMESTAMP} {
		role := root.Signed.Roles[name]
		if role == nil || role.Threshold < minThreshold[name] || role.Threshold > len(role.KeyIDs) {
			return nil, fmt.Errorf("root policy requires threshold at least %d for %s", minThreshold[name], name)
		}
		for _, id := range role.KeyIDs {
			key := root.Signed.Keys[id]
			if key == nil || key.Type != metadata.KeyTypeMLDSA || key.Scheme != metadata.KeySchemeMLDSA65 {
				return nil, fmt.Errorf("root policy allows only ML-DSA-65 keys for %s", name)
			}
			publicKey, err := key.ToPublicKey()
			if err != nil {
				return nil, fmt.Errorf("invalid ML-DSA-65 key for %s: %w", name, err)
			}
			pqKey, ok := publicKey.(*mldsa.PublicKey)
			if !ok {
				return nil, fmt.Errorf("unexpected public key type for %s", name)
			}
			address := string(pqKey.Bytes())
			if previous, exists := addresses[address]; exists {
				return nil, fmt.Errorf("root policy requires distinct keys (found the same key in %s and %s)", previous, name)
			}
			addresses[address] = name
		}
	}
	return root, nil
}
