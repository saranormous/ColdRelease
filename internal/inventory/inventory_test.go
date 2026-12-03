package inventory

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestExamples(t *testing.T) {
	report, err := Load("../../examples/inventory/inventory.json")
	if err != nil {
		t.Fatal(err)
	}
	project := report.Projects[0]
	if len(project.Sources) != 3 || len(project.Observations) != 17 {
		t.Fatalf("unexpected imported sources or observations: %+v", project)
	}
	if project.Drill != nil {
		t.Fatal("the static example contains no drill receipt")
	}
	want := map[string]string{
		"RSA-PSS-3072":            "declared",
		"X25519MLKEM768":          "offered",
		"sha256WithRSAEncryption": "observed",
		"ssh-rsa":                 "observed",
		"Unknown":                 "documented",
	}
	for _, observation := range project.Observations {
		if expected, ok := want[observation.Algorithm]; ok && expected == observation.Kind {
			delete(want, observation.Algorithm)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing evidence: %v", want)
	}
}

func TestDrillAttachment(t *testing.T) {
	const receipt = `{"project":"gateway","sequence":2,"size":100,"root_version":2,"metadata_expires":"2026-12-04T00:00:00Z","path":"/private/verified.img","sha512":"`
	for _, tc := range []struct {
		name, project, ranAt, want string
	}{
		{"matching", "gateway", "2026-12-03T12:00:00Z", ""},
		{"other-project", "other", "2026-12-03T12:00:00Z", "does not match"},
		{"expired-at-drill", "gateway", "2026-12-04T00:00:00Z", "at or after"},
		{"missing-time", "gateway", "0001-01-01T00:00:00Z", "drill time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write(t, dir, "receipt.json", receipt+strings.Repeat("a", 128)+`"}`)
			write(t, dir, "inventory.json", `{"version":1,"projects":[{"id":"`+tc.project+`","drill":{"receipt":"receipt.json","ran_at":"`+tc.ranAt+`"}}]}`)
			got, err := Load(filepath.Join(dir, "inventory.json"))
			if tc.want != "" {
				assertError(t, err, tc.want)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			d := got.Projects[0].Drill
			if d.Sequence != 2 || len(d.ReceiptSHA256) != 64 {
				t.Fatalf("unexpected drill: %+v", d)
			}
			data, err := json.Marshal(got)
			if err != nil || strings.Contains(string(data), "/private/") {
				t.Fatalf("report exposes local receipt contents: %s, %v", data, err)
			}
		})
	}
}

func TestImportsStayWithinConfigurationDirectory(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.json")
	write(t, filepath.Dir(outside), filepath.Base(outside), "[]")
	if err := os.Symlink(outside, filepath.Join(dir, "outside.json")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.json"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../outside.json", "outside.json", outside, "pipe.json"} {
		data, err := json.Marshal(Config{Version: 1, Projects: []ProjectConfig{{ID: "example", Sources: []Source{{Format: "testssl", File: path}}}}})
		if err != nil {
			t.Fatal(err)
		}
		write(t, dir, "inventory.json", string(data))
		if _, err := Load(filepath.Join(dir, "inventory.json")); err == nil {
			t.Fatalf("unsafe path %q was accepted", path)
		}
	}
}

func TestWorkbookCSV(t *testing.T) {
	project := Project{
		ID: "gateway", Name: "Gateway", Owner: "\t=1+1", Notes: "note",
		PQCNeeds: "Unknown / May Need Attention", Updated: "2026-12-03",
		Sources: []Import{{Source: Source{Format: "testssl", File: "in.json"}}},
	}
	var out strings.Builder
	if err := WriteWorkbookCSV(&out, Report{Projects: []Project{project}}); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(out.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || len(rows[0]) != 18 || rows[0][10] != "Asset PQC Needs" || rows[0][17] != "Last Updated (Date)" {
		t.Fatalf("unexpected workbook headers: %v", rows)
	}
	if rows[1][6] != "'\t=1+1" || rows[1][10] != project.PQCNeeds || rows[1][17] != project.Updated ||
		!strings.Contains(rows[1][16], "No supported observations in in.json") {
		t.Fatalf("unexpected workbook row: %v", rows[1])
	}
}

func TestReportFormatsAndCoverage(t *testing.T) {
	bom := `{"bomFormat":"CycloneDX","specVersion":"1.7","metadata":{"component":{"type":"application","name":"a","components":[{"type":"cryptographic-asset","name":"key","cryptoProperties":{"assetType":"related-crypto-material","relatedCryptoMaterialProperties":{"type":"private-key","value":"private material","algorithmRef":"missing"}}}]}}}`
	observations, err := parseCBOM([]byte(bom))
	if err != nil || len(observations) != 1 || observations[0].Algorithm != "Unknown" || observations[0].Evidence != "key -> missing" {
		t.Fatalf("unexpected material observation: %+v, %v", observations, err)
	}
	_, err = parseCBOM([]byte(`{"bomFormat":"CycloneDX","specVersion":"1.5"}`))
	assertError(t, err, "1.6 or 1.7")
	tls := `[{"id":"FS_KEMs","ip":"a/192.0.2.2","port":"443","finding":"No KEMs offered"},{"id":"cert_signatureAlgorithm <hostCert#2>","ip":"a/192.0.2.2","port":"443","finding":"ecdsa-with-SHA256"},{"id":"FS_ECDHE_curves","ip":"a/192.0.2.2","port":"443","finding":"not tested for TLS 1.3"}]`
	observations, err = parseTLS([]byte(tls))
	if err != nil || len(observations) != 3 || observations[0].Kind != "not offered" ||
		observations[1].Algorithm != "ecdsa-with-SHA256" || observations[2].Kind != "unparsed" {
		t.Fatalf("unexpected TLS observations: %+v, %v", observations, err)
	}
	_, err = parseTLS([]byte(`{"scanResult":[]}`))
	assertError(t, err, "flat testssl.sh")
	ssh := `[{"target":"one:22","kex":[{"algorithm":"curve25519-sha256"}],"key":[],"enc":["aes256-ctr"]},{"target":"two:22","kex":[],"key":[{"algorithm":"ssh-ed25519"}]}]`
	observations, err = parseSSH([]byte(ssh))
	if err != nil || len(observations) != 3 || observations[1].Algorithm != "aes256-ctr" || observations[2].Asset != "two:22" {
		t.Fatalf("unexpected SSH observations: %+v, %v", observations, err)
	}
	_, err = parseSSH([]byte(`{"target":"one:22","policy":"OpenSSH","passed":true}`))
	assertError(t, err, "algorithm lists")
}

func write(t *testing.T, dir, name, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
}

func assertError(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("want error containing %q, got %v", want, err)
	}
}
