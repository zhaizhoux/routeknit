package route

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strings"
)

// CandidateResult captures one model's observed eval or shadow-replay outcome on a request.
type CandidateResult struct {
	CostUSD   float64 `json:"cost_usd"`
	LatencyMS float64 `json:"latency_ms"`
	Passed    bool    `json:"passed"`
}

// RequestRecord represents one historical LLM request with observed outcomes across candidate models.
type RequestRecord struct {
	ID          string                     `json:"id"`
	Prompt      string                     `json:"prompt,omitempty"`
	InputTokens int                        `json:"input_tokens"`
	HasTools    bool                       `json:"has_tools,omitempty"`
	NeedsJSON   bool                       `json:"needs_json,omitempty"`
	Complexity  string                     `json:"complexity,omitempty"` // low, medium, high
	Candidates  map[string]CandidateResult `json:"candidates"`
}

// Rule matches requests to a target model. First matching rule wins.
type Rule struct {
	Name            string   `json:"name"`
	TargetModel     string   `json:"target_model"`
	MatchComplexity []string `json:"match_complexity,omitempty"`
	MinInputTokens  int      `json:"min_input_tokens,omitempty"`
	MaxInputTokens  int      `json:"max_input_tokens,omitempty"`
	RequireTools    *bool    `json:"require_tools,omitempty"`
	RequireJSON     *bool    `json:"require_json,omitempty"`
	PromptRegex     string   `json:"prompt_regex,omitempty"`
}

// Policy defines an ordered multi-model routing policy.
type Policy struct {
	Name          string `json:"name"`
	DefaultModel  string `json:"default_model"`
	FallbackModel string `json:"fallback_model,omitempty"`
	Rules         []Rule `json:"rules"`
}

// ModelBreakdown tracks spend, volume, pass rate, and latency per routed model.
type ModelBreakdown struct {
	Model        string  `json:"model"`
	Requests     int     `json:"requests"`
	SharePct     float64 `json:"share_pct"`
	Passed       int     `json:"passed"`
	PassRatePct  float64 `json:"pass_rate_pct"`
	CostUSD      float64 `json:"cost_usd"`
	AvgLatencyMS float64 `json:"avg_latency_ms"`
}

// RegressionCase identifies a request where the baseline model passed but the routed model failed.
type RegressionCase struct {
	RequestID     string  `json:"request_id"`
	RuleName      string  `json:"rule_name"`
	RoutedModel   string  `json:"routed_model"`
	BaselineModel string  `json:"baseline_model"`
	SavedUSD      float64 `json:"saved_usd"`
}

// SimReport aggregates full simulation metrics for one routing policy.
type SimReport struct {
	PolicyName        string           `json:"policy_name"`
	BaselineModel     string           `json:"baseline_model"`
	TotalRequests     int              `json:"total_requests"`
	PassedCount       int              `json:"passed_count"`
	PassRatePct       float64          `json:"pass_rate_pct"`
	TotalCostUSD      float64          `json:"total_cost_usd"`
	CostPerPassedTask float64          `json:"cost_per_passed_task"`
	AvgLatencyMS      float64          `json:"avg_latency_ms"`
	P95LatencyMS      float64          `json:"p95_latency_ms"`
	BaselineCostUSD   float64          `json:"baseline_cost_usd"`
	BaselinePassPct   float64          `json:"baseline_pass_pct"`
	CostSavingsUSD    float64          `json:"cost_savings_usd"`
	CostSavingsPct    float64          `json:"cost_savings_pct"`
	QualityDeltaPP    float64          `json:"quality_delta_pp"`
	Models            []ModelBreakdown `json:"models"`
	Regressions       []RegressionCase `json:"regressions,omitempty"`
}

// LoadPolicy parses a routing policy JSON file.
func LoadPolicy(path string) (*Policy, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read policy %s: %w", path, err)
	}
	var p Policy
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("parse policy %s: %w", path, err)
	}
	if strings.TrimSpace(p.DefaultModel) == "" {
		return nil, fmt.Errorf("policy %s missing default_model", path)
	}
	return &p, nil
}

// LoadRequests parses a JSONL file of multi-model request records.
func LoadRequests(path string) ([]RequestRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	var recs []RequestRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNum := 0
	for sc.Scan() {
		lineNum++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var r RequestRecord
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			return nil, fmt.Errorf("%s line %d: invalid json: %w", path, lineNum, err)
		}
		if len(r.Candidates) == 0 {
			return nil, fmt.Errorf("%s line %d: missing candidates map", path, lineNum)
		}
		recs = append(recs, r)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, fmt.Errorf("%s contains 0 request records", path)
	}
	return recs, nil
}

type compiledRule struct {
	rule Rule
	re   *regexp.Regexp
}

func compileRules(rules []Rule) ([]compiledRule, error) {
	out := make([]compiledRule, 0, len(rules))
	for _, r := range rules {
		var re *regexp.Regexp
		if strings.TrimSpace(r.PromptRegex) != "" {
			c, err := regexp.Compile(r.PromptRegex)
			if err != nil {
				return nil, fmt.Errorf("rule %q invalid prompt_regex: %w", r.Name, err)
			}
			re = c
		}
		out = append(out, compiledRule{rule: r, re: re})
	}
	return out, nil
}

