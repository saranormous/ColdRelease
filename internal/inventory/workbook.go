package inventory

import (
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
)

// The PQCC workbook's Example Inventory tab defines the import column order.
var workbookHeaders = []string{
	"Entry ID", "Asset/System Short Name/ID", "Asset/System Type",
	"POC Name (Internal)", "POC Email", "POC Phone", "POC Org/Sub-Org(s)",
	"External Vendor Org", "External Vendor POC Name", "Vendor POC Email",
	"Asset PQC Needs", "PQC Status Notes", "Planned Disposition", "Disposition Date",
	"Asset Priority", "Asset Priority Notes", "Additional Notes", "Last Updated (Date)",
}

func WriteWorkbookCSV(w io.Writer, report Report) error {
	writer := csv.NewWriter(w)
	if err := writer.Write(workbookHeaders); err != nil {
		return err
	}
	for _, project := range report.Projects {
		row := []string{
			project.ID, project.Name, project.AssetType, "", "", "", project.Owner, "", "", "",
			project.PQCNeeds, statusNotes(project), "", "", project.Priority, "",
			additionalNotes(project), project.Updated,
		}
		for i, value := range row {
			row[i] = spreadsheetText(value)
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func statusNotes(p Project) string {
	if len(p.Observations) == 0 {
		return "No supported observations imported. Review coverage and undocumented dependencies."
	}
	// Keep the sheet legible. The JSON report retains all evidence.
	const maxNotes = 12
	seen := make(map[string]bool)
	lines := make([]string, 0, maxNotes)
	for _, observation := range p.Observations {
		line := fmt.Sprintf("%s: %s — %s (%s)", observation.Asset, observation.Role, observation.Algorithm, observation.Kind)
		if seen[line] {
			continue
		}
		seen[line] = true
		if len(lines) == maxNotes {
			lines = append(lines, "See the JSON report for more observations.")
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func additionalNotes(p Project) string {
	lines := []string{"ColdRelease drill: no receipt recorded."}
	if p.Drill != nil {
		d := p.Drill
		lines[0] = fmt.Sprintf("ColdRelease drill receipt recorded for %s, release %d, root %d. See %s.",
			d.RanAt.Format(time.RFC3339), d.Sequence, d.RootVersion, d.ReceiptFile)
		if d.Notes != "" {
			lines = append(lines, d.Notes)
		}
	}
	for _, source := range p.Sources {
		if source.Observations == 0 {
			lines = append(lines, fmt.Sprintf("No supported observations in %s (%s).", source.File, source.Format))
		}
	}
	if p.Notes != "" {
		lines = append(lines, p.Notes)
	}
	return strings.Join(lines, "\n")
}

func spreadsheetText(value string) string {
	// Spreadsheet CSV imports can evaluate a formula even after leading spaces
	// or formatting/control characters. Emit text for formula-like cell values.
	trimmed := strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	})
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		value = "'" + value
	}
	// A conservative rune limit stays below Excel's per-cell UTF-16 limit.
	const maxRunes = 12000
	count := 0
	for index := range value {
		if count == maxRunes {
			return value[:index] + "…"
		}
		count++
	}
	return value
}
