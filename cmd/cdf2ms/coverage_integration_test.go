package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixtureManifestAndDeepAudit(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "manifest.json")
	code, out, stderr := runCLI(t, "fixtures", "-variant", "minutes", "-scans", "3", "-points", "7", "-manifest", manifest, "-json", dir)
	if code != exitOK {
		t.Fatalf("fixtures exit=%d: %s", code, stderr)
	}
	manifestData, err := os.ReadFile(manifest)
	if err != nil || strings.TrimSpace(string(manifestData)) != strings.TrimSpace(out) {
		t.Fatalf("manifest differs from JSON output: %v, %s", err, manifestData)
	}
	code, out, stderr = runCLI(t, "audit", "-json", "-deep", filepath.Join(dir, "minutes-01.cdf"))
	if code != exitOK {
		t.Fatalf("audit exit=%d: %s", code, stderr)
	}
	var reports []auditReport
	if err := json.Unmarshal([]byte(out), &reports); err != nil || len(reports) != 1 {
		t.Fatalf("invalid audit response: %v, %s", err, out)
	}
	deep := reports[0].Deep
	if deep == nil || deep.Spectra != 3 || deep.Points != 21 || deep.PeaksPerScanMin != 7 || deep.PeaksPerScanMax != 7 {
		t.Fatalf("wrong deep audit statistics: %+v", deep)
	}
	if deep.MinRetentionSec != 15 || deep.MaxRetentionSec != 75 || deep.NonMonotonicRT != 0 {
		t.Fatalf("wrong normalized retention time: %+v", deep)
	}
}

func TestReportSummarizePartialJournal(t *testing.T) {
	journal := filepath.Join(t.TempDir(), "run.jsonl")
	payload := `# journal
{"status":"converted","scan_count":3,"point_count":21}
{"status":"warning","warnings":[{"code":"ANDI_USED_GLOBAL_TIME_UNIT"}]}
{"status":"failed","error_code":"OPEN_FAILED"}
{"status":"skipped"}
invalid line
`
	if err := os.WriteFile(journal, []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runCLI(t, "report", "summarize", "-json", journal)
	if code != exitOK {
		t.Fatalf("summarize exit=%d: %s", code, stderr)
	}
	var totals summaryAgg
	if err := json.Unmarshal([]byte(out), &totals); err != nil {
		t.Fatal(err)
	}
	if totals.Files != 4 || totals.Success != 1 || totals.Warning != 1 || totals.Failed != 1 || totals.Skipped != 1 || totals.Spectra != 3 || totals.Points != 21 {
		t.Fatalf("wrong totals: %+v", totals)
	}
	code, out, _ = runCLI(t, "report", "summarize", journal)
	if code != exitOK || !strings.Contains(out, "OPEN_FAILED") || !strings.Contains(out, "ANDI_USED_GLOBAL_TIME_UNIT") {
		t.Fatalf("missing diagnostic counts: %s", out)
	}
}

func TestConversionRejectsInvalidOptions(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"format", []string{"-format", "raw"}, "raw"},
		{"worker disagreement", []string{"-jobs", "2", "-workers", "3"}, "disagree"},
		{"source size", []string{"-max-source-bytes", "-1"}, "-1"},
		{"retention time policy", []string{"-rt-unit", "guess"}, "guess"},
		{"shard pair", []string{"-shard-index", "1"}, "must be given together"},
		{"file list and path", []string{"-file-list", "files.txt"}, "cannot be combined"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"convert"}, tc.args...)
			code, _, stderr := runCLI(t, append(args, "input.cdf")...)
			if code != exitUsage || !strings.Contains(stderr, tc.want) {
				t.Fatalf("exit=%d stderr=%s, want usage with %q", code, stderr, tc.want)
			}
		})
	}
}

