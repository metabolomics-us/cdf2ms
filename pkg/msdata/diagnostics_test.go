package msdata

import (
	"errors"
	"io"
	"testing"
)

func TestWarningDetailDoesNotOverwriteRetainedWarning(t *testing.T) {
	d := Diagnostics{limit: 1}
	d.WarnDetail(CodeNumericMismatch, 1, "first evidence", "first warning")
	d.WarnDetail(CodeNumericPrecisionLoss, 2, "suppressed evidence", "suppressed warning")
	if len(d.Warnings) != 1 || d.Warnings[0].Detail != "first evidence" {
		t.Fatalf("retained warning was changed: %+v", d.Warnings)
	}
	if got := d.Count(CodeNumericPrecisionLoss); got != 1 {
		t.Errorf("suppressed warning count = %d, want 1", got)
	}
}

func TestDiagnosticsRetainsFirstFatalAndBoundsWarnings(t *testing.T) {
	var d Diagnostics
	if d.Failed() || d.Err() != nil || d.CountMap() != nil || d.Count(CodeNumericMismatch) != 0 {
		t.Fatal("empty diagnostics reports a failure or counts")
	}
	for scan := 1; scan <= MaxPerCode+2; scan++ {
		d.Warn(CodeNumericMismatch, scan, "warning for scan %d", scan)
	}
	if len(d.Warnings) != MaxPerCode || d.Warnings[MaxPerCode-1].Scan != MaxPerCode {
		t.Fatalf("retained warnings = %+v", d.Warnings)
	}
	counts := d.CountMap()
	if counts[CodeNumericMismatch] != MaxPerCode+2 {
		t.Fatalf("counts = %v", counts)
	}
	counts[CodeNumericMismatch] = 0
	if d.Count(CodeNumericMismatch) != MaxPerCode+2 {
		t.Fatal("editing a count snapshot changed diagnostics")
	}
	d.Fail(CodeOpenFailed, 2, "first error")
	d.Fail(CodeReportWriteFailed, 3, "second error")
	if !d.Failed() || d.Fatal.Scan != 2 || d.Err().Error() != "OPEN_FAILED: first error" {
		t.Fatalf("wrong fatal diagnostic: %+v", d.Fatal)
	}
}

func TestTypedErrorKeepsCodeAndCause(t *testing.T) {
	err := WrapError(CodeCountMismatch, io.ErrUnexpectedEOF, "reading scan %d", 4)
	if !errors.Is(err, ErrCountMismatch) || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("lost category or cause: %v", err)
	}
	if CodeOf(err) != CodeCountMismatch || CodeOf(io.EOF) != "" {
		t.Fatalf("unexpected machine error code: %q", CodeOf(err))
	}
	if got := NewError(CodeCancelled, "stopped").Error(); got != "CANCELLED: stopped" {
		t.Errorf("unexpected error message: %q", got)
	}
}
