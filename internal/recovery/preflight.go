package recovery

import (
	"fmt"
	"os"
	"time"
)

type PreflightReport struct {
	Status
	CheckedAt    time.Time         `json:"checked_at"`
	ChecksPassed bool              `json:"checks_passed"`
	Problems     []string          `json:"problems"`
	Repositories []RepositoryCheck `json:"repositories"`
}

type RepositoryCheck struct {
	Path     string `json:"path"`
	Readable bool   `json:"readable"`
	Problem  string `json:"problem,omitempty"`
}

// Preflight reports local readiness without refreshing metadata, staging an
// image, or modifying the checkpoint. A recovery drill still requires Verify.
func Preflight(stateDir string, repos []string) (PreflightReport, error) {
	status, err := Inspect(stateDir)
	if err != nil {
		return PreflightReport{}, err
	}
	now := time.Now().UTC()
	report := PreflightReport{
		Status: status, CheckedAt: now, Repositories: make([]RepositoryCheck, 0, len(repos)),
		Problems: []string{},
	}
	if now.Before(status.LastChecked) {
		report.Problems = append(report.Problems, "system clock is behind the verification checkpoint; establish trusted time")
	}
	if !now.Before(status.RootExpires) {
		report.Problems = append(report.Problems, "installed root has expired; check trusted time and obtain a complete signed root rotation chain")
	}
	for _, repo := range repos {
		check := RepositoryCheck{Path: repo}
		if err := checkRepositoryLayout(repo); err != nil {
			check.Problem = err.Error()
			report.Problems = append(report.Problems, fmt.Sprintf("repository %q is unavailable", repo))
		} else {
			check.Readable = true
		}
		report.Repositories = append(report.Repositories, check)
	}
	report.ChecksPassed = len(report.Problems) == 0
	return report, nil
}

func checkRepositoryLayout(path string) error {
	bundle, err := os.OpenRoot(path)
	if err != nil {
		return fmt.Errorf("open repository: %w", err)
	}
	defer bundle.Close()

	timestamp, err := openRegular(bundle, "metadata/timestamp.json")
	if err != nil {
		return fmt.Errorf("open timestamp metadata: %w", err)
	}
	timestamp.Close()
	targets, err := bundle.OpenRoot("targets")
	if err != nil {
		return fmt.Errorf("open targets directory: %w", err)
	}
	defer targets.Close()
	directory, err := targets.Open(".")
	if err != nil {
		return fmt.Errorf("read targets directory: %w", err)
	}
	return directory.Close()
}