func (cr compiledRule) matches(req RequestRecord) bool {
	r := cr.rule
	if len(r.MatchComplexity) > 0 {
		ok := false
		for _, c := range r.MatchComplexity {
			if strings.EqualFold(strings.TrimSpace(c), strings.TrimSpace(req.Complexity)) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	if r.MinInputTokens > 0 && req.InputTokens < r.MinInputTokens {
		return false
	}
	if r.MaxInputTokens > 0 && req.InputTokens > r.MaxInputTokens {
		return false
	}
	if r.RequireTools != nil && req.HasTools != *r.RequireTools {
		return false
	}
	if r.RequireJSON != nil && req.NeedsJSON != *r.RequireJSON {
		return false
	}
	if cr.re != nil && !cr.re.MatchString(req.Prompt) {
		return false
	}
	return true
}

// Simulate replays historical requests under policy and compares cost, quality, and latency vs baselineModel.
func Simulate(policy Policy, reqs []RequestRecord, baselineModel string) (*SimReport, error) {
	if len(reqs) == 0 {
		return nil, fmt.Errorf("no requests to simulate")
	}
	compiled, err := compileRules(policy.Rules)
	if err != nil {
		return nil, err
	}
	if baselineModel == "" {
		baselineModel = policy.DefaultModel
	}

	rep := &SimReport{
		PolicyName:    policy.Name,
		BaselineModel: baselineModel,
		TotalRequests: len(reqs),
	}

	type acc struct {
		reqs   int
		passed int
		cost   float64
		latSum float64
	}
	byModel := make(map[string]*acc)
	latencies := make([]float64, 0, len(reqs))
	var (
		totalLat      float64
		baselinePass  int
		baselineCount int
	)

	for _, req := range reqs {
		chosenModel := policy.DefaultModel
		chosenRule := "default"
		for _, cr := range compiled {
			if cr.matches(req) {
				chosenModel = cr.rule.TargetModel
				chosenRule = cr.rule.Name
				break
			}
		}

		res, ok := req.Candidates[chosenModel]
		if !ok && policy.FallbackModel != "" {
			if fb, fok := req.Candidates[policy.FallbackModel]; fok {
				chosenModel = policy.FallbackModel
				res = fb
				ok = true
			}
		}
		if !ok {
			return nil, fmt.Errorf("request %q missing candidate outcome for model %q", req.ID, chosenModel)
		}

		rep.TotalCostUSD += res.CostUSD
		totalLat += res.LatencyMS
		latencies = append(latencies, res.LatencyMS)
		if res.Passed {
			rep.PassedCount++
		}

		a := byModel[chosenModel]
		if a == nil {
			a = &acc{}
			byModel[chosenModel] = a
		}
		a.reqs++
		if res.Passed {
			a.passed++
		}
		a.cost += res.CostUSD
		a.latSum += res.LatencyMS

		if baseRes, bok := req.Candidates[baselineModel]; bok {
			baselineCount++
			rep.BaselineCostUSD += baseRes.CostUSD
			if baseRes.Passed {
				baselinePass++
			}
			if baseRes.Passed && !res.Passed {
				rep.Regressions = append(rep.Regressions, RegressionCase{
					RequestID:     req.ID,
					RuleName:      chosenRule,
					RoutedModel:   chosenModel,
					BaselineModel: baselineModel,
					SavedUSD:      baseRes.CostUSD - res.CostUSD,
				})
			}
		}
	}

	rep.PassRatePct = float64(rep.PassedCount) * 100.0 / float64(len(reqs))
	rep.AvgLatencyMS = totalLat / float64(len(reqs))
	rep.P95LatencyMS = percentile(latencies, 0.95)
	if rep.PassedCount > 0 {
		rep.CostPerPassedTask = rep.TotalCostUSD / float64(rep.PassedCount)
	}
	if baselineCount > 0 {
		rep.BaselinePassPct = float64(baselinePass) * 100.0 / float64(baselineCount)
		rep.QualityDeltaPP = rep.PassRatePct - rep.BaselinePassPct
		rep.CostSavingsUSD = rep.BaselineCostUSD - rep.TotalCostUSD
		if rep.BaselineCostUSD > 0 {
			rep.CostSavingsPct = (rep.CostSavingsUSD / rep.BaselineCostUSD) * 100.0
		}
	}

	var models []string
	for m := range byModel {
		models = append(models, m)
	}
	sort.Strings(models)
	for _, m := range models {
		a := byModel[m]
		rep.Models = append(rep.Models, ModelBreakdown{
			Model:        m,
			Requests:     a.reqs,
			SharePct:     float64(a.reqs) * 100.0 / float64(len(reqs)),
			Passed:       a.passed,
			PassRatePct:  float64(a.passed) * 100.0 / float64(a.reqs),
			CostUSD:      a.cost,
			AvgLatencyMS: a.latSum / float64(a.reqs),
		})
	}
	return rep, nil
}

// CheckGate evaluates CI quality and budget thresholds, returning human-readable failure messages.
func CheckGate(rep *SimReport, minPassPct, maxDropPP, maxCostUSD float64) []string {
	var errs []string
	if minPassPct > 0 && rep.PassRatePct < minPassPct {
		errs = append(errs, fmt.Sprintf("pass rate %.1f%% is below --min-pass-rate %.1f%%", rep.PassRatePct, minPassPct))
	}
	if maxDropPP >= 0 && (-rep.QualityDeltaPP) > maxDropPP {
		errs = append(errs, fmt.Sprintf("quality drop %.1fpp vs %s exceeds --max-quality-drop %.1fpp", -rep.QualityDeltaPP, rep.BaselineModel, maxDropPP))
	}
	if maxCostUSD > 0 && rep.TotalCostUSD > maxCostUSD {
		errs = append(errs, fmt.Sprintf("total spend $%.4f exceeds --max-cost $%.4f", rep.TotalCostUSD, maxCostUSD))
	}
	return errs
}

func percentile(xs []float64, p float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	cp := append([]float64(nil), xs...)
	sort.Float64s(cp)
	idx := int(math.Ceil(p*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

func bp(v bool) *bool { return &v }

// DemoDataset returns a 20-request multi-model production shadow log across 3 complexity tiers.
func DemoDataset() []RequestRecord {
	reqs := make([]RequestRecord, 0, 20)
	// 10 low-complexity FAQ/classification prompts: mini/flash tie frontier at 1/12th cost!
	for i := 1; i <= 10; i++ {
		reqs = append(reqs, RequestRecord{
			ID:          fmt.Sprintf("req-low-%02d", i),
			Prompt:      "Classify support ticket urgency and extract order ID.",
			InputTokens: 450 + i*25,
			NeedsJSON:   true,
			Complexity:  "low",
			Candidates: map[string]CandidateResult{
				"claude-3-7-sonnet": {CostUSD: 0.0180, LatencyMS: 1450, Passed: true},
				"gpt-4o-mini":       {CostUSD: 0.0014, LatencyMS: 380, Passed: true},
				"gemini-2.5-flash":  {CostUSD: 0.0011, LatencyMS: 310, Passed: true},
			},
		})
	}
	// 5 medium-complexity JSON/tool-calling workflows: gpt-4o-mini handles 4/5, frontier 5/5, flash 4/5
	for i := 1; i <= 5; i++ {
		miniOK := i != 5
		reqs = append(reqs, RequestRecord{
			ID:          fmt.Sprintf("req-med-%02d", i),
			Prompt:      "Generate SQL query using schema tool and summarize metrics.",
			InputTokens: 2100 + i*180,
			HasTools:    true,
			NeedsJSON:   true,
			Complexity:  "medium",
			Candidates: map[string]CandidateResult{
				"claude-3-7-sonnet": {CostUSD: 0.0420, LatencyMS: 2200, Passed: true},
				"gpt-4o-mini":       {CostUSD: 0.0042, LatencyMS: 690, Passed: miniOK},
				"gemini-2.5-flash":  {CostUSD: 0.0036, LatencyMS: 590, Passed: i <= 3},
			},
		})
	}
	// 5 high-complexity multi-file debugging / reasoning tasks: frontier passes 5/5, cheap models fail 4/5!
	for i := 1; i <= 5; i++ {
		reqs = append(reqs, RequestRecord{
			ID:          fmt.Sprintf("req-high-%02d", i),
			Prompt:      "Diagnose distributed deadlock across raft consensus logs and write minimal Go patch.",
			InputTokens: 6400 + i*400,
			HasTools:    true,
			Complexity:  "high",
			Candidates: map[string]CandidateResult{
				"claude-3-7-sonnet": {CostUSD: 0.0950, LatencyMS: 3800, Passed: true},
				"gpt-4o-mini":       {CostUSD: 0.0110, LatencyMS: 1200, Passed: i == 1},
				"gemini-2.5-flash":  {CostUSD: 0.0095, LatencyMS: 1050, Passed: i == 1},
			},
		})
	}
	return reqs
}

// DemoPolicies returns three comparative policies: Always Frontier, Naive Cheap, and Smart Tiered.
func DemoPolicies() (Policy, Policy, Policy) {
	frontier := Policy{
		Name:         "always-frontier",
		DefaultModel: "claude-3-7-sonnet",
	}
	naiveCheap := Policy{
		Name:         "naive-all-flash",
		DefaultModel: "gemini-2.5-flash",
	}
	smartTiered := Policy{
		Name:          "smart-tiered-v1",
		DefaultModel:  "claude-3-7-sonnet",
		FallbackModel: "claude-3-7-sonnet",
		Rules: []Rule{
			{
				Name:            "low-complexity-fast-tier",
				TargetModel:     "gemini-2.5-flash",
				MatchComplexity: []string{"low"},
				MaxInputTokens:  1500,
			},
			{
				Name:            "medium-tool-mini-tier",
				TargetModel:     "gpt-4o-mini",
				MatchComplexity: []string{"medium"},
				RequireTools:    bp(true),
				MaxInputTokens:  4000,
			},
		},
	}
	return frontier, naiveCheap, smartTiered
}
