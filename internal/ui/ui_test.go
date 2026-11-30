package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestLevelsWithoutColor(t *testing.T) {
	var out, errOut bytes.Buffer
	p := New(&out, &errOut, false, false)

	p.Info("info line")
	p.Detail("detail line")
	p.OK("done")
	p.Warn("careful")
	p.Error("boom")

	wantOut := "info line\ndetail line\n[ok] done\n"
	if out.String() != wantOut {
		t.Errorf("out = %q, want %q", out.String(), wantOut)
	}
	wantErr := "[warn] careful\n[error] boom\n"
	if errOut.String() != wantErr {
		t.Errorf("err = %q, want %q", errOut.String(), wantErr)
	}
}

func TestLevelsWithColor(t *testing.T) {
	var out, errOut bytes.Buffer
	p := New(&out, &errOut, true, true)

	p.OK("done")
	p.Detail("detail line")
	p.Warn("careful")
	p.Error("boom")

	if !strings.Contains(out.String(), "\x1b[32m✓\x1b[0m done") {
		t.Errorf("ok line = %q", out.String())
	}
	if !strings.Contains(out.String(), "\x1b[90mdetail line\x1b[0m") {
		t.Errorf("detail line = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "\x1b[33m⚠\x1b[0m careful") {
		t.Errorf("warn line = %q", errOut.String())
	}
	if !strings.Contains(errOut.String(), "\x1b[31m✗\x1b[0m boom") {
		t.Errorf("error line = %q", errOut.String())
	}
}

func TestTableAlignmentWithAccents(t *testing.T) {
	var out bytes.Buffer
	p := New(&out, &out, false, false)
	p.Table([][]string{
		{"name", "state"},
		{"ñandú", "ok"},
		{"api", "missing"},
	})

	want := "name   state\nñandú  ok\napi    missing\n"
	if out.String() != want {
		t.Errorf("table =\n%q\nwant\n%q", out.String(), want)
	}
}

func TestColorCapableWithBuffer(t *testing.T) {
	var out bytes.Buffer
	if ColorCapable(&out) {
		t.Error("a bytes.Buffer is reported as a terminal")
	}
}

func TestProgressOnlyWhenEnabled(t *testing.T) {
	var errOut bytes.Buffer
	p := New(&errOut, &errOut, false, false)
	p.StartProgress("cloning")
	p.StopProgress()
	if errOut.Len() != 0 {
		t.Errorf("progress wrote %q while disabled", errOut.String())
	}

	p.Progress = true
	p.StartProgress("cloning")
	if !strings.Contains(errOut.String(), "… cloning") {
		t.Errorf("progress = %q", errOut.String())
	}
	p.StopProgress()
	if !strings.HasSuffix(errOut.String(), "\r") {
		t.Errorf("progress was not cleared: %q", errOut.String())
	}
}
