// Package inventory imports local report files for a ColdRelease pilot inventory.
package inventory

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"
)

const (
	configLimit  = 256 << 10
	reportLimit  = 32 << 20
	receiptLimit = 16 << 10
)

var projectID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

type Config struct {
	Version  int             `json:"version"`
	Projects []ProjectConfig `json:"projects"`
}

type ProjectConfig struct {
	ID           string       `json:"id"`
	Name         string       `json:"name,omitempty"`
	AssetType    string       `json:"asset_type,omitempty"`
	Owner        string       `json:"owner,omitempty"`
	Priority     string       `json:"priority,omitempty"`
	PQCNeeds     string       `json:"pqc_needs,omitempty"`
	Updated      string       `json:"updated,omitempty"`
	Notes        string       `json:"notes,omitempty"`
	Sources      []Source     `json:"sources,omitempty"`
	Dependencies []Dependency `json:"dependencies,omitempty"`
	Drill        *DrillConfig `json:"drill,omitempty"`
}

type Source struct {
	Format string `json:"format"`
	File   string `json:"file"`
}

type Dependency struct {
	Asset     string `json:"asset"`
	Role      string `json:"role"`
	Algorithm string `json:"algorithm"`
	Evidence  string `json:"evidence"`
}

type DrillConfig struct {
	Receipt string    `json:"receipt"`
	RanAt   time.Time `json:"ran_at"`
	Notes   string    `json:"notes,omitempty"`
}

type Report struct {
	Version  int       `json:"version"`
	Projects []Project `json:"projects"`
}

type Project struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	AssetType    string         `json:"asset_type,omitempty"`
	Owner        string         `json:"owner,omitempty"`
	Priority     string         `json:"priority,omitempty"`
	PQCNeeds     string         `json:"pqc_needs"`
	Updated      string         `json:"updated,omitempty"`
	Notes        string         `json:"notes,omitempty"`
	Observations []Observation  `json:"observations"`
	Sources      []Import       `json:"sources,omitempty"`
	Drill        *DrillEvidence `json:"drill,omitempty"`
}

type Import struct {
	Source
	SHA256       string `json:"sha256"`
	Observations int    `json:"observations"`
}

type Observation struct {
	Asset      string `json:"asset"`
	Role       string `json:"role"`
	Algorithm  string `json:"algorithm"`
	Kind       string `json:"kind"`
	Evidence   string `json:"evidence"`
	SourceFile string `json:"source_file,omitempty"`
	KeyBits    int    `json:"key_bits,omitempty"`
}

type DrillEvidence struct {
	RanAt           time.Time `json:"ran_at"`
	Notes           string    `json:"notes,omitempty"`
	Sequence        int64     `json:"sequence"`
	RootVersion     int64     `json:"root_version"`
	ImageSHA512     string    `json:"image_sha512"`
	MetadataExpires time.Time `json:"metadata_expires"`
	ReceiptFile     string    `json:"receipt_file"`
	ReceiptSHA256   string    `json:"receipt_sha256"`
}

// Load reads the configuration and reports next to it. Each source belongs to
// one project because a scanner report cannot establish that relationship.
func Load(configPath string) (Report, error) {
	root, err := os.OpenRoot(filepath.Dir(configPath))
	if err != nil {
		return Report{}, err
	}
	defer root.Close()
	data, err := readLocal(root, filepath.Base(configPath), configLimit)
	if err != nil {
		return Report{}, err
	}
	var config Config
	if err := decode(data, &config, true); err != nil {
		return Report{}, fmt.Errorf("read inventory configuration: %w", err)
	}
	if config.Version != 1 || len(config.Projects) == 0 {
		return Report{}, errors.New("inventory configuration requires version 1 and at least one project")
	}

	report := Report{Version: 1}
	seen := make(map[string]bool)
	for _, entry := range config.Projects {
		if !projectID.MatchString(entry.ID) || seen[entry.ID] {
			return Report{}, fmt.Errorf("invalid or repeated project ID %q", entry.ID)
		}
		seen[entry.ID] = true
		project, err := loadProject(root, entry)
		if err != nil {
			return Report{}, fmt.Errorf("project %q: %w", entry.ID, err)
		}
		report.Projects = append(report.Projects, project)
	}
	return report, nil
}

