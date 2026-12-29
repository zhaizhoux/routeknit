# routeknit

**Zero-dependency multi-model LLM routing policy simulator, regression tracker, and CI cost/quality gate.**

Single Go binary. Replay historical multi-model eval or shadow logs against declarative JSON routing rules to prove exact cost savings, p95 latency, quality retention, and per-request regressions *before* deploying a router change to production.

## Why routeknit?

Routing prompts between fast/cheap models (`gemini-2.5-flash`, `gpt-4o-mini`) and frontier reasoning models (`claude-3-7-sonnet`, `gpt-4o`) can cut LLM spend by 40%–70%—or silently crater quality by 30pp if thresholds are wrong.

| Policy (20 Shadow Requests) | Pass Rate | Quality Delta | Total Spend | Cost Savings | p95 Latency |
|---|---|---|---|---|---|
| `always-frontier` | 100.0% | +0.0pp | \$0.8650 | 0.0% | 3,800ms |
| `naive-all-flash` | 70.0% | -30.0pp | \$0.0765 | 91.2% | 1,050ms |
| **`smart-tiered-v1`** | **95.0%** | **-5.0pp** | **\$0.5070** | **41.4%** | **3,800ms** |

## Features

- **Declarative Routing Rules**: Match on `complexity`, `min/max_input_tokens`, `require_tools`, `require_json`, and `prompt_regex` with ordered first-match semantics and automatic fallback.
- **Per-Request Regression Pinpointing**: Lists exact request IDs and rules where the frontier baseline passed (`PASS`) but the cheaper routed model failed (`FAIL`).
- **CI Quality & Budget Gate**: Enforce `--min-pass-rate`, `--max-quality-drop`, and `--max-cost` in pull requests with Table, JSON, PR Markdown, and zero-CDN SVG HTML dashboards.
- **Zero External Dependencies**: Pure Go 1.22+ standard library.

## Quick Start

```bash
go install github.com/zhaizhoux/routeknit/cmd/routeknit@latest

# 1) Try the 100% offline 3-policy comparison demo + SVG dashboard
routeknit demo --html routing-sim.html

# 2) Simulate a routing policy against your shadow/eval JSONL in CI
routeknit sim \
  --policy policy.json \
  --log shadow_evals.jsonl \
  --baseline claude-3-7-sonnet \
  --min-pass-rate 92 \
  --max-quality-drop 5 \
  --format markdown
```

## Real Demo Output (`routeknit demo`)

```text
Policy Comparison Matrix
========================================================================
  Policy             Pass Rate  Delta      Cost USD   Savings   p95 ms
  ----------------------------------------------------------------------
  always-frontier     100.0%      +0.0pp   $0.8650       0.0%     3800
  naive-all-flash      70.0%     -30.0pp   $0.0765      91.2%     1050
  smart-tiered-v1      95.0%      -5.0pp   $0.5070      41.4%     3800


routeknit — Multi-Model LLM Routing Policy Simulator
============================================================
Policy       : smart-tiered-v1 (baseline: claude-3-7-sonnet | n=20 requests)
Quality      : 95.0% pass (19/20) | delta vs baseline: -5.0pp
Cost         : $0.5070 (baseline $0.8650 | saved $0.3580 / 41.4%)
Latency      : avg=1278ms | p95=3800ms | $/passed=$0.0267

Model Mix
------------------------------------------------------------
  claude-3-7-sonnet    reqs=5   ( 25.0%)  pass=100.0%  cost=$0.4750   avg=3800ms
  gemini-2.5-flash     reqs=10  ( 50.0%)  pass=100.0%  cost=$0.0110   avg=310ms
  gpt-4o-mini          reqs=5   ( 25.0%)  pass= 80.0%  cost=$0.0210   avg=690ms

Quality Regressions (Baseline PASS -> Routed FAIL)
------------------------------------------------------------
  - req-med-05   rule=medium-tool-mini-tier    claude-3-7-sonnet -> gpt-4o-mini (saved $0.0378)
```

## Architecture

- `internal/route/route.go`: Policy/JSONL loader, ordered rule matcher, replay simulator, regression tracker, and CI gate evaluator.
- `internal/route/render.go`: Table, Comparison Matrix, PR Markdown, JSON, and zero-CDN SVG HTML renderers.
- `cmd/routeknit/main.go`: CLI entry point (`sim`, `demo`, `version`).

## Development

```bash
go test -count=1 -race -cover ./...
./scripts/smoke.sh
```

## License

MIT — see [LICENSE](LICENSE).
