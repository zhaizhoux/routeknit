package route

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// FormatTable renders a crisp terminal routing simulation report.
func FormatTable(r *SimReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "routeknit — Multi-Model LLM Routing Policy Simulator\n")
	fmt.Fprintf(&b, "============================================================\n")
	fmt.Fprintf(&b, "Policy       : %s (baseline: %s | n=%d requests)\n", r.PolicyName, r.BaselineModel, r.TotalRequests)
	fmt.Fprintf(&b, "Quality      : %.1f%% pass (%d/%d) | delta vs baseline: %+.1fpp\n",
		r.PassRatePct, r.PassedCount, r.TotalRequests, r.QualityDeltaPP)
	fmt.Fprintf(&b, "Cost         : $%.4f (baseline $%.4f | saved $%.4f / %.1f%%)\n",
		r.TotalCostUSD, r.BaselineCostUSD, r.CostSavingsUSD, r.CostSavingsPct)
	fmt.Fprintf(&b, "Latency      : avg=%.0fms | p95=%.0fms | $/passed=$%.4f\n",
		r.AvgLatencyMS, r.P95LatencyMS, r.CostPerPassedTask)

	b.WriteString("\nModel Mix\n------------------------------------------------------------\n")
	for _, m := range r.Models {
		fmt.Fprintf(&b, "  %-20s reqs=%-3d (%5.1f%%)  pass=%5.1f%%  cost=$%-7.4f  avg=%.0fms\n",
			m.Model, m.Requests, m.SharePct, m.PassRatePct, m.CostUSD, m.AvgLatencyMS)
	}

	if len(r.Regressions) > 0 {
		b.WriteString("\nQuality Regressions (Baseline PASS -> Routed FAIL)\n------------------------------------------------------------\n")
		for _, reg := range r.Regressions {
			fmt.Fprintf(&b, "  - %-12s rule=%-24s %s -> %s (saved $%.4f)\n",
				reg.RequestID, reg.RuleName, reg.BaselineModel, reg.RoutedModel, reg.SavedUSD)
		}
	}
	return b.String()
}

// FormatCompareTable renders a compact side-by-side policy matrix.
func FormatCompareTable(reports []*SimReport) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Policy Comparison Matrix\n")
	fmt.Fprintf(&b, "========================================================================\n")
	fmt.Fprintf(&b, "  %-18s %-10s %-10s %-10s %-9s %-8s\n", "Policy", "Pass Rate", "Delta", "Cost USD", "Savings", "p95 ms")
	fmt.Fprintf(&b, "  ----------------------------------------------------------------------\n")
	for _, r := range reports {
		fmt.Fprintf(&b, "  %-18s %6.1f%%    %+6.1fpp   $%-8.4f  %6.1f%%   %6.0f\n",
			r.PolicyName, r.PassRatePct, r.QualityDeltaPP, r.TotalCostUSD, r.CostSavingsPct, r.P95LatencyMS)
	}
	return b.String()
}

// FormatMarkdown renders a PR-ready markdown comparison table.
func FormatMarkdown(reports []*SimReport) string {
	var b strings.Builder
	b.WriteString("### routeknit Multi-Model Routing Simulation\n\n")
	b.WriteString("| Policy | Pass Rate | Quality Delta | Total Cost | Cost Savings | p95 Latency |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, r := range reports {
		fmt.Fprintf(&b, "| `%s` | %.1f%% | %+.1fpp | $%.4f | %.1f%% | %.0fms |\n",
			r.PolicyName, r.PassRatePct, r.QualityDeltaPP, r.TotalCostUSD, r.CostSavingsPct, r.P95LatencyMS)
	}
	return b.String()
}

// FormatHTML renders a zero-CDN standalone SVG Cost-vs-Quality dashboard.
func FormatHTML(reports []*SimReport) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><title>routeknit Routing Simulation</title><style>`)
	b.WriteString(`body{font-family:system-ui,-apple-system,sans-serif;background:#0f172a;color:#e2e8f0;margin:0;padding:28px;line-height:1.5}`)
	b.WriteString(`.wrap{max-width:920px;margin:0 auto}.card{background:#1e293b;border:1px solid #334155;border-radius:12px;padding:18px;margin-bottom:16px}`)
	b.WriteString(`table{width:100%;border-collapse:collapse}th,td{text-align:left;padding:8px;border-bottom:1px solid #334155;font-size:13px}`)
	b.WriteString(`</style></head><body><div class="wrap"><h1>routeknit — Cost vs Quality Simulation</h1>`)

	maxCost := 0.0001
	for _, r := range reports {
		if r.TotalCostUSD > maxCost {
			maxCost = r.TotalCostUSD
		}
	}

	b.WriteString(`<div class="card"><h3>Cost Savings & Quality Retention</h3><svg viewBox="0 0 640 180" width="100%" height="180" xmlns="http://www.w3.org/2000/svg">`)
	colors := []string{"#38bdf8", "#f87171", "#34d399", "#fbbf24"}
	for i, r := range reports {
		y := 16 + i*48
		col := colors[i%len(colors)]
		wPass := r.PassRatePct * 3.0
		wCost := (r.TotalCostUSD / maxCost) * 300.0
		fmt.Fprintf(&b, `<text x="6" y="%d" fill="#f8fafc" font-size="13">%s</text>`, y+14, html.EscapeString(r.PolicyName))
		fmt.Fprintf(&b, `<rect x="170" y="%d" width="%.1f" height="14" rx="4" fill="%s"/>`, y, wPass, col)
		fmt.Fprintf(&b, `<text x="480" y="%d" fill="#cbd5e1" font-size="12">Pass %.1f%%</text>`, y+12, r.PassRatePct)
		fmt.Fprintf(&b, `<rect x="170" y="%d" width="%.1f" height="10" rx="3" fill="#64748b"/>`, y+18, wCost)
		fmt.Fprintf(&b, `<text x="480" y="%d" fill="#94a3b8" font-size="12">Cost $%.4f (-%.1f%%)</text>`, y+28, r.TotalCostUSD, r.CostSavingsPct)
	}
	b.WriteString(`</svg></div><div class="card"><h3>Policy Breakdown</h3><table><tr><th>Policy</th><th>Pass Rate</th><th>Delta</th><th>Total Cost</th><th>Savings</th><th>p95 Latency</th></tr>`)
	for _, r := range reports {
		fmt.Fprintf(&b, `<tr><td><code>%s</code></td><td>%.1f%%</td><td>%+.1fpp</td><td>$%.4f</td><td>%.1f%%</td><td>%.0fms</td></tr>`,
			html.EscapeString(r.PolicyName), r.PassRatePct, r.QualityDeltaPP, r.TotalCostUSD, r.CostSavingsPct, r.P95LatencyMS)
	}
	b.WriteString(`</table></div></div></body></html>`)
	return b.String()
}

// FormatJSON marshals any struct to indented JSON.
func FormatJSON(v any) ([]byte, error) {
	return json.MarshalIndent(v, "", "  ")
}
