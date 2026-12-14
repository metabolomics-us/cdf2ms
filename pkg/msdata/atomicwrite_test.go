package msdata

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPromotePublishesCompleteHashedArtifact(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "converted.mzML")
	scratch := TempPathFor(target, dir)
	if scratch != TempPathFor(target, "") {
		t.Fatalf("same-directory scratch paths differ: %s", scratch)
	}
	file, err := os.OpenFile(scratch, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	writer := NewHashWriter(file)
	content := []byte("<mzML></mzML>")
	n, writeErr := writer.Write(content)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil || n != len(content) || writer.Bytes != int64(n) {
		t.Fatalf("incomplete scratch write: %d, %v, %v", n, writeErr, closeErr)
	}
	if got, want := writer.HexDigest(), fmt.Sprintf("%x", sha256.Sum256(content)); got != want {
		t.Fatalf("digest = %s, want %s", got, want)
	}
	if err := Promote(scratch, target); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != string(content) {
		t.Fatalf("published output = %q, %v", data, err)
	}
	if err := Promote(scratch, target); !errors.Is(err, ErrWriteFailed) {
		t.Fatalf("missing scratch returned %v", err)
	}
	data, err = os.ReadFile(target)
	if err != nil || string(data) != string(content) {
		t.Fatalf("failed promotion changed output: %q, %v", data, err)
	}
}