func loadProject(root *os.Root, entry ProjectConfig) (Project, error) {
	p := Project{
		ID: entry.ID, Name: entry.Name, AssetType: entry.AssetType, Owner: entry.Owner,
		Priority: entry.Priority, PQCNeeds: entry.PQCNeeds, Updated: entry.Updated,
		Notes: entry.Notes, Observations: []Observation{},
	}
	if p.Name == "" {
		p.Name = p.ID
	}
	switch p.PQCNeeds {
	case "":
		p.PQCNeeds = "Unknown / May Need Attention"
	case "Needs Attention", "Unknown / May Need Attention", "Resolved / Doesn't Need Attention":
	default:
		return p, fmt.Errorf("unsupported workbook PQC status %q", p.PQCNeeds)
	}
	if p.Updated != "" {
		if _, err := time.Parse(time.DateOnly, p.Updated); err != nil {
			return p, errors.New("updated must use YYYY-MM-DD")
		}
	}
	for _, dep := range entry.Dependencies {
		if dep.Asset == "" || dep.Role == "" || dep.Algorithm == "" || dep.Evidence == "" {
			return p, errors.New("documented dependencies require asset, role, algorithm and evidence (use Unknown for an unidentified algorithm)")
		}
		p.Observations = append(p.Observations, Observation{
			Asset: dep.Asset, Role: dep.Role, Algorithm: dep.Algorithm, Kind: "documented", Evidence: dep.Evidence,
		})
	}
	for _, source := range entry.Sources {
		summary, observations, err := loadSource(root, source)
		if err != nil {
			return p, fmt.Errorf("import %s %q: %w", source.Format, source.File, err)
		}
		p.Sources = append(p.Sources, summary)
		p.Observations = append(p.Observations, observations...)
	}
	if entry.Drill != nil {
		drill, err := loadDrill(root, entry.ID, *entry.Drill)
		if err != nil {
			return p, fmt.Errorf("import drill receipt: %w", err)
		}
		p.Drill = &drill
	}
	return p, nil
}

func loadSource(root *os.Root, source Source) (Import, []Observation, error) {
	var parse func([]byte) ([]Observation, error)
	switch source.Format {
	case "cbom":
		parse = parseCBOM
	case "testssl":
		parse = parseTLS
	case "ssh-audit":
		parse = parseSSH
	default:
		return Import{}, nil, fmt.Errorf("unsupported report format %q", source.Format)
	}
	source.File = filepath.Clean(source.File)
	data, err := readLocal(root, source.File, reportLimit)
	if err != nil {
		return Import{}, nil, err
	}
	observations, err := parse(data)
	if err != nil {
		return Import{}, nil, err
	}
	for i := range observations {
		observations[i].SourceFile = source.File
	}
	return Import{Source: source, SHA256: hashInput(data), Observations: len(observations)}, observations, nil
}

func loadDrill(root *os.Root, project string, config DrillConfig) (DrillEvidence, error) {
	if config.RanAt.IsZero() {
		return DrillEvidence{}, errors.New("record the drill time in ran_at")
	}
	path := filepath.Clean(config.Receipt)
	data, err := readLocal(root, path, receiptLimit)
	if err != nil {
		return DrillEvidence{}, err
	}
	// Parse only the fields needed for inventory evidence. The receipt can
	// include a private artifact path, which should stay on the operator host.
	var receipt struct {
		Project     string    `json:"project"`
		Size        int64     `json:"size"`
		SHA512      string    `json:"sha512"`
		Sequence    int64     `json:"sequence"`
		RootVersion int64     `json:"root_version"`
		Expires     time.Time `json:"metadata_expires"`
	}
	if err := decode(data, &receipt, false); err != nil {
		return DrillEvidence{}, err
	}
	if receipt.Project != project {
		return DrillEvidence{}, fmt.Errorf("receipt project %q does not match project %q", receipt.Project, project)
	}
	digest, err := hex.DecodeString(receipt.SHA512)
	if err != nil || len(digest) != 64 || hex.EncodeToString(digest) != receipt.SHA512 ||
		receipt.Sequence < 1 || receipt.Sequence > 1<<53-1 || receipt.RootVersion < 1 ||
		receipt.RootVersion > 1<<53-1 || receipt.Size < 1 || !config.RanAt.Before(receipt.Expires) {
		return DrillEvidence{}, errors.New("invalid receipt fields or drill time at or after metadata expiry")
	}
	return DrillEvidence{
		RanAt: config.RanAt.UTC(), Notes: config.Notes, Sequence: receipt.Sequence, RootVersion: receipt.RootVersion,
		ImageSHA512: receipt.SHA512, MetadataExpires: receipt.Expires.UTC(), ReceiptFile: path, ReceiptSHA256: hashInput(data),
	}, nil
}

func decode(data []byte, dst any, strict bool) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	if strict {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected data after JSON document")
	}
	return nil
}

func readLocal(root *os.Root, name string, limit int64) ([]byte, error) {
	if !filepath.IsLocal(name) || name == "." {
		return nil, fmt.Errorf("expected a local file relative to the inventory directory, got %q", name)
	}
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%q must be a regular file of at most %d bytes", name, limit)
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%q exceeds %d bytes", name, limit)
	}
	return data, nil
}

func hashInput(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
