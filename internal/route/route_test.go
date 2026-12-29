package route

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSimulateDemoPoliciesAndGate(t *testing.T) {
	reqs := DemoDataset()
	pFront, pCheap, pSmart := DemoPolicies()

	rFront, err := Simulate(pFront, reqs, "claude-3-7-sonnet")
	if err != nil {
		t.Fatalf("simulate frontier: %v", err)
	}
	rCheap, err := Simulate(pCheap, reqs, "claude-3-7-sonnet")
	if err != nil {
		t.Fatalf("simulate cheap: %v", err)
	}
	rSmart, err := Simulate(pSmart, reqs, "claude-3-7-sonnet")
	if err != nil {
		t.Fatalf("simulate smart: %v", err)
	}

	if rFront.PassRatePct != 100.0 || rFront.CostSavingsPct != 0.0 {
		t.Errorf("unexpected frontier stats: %+v", rFront)
	}
	if rCheap.PassRatePct >= 80.0 {
		t.Errorf("expected naive cheap pass rate drop, got %.1f%%", rCheap.PassRatePct)
	}
	if rSmart.PassRatePct < 94.0 || rSmart.CostSavingsPct < 35.0 {
		t.Errorf("expected smart tiered strong savings + high pass rate, got pass=%.1f%% save=%.1f%%",
			rSmart.PassRatePct, rSmart.CostSavingsPct)
	}
	if len(rSmart.Regressions) != 1 {
		t.Errorf("expected 1 regression case in smart policy, got %d", len(rSmart.Regressions))
	}

	if errs := CheckGate(rSmart, 90.0, 6.0, 0.60); len(errs) != 0 {
		t.Errorf("expected smart policy to pass gate, got %v", errs)
	}
	if errs := CheckGate(rCheap, 90.0, 6.0, 0.01); len(errs) != 3 {
		t.Errorf("expected naive cheap policy to fail all 3 gates, got %v", errs)
	}

	all := []*SimReport{rFront, rCheap, rSmart}
	if !strings.Contains(FormatTable(rSmart), "smart-tiered-v1") ||
		!strings.Contains(FormatCompareTable(all), "always-frontier") ||
		!strings.Contains(FormatMarkdown(all), "| `smart-tiered-v1` |") ||
		!strings.Contains(FormatHTML(all), "<svg") {
		t.Errorf("render outputs incomplete")
	}
	js, err := FormatJSON(rSmart)
	if err != nil || !strings.Contains(string(js), `"smart-tiered-v1"`) {
		t.Errorf("FormatJSON unexpected: err=%v", err)
	}
}

func TestLoadPolicyRequestsAndRuleMatching(t *testing.T) {
	dir := t.TempDir()
	polPath := filepath.Join(dir, "policy.json")
	reqPath := filepath.Join(dir, "reqs.jsonl")

	_, _, smart := DemoPolicies()
	smart.Rules = append(smart.Rules, Rule{
		Name:        "regex-sql",
		TargetModel: "gpt-4o-mini",
		PromptRegex: `(?i)\bSQL\b`,
	})
	pb, _ := json.Marshal(smart)
	_ = os.WriteFile(polPath, pb, 0o644)

	var sb strings.Builder
	for _, r := range DemoDataset()[:4] {
		b, _ := json.Marshal(r)
		sb.Write(b)
		sb.WriteByte('\n')
	}
	_ = os.WriteFile(reqPath, []byte(sb.String()), 0o644)

	loadedPol, err := LoadPolicy(polPath)
	if err != nil || loadedPol.Name != smart.Name {
		t.Fatalf("LoadPolicy failed: err=%v pol=%+v", err, loadedPol)
	}
	loadedReqs, err := LoadRequests(reqPath)
	if err != nil || len(loadedReqs) != 4 {
		t.Fatalf("LoadRequests failed: err=%v len=%d", err, len(loadedReqs))
	}

	if _, err := LoadPolicy("/nonexistent/policy.json"); err == nil {
		t.Error("expected missing policy error")
	}
	if _, err := LoadRequests("/nonexistent/reqs.jsonl"); err == nil {
		t.Error("expected missing requests error")
	}
	badPol := Policy{Name: "bad", DefaultModel: "gpt-4o", Rules: []Rule{{Name: "r", TargetModel: "m", PromptRegex: "[bad"}}}
	if _, err := Simulate(badPol, loadedReqs, "gpt-4o"); err == nil {
		t.Error("expected invalid regex error")
	}
}
