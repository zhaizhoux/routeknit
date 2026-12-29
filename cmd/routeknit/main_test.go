package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhaizhoux/routeknit/internal/route"
)

func TestCLIDemoVersionHelp(t *testing.T) {
	dir := t.TempDir()
	htmlPath := filepath.Join(dir, "sim.html")
	var out, errBuf bytes.Buffer

	if code := run([]string{"version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "routeknit v") {
		t.Fatalf("version failed: code=%d", code)
	}
	out.Reset()
	if code := run([]string{"--help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "routeknit sim") {
		t.Fatalf("help failed: code=%d", code)
	}
	out.Reset()
	if code := run([]string{"demo", "--html", htmlPath}, &out, &errBuf); code != 0 {
		t.Fatalf("demo failed: code=%d err=%q", code, errBuf.String())
	}
	for _, want := range []string{"always-frontier", "naive-all-flash", "smart-tiered-v1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("demo missing %q:\n%s", want, out.String())
		}
	}
	if b, err := os.ReadFile(htmlPath); err != nil || !strings.Contains(string(b), "<svg") {
		t.Errorf("expected SVG html dashboard, err=%v", err)
	}
}

func TestCLISimGatesAndFormats(t *testing.T) {
	dir := t.TempDir()
	polPath := filepath.Join(dir, "policy.json")
	logPath := filepath.Join(dir, "reqs.jsonl")

	_, pCheap, pSmart := route.DemoPolicies()
	pb, _ := json.Marshal(pSmart)
	_ = os.WriteFile(polPath, pb, 0o644)

	var sb strings.Builder
	for _, r := range route.DemoDataset() {
		b, _ := json.Marshal(r)
		sb.Write(b)
		sb.WriteByte('\n')
	}
	_ = os.WriteFile(logPath, []byte(sb.String()), 0o644)

	var out, errBuf bytes.Buffer
	if code := run([]string{"sim", "--policy", polPath, "--log", logPath, "--baseline", "claude-3-7-sonnet", "--min-pass-rate", "90", "--max-quality-drop", "6", "--format", "json"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected smart policy pass, got code=%d err=%q", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"smart-tiered-v1"`) {
		t.Errorf("unexpected json:\n%s", out.String())
	}

	// Cheap policy must fail quality gate (exit 1)
	cheapPath := filepath.Join(dir, "cheap.json")
	cb, _ := json.Marshal(pCheap)
	_ = os.WriteFile(cheapPath, cb, 0o644)
	out.Reset()
	errBuf.Reset()
	if code := run([]string{"sim", "--policy", cheapPath, "--log", logPath, "--baseline", "claude-3-7-sonnet", "--min-pass-rate", "90", "--format", "markdown"}, &out, &errBuf); code != 1 {
		t.Fatalf("expected exit 1 on cheap policy quality gate, got %d", code)
	}
	if !strings.Contains(errBuf.String(), "GATE FAIL") {
		t.Errorf("expected GATE FAIL message, got %q", errBuf.String())
	}

	if code := run(nil, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on empty args, got %d", code)
	}
	if code := run([]string{"sim"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on missing flags, got %d", code)
	}
}