func TestConversionResumeKeepsVerifiedOutput(t *testing.T) {
	dir := t.TempDir()
	code, _, stderr := runCLI(t, "fixtures", "-variant", "plain", "-scans", "3", "-points", "7", dir)
	if code != exitOK {
		t.Fatalf("fixtures exit=%d: %s", code, stderr)
	}
	src := filepath.Join(dir, "plain-01.cdf")
	outDir := filepath.Join(dir, "output")
	journal := filepath.Join(dir, "first.jsonl")
	summary := filepath.Join(dir, "report", "summary.json")
	code, _, stderr = runCLI(t, "convert", "-format", "mzML", "-format", "mzML", "-jobs", "1", "-out-dir", outDir,
		"-compress", "-compression-level", "1", "-verify", "-hash-source", "-hash-outputs", "-max-source-bytes", "1MB",
		"-log-format", "json", "-log-file", filepath.Join(dir, "convert.log"),
		"-report-json", summary, "-report-jsonl", journal, src)
	if code != exitOK {
		t.Fatalf("convert exit=%d: %s", code, stderr)
	}
	first := readConversionJournal(t, journal)
	if first.Status != "success" || len(first.Outputs) != 1 || first.Outputs[0].Format != "mzML" || first.ScanCount != 3 || first.PointCount != 21 {
		t.Fatalf("unexpected original conversion: %+v", first)
	}
	if _, err := os.Stat(summary); err != nil {
		t.Fatalf("aggregate report missing: %v", err)
	}
	resumedJournal := filepath.Join(dir, "resumed.jsonl")
	code, _, stderr = runCLI(t, "convert", "-format", "mzML", "-out-dir", outDir,
		"-resume", journal, "-report-jsonl", resumedJournal, src)
	if code != exitOK {
		t.Fatalf("resume exit=%d: %s", code, stderr)
	}
	resumed := readConversionJournal(t, resumedJournal)
	if resumed.Status != "skipped" || resumed.ErrorCode != "SKIPPED_RESUMED" {
		t.Fatalf("verified output was not resumed: %+v", resumed)
	}
}

func readConversionJournal(t *testing.T, path string) reportRecordOut {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record reportRecordOut
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("invalid single-record journal: %v, %s", err, data)
	}
	return record
}

func TestAuditIncludesEmptyAndMixedSpectra(t *testing.T) {
	dir := t.TempDir()
	code, _, stderr := runCLI(t, "fixtures", "-variant", "zero-point-scans,mixed-msn,irregular-points,nonutf8-metadata,packed", dir)
	if code != exitOK {
		t.Fatalf("fixtures exit=%d: %s", code, stderr)
	}
	code, out, stderr := runCLI(t, "audit", "-deep", "-json", filepath.Join(dir, "zero-point-scans-01.cdf"), filepath.Join(dir, "mixed-msn-01.cdf"))
	if code != exitOK {
		t.Fatalf("audit exit=%d: %s", code, stderr)
	}
	var reports []auditReport
	if err := json.Unmarshal([]byte(out), &reports); err != nil || len(reports) != 2 {
		t.Fatalf("invalid audit response: %v, %s", err, out)
	}
	empty, mixed := reports[0].Deep, reports[1].Deep
	if empty == nil || empty.Spectra != 12 || empty.EmptySpectra != 12 || empty.Points != 0 {
		t.Fatalf("empty scans were not preserved: %+v", empty)
	}
	if mixed == nil || mixed.Spectra != 36 || mixed.MSLevelCounts[1] != 24 || mixed.MSLevelCounts[2] != 12 {
		t.Fatalf("wrong mixed MS levels: %+v", mixed)
	}
	code, out, stderr = runCLI(t, "audit", "-deep", filepath.Join(dir, "irregular-points-01.cdf"))
	if code != exitOK || !strings.Contains(out, "4096") {
		t.Fatalf("irregular point count missing: exit=%d stderr=%s stdout=%s", code, stderr, out)
	}
	code, out, stderr = runCLI(t, "inspect", "-json", "-globals", "-vars", "2", filepath.Join(dir, "packed-01.cdf"))
	if code != exitOK {
		t.Fatalf("inspect exit=%d: %s", code, stderr)
	}
	var inspected []inspectReport
	if err := json.Unmarshal([]byte(out), &inspected); err != nil || len(inspected) != 1 {
		t.Fatalf("invalid inspection response: %v", err)
	}
	if !strings.Contains(out, "2 of") {
		t.Fatalf("inspect did not report the variable limit: %s", out)
	}
}

func TestConversionReportsSourceSizeLimitWithoutPublishing(t *testing.T) {
	dir := t.TempDir()
	code, _, stderr := runCLI(t, "fixtures", "-variant", "plain", "-scans", "3", "-points", "7", dir)
	if code != exitOK {
		t.Fatalf("fixtures exit=%d: %s", code, stderr)
	}
	src := filepath.Join(dir, "plain-01.cdf")
	journal := filepath.Join(dir, "run.jsonl")
	code, output, stderr := runCLI(t, "convert", "-format", "mzXML", "-max-source-bytes", "1b", "-report-jsonl", journal, src)
	if code != exitOK {
		t.Fatalf("size-limited convert exit=%d: %s", code, stderr)
	}
	record := readConversionJournal(t, journal)
	if record.Status != "skipped" || record.ErrorCode != "SOURCE_TOO_LARGE" || !strings.Contains(output, "above the") {
		t.Fatalf("missing source size diagnostic: %+v, output %q", record, output)
	}
	if _, err := os.Stat(filepath.Join(dir, "plain-01.mzXML")); !os.IsNotExist(err) {
		t.Fatalf("size-limited result published a file or returned an unexpected error: %v", err)
	}
}
