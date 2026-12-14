package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConvertIndexedMzMLVerifiesAndSupportsRandomAccess(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := runCLI(t, "fixtures", "-variant", "plain", "-scans", "3", "-points", "7", dir); code != exitOK {
		t.Fatalf("fixtures exit=%d: %s", code, stderr)
	}
	src := filepath.Join(dir, "plain-01.cdf")
	output := filepath.Join(dir, "plain-01.mzML")
	if code, _, stderr := runCLI(t, "convert", "-format", "mzML", "--indexed", "-compress", "-verify", src); code != exitOK {
		t.Fatalf("convert exit=%d: %s", code, stderr)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		XMLName  xml.Name `xml:"indexedmzML"`
		Offset   int64    `xml:"indexListOffset"`
		Checksum string   `xml:"fileChecksum"`
		Spectra  []struct {
			ID     string `xml:"idRef,attr"`
			Offset int64  `xml:",chardata"`
		} `xml:"indexList>index>offset"`
	}
	if err := xml.Unmarshal(data, &document); err != nil || len(document.Spectra) != 3 {
		t.Fatalf("invalid index: %v, %+v", err, document)
	}
	if document.Offset < 0 || document.Offset >= int64(len(data)) || !bytes.HasPrefix(data[document.Offset:], []byte("<indexList ")) {
		t.Fatalf("wrong indexOffset %d", document.Offset)
	}
	for _, spectrum := range document.Spectra {
		if spectrum.Offset < 0 || spectrum.Offset >= document.Offset {
			t.Fatalf("invalid spectrum offset: %+v", spectrum)
		}
		token, err := xml.NewDecoder(bytes.NewReader(data[spectrum.Offset:])).Token()
		start, ok := token.(xml.StartElement)
		if err != nil || !ok || start.Name.Local != "spectrum" {
			t.Fatalf("offset %d doesn't start a spectrum: %v, %v", spectrum.Offset, token, err)
		}
		matchingID := false
		for _, attr := range start.Attr {
			if attr.Name.Local == "id" && attr.Value == spectrum.ID {
				matchingID = true
			}
		}
		if !matchingID {
			t.Fatalf("offset points to wrong spectrum: %+v", spectrum)
		}
	}
	const checksumTag = "<fileChecksum>"
	checksumStart := bytes.Index(data, []byte(checksumTag))
	if checksumStart < 0 {
		t.Fatal("missing checksum tag")
	}
	checksumStart += len(checksumTag)
	if want := fmt.Sprintf("%x", sha1.Sum(data[:checksumStart])); document.Checksum != want {
		t.Fatalf("checksum = %s, want %s", document.Checksum, want)
	}
	wrongOffset := []byte(fmt.Sprintf(">%d</offset>", document.Spectra[0].Offset+1))
	originalOffset := []byte(fmt.Sprintf(">%d</offset>", document.Spectra[0].Offset))
	corruptIndex := bytes.Replace(data, originalOffset, wrongOffset, 1)
	if err := os.WriteFile(output, corruptIndex, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI(t, "validate", "-skip-sha1", src, output); code == exitOK || !strings.Contains(stderr, "spectrum index entry") {
		t.Fatalf("validator did not identify the wrong offset: exit=%d: %s", code, stderr)
	}

	indexOffsetTag := []byte("<indexListOffset>")
	duplicatePosition := bytes.Replace(data, indexOffsetTag,
		[]byte("<indexListOffset>0</indexListOffset><indexListOffset>"), 1)
	duplicateEntry := bytes.Replace(data, []byte("</index>"),
		[]byte("<offset idRef=\"extra\">1</offset></index>"), 1)
	for _, invalid := range []struct {
		data       []byte
		diagnostic string
	}{
		{duplicatePosition, "incorrect mzML indexListOffset"},
		{duplicateEntry, "unexpected additional entry"},
	} {
		if err := os.WriteFile(output, invalid.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if code, _, stderr := runCLI(t, "validate", "-skip-sha1", src, output); code == exitOK || !strings.Contains(stderr, invalid.diagnostic) {
			t.Fatalf("invalid index not diagnosed: %s", stderr)
		}
	}

	data[checksumStart] = 'x'
	if err := os.WriteFile(output, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := runCLI(t, "validate", src, output); code == exitOK || !strings.Contains(stderr, "fileChecksum mismatch") {
		t.Fatalf("validator did not identify the checksum corruption: exit=%d: %s", code, stderr)
	}
	if code, _, stderr := runCLI(t, "validate", "-skip-sha1", src, output); code != exitOK {
		t.Fatalf("skip-sha1 should leave index checks enabled and omit checksum validation: %s", stderr)
	}
}

func TestIndexedMzMLResumeDistinguishesOutputMode(t *testing.T) {
	dir := t.TempDir()
	if code, _, stderr := runCLI(t, "fixtures", "-variant", "plain", "-scans", "2", "-points", "2", dir); code != exitOK {
		t.Fatalf("fixtures exit=%d: %s", code, stderr)
	}
	source := filepath.Join(dir, "plain-01.cdf")
	plain := filepath.Join(dir, "plain.jsonl")
	indexed := filepath.Join(dir, "indexed.jsonl")
	resumed := filepath.Join(dir, "resumed.jsonl")
	for _, step := range []struct {
		name    string
		journal string
		options []string
		status  string
	}{
		{"default", plain, nil, "success"},
		{"change mode", indexed, []string{"-indexed", "-overwrite", "-resume", plain}, "success"},
		{"same mode", resumed, []string{"-indexed=true", "-resume", indexed}, "skipped"},
	} {
		t.Run(step.name, func(t *testing.T) {
			args := append([]string{"convert", "-format", "mzML", "-report-jsonl", step.journal}, step.options...)
			if code, _, stderr := runCLI(t, append(args, source)...); code != exitOK {
				t.Fatalf("convert exit=%d: %s", code, stderr)
			}
			if got := readConversionJournal(t, step.journal); got.Status != step.status {
				t.Fatalf("unexpected journal status: %+v", got)
			}
		})
	}
}
