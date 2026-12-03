package recovery

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreflightReportsLayoutWithoutChangingState(t *testing.T) {
	f := newFixture(t, 2)
	current, image := f.publish(t, "current", 2, 2, "test image")
	// Preflight checks the layout even when the image is missing. Verify does
	// the full authentication and artifact check.
	must(t, os.Remove(image))
	before, err := os.ReadFile(filepath.Join(f.state, stateFile))
	must(t, err)
	missing := filepath.Join(f.dir, "unavailable")
	report, err := Preflight(f.state, []string{current, missing})
	must(t, err)
	if report.ChecksPassed || report.RootVersion != 1 || report.RootExpires.IsZero() ||
		len(report.Repositories) != 2 || !report.Repositories[0].Readable ||
		report.Repositories[1].Readable || report.Repositories[1].Problem == "" {
		t.Fatalf("unexpected preflight report: %+v", report)
	}
	after, err := os.ReadFile(filepath.Join(f.state, stateFile))
	must(t, err)
	if !bytes.Equal(before, after) {
		t.Fatal("preflight changed verification state")
	}
	_, err = Verify(f.state, current)
	requireError(t, err, "open image")
}

func TestPreflightReportsExpiredRootAndClockRegression(t *testing.T) {
	f := newFixture(t, 1)
	f.repo.Root.Signed.Expires = f.now.Add(-time.Hour)
	f.repo.Root.ClearSignatures()
	expiredKit := filepath.Join(f.dir, "expired-kit")
	stateDir := filepath.Join(f.dir, "expired-state")
	must(t, f.repo.WriteKit(expiredKit, 1))
	must(t, Init(expiredKit, stateDir))
	lock, saved, err := openState(stateDir)
	must(t, err)
	saved.LastChecked = f.now.Add(time.Hour)
	must(t, saved.save(stateDir))
	must(t, lock.Close())

	report, err := Preflight(stateDir, nil)
	must(t, err)
	details := strings.Join(report.Problems, "\n")
	if report.ChecksPassed || !strings.Contains(details, "clock is behind") || !strings.Contains(details, "root has expired") {
		t.Fatalf("missing clock or expiry problem: %+v", report)
	}
}
