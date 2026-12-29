# routeknit

**纯 Go 零依赖多模型 LLM 路由策略仿真器、质量回归定位与成本/质量 CI 门禁 CLI。**

上线多模型路由策略前，基于历史评测/影子流量 JSONL 一键仿真不同路由规则的真实花费、节省比例、p95 延迟、通过率变化及逐条 `Baseline PASS -> Routed FAIL` 回归样本，防止降本误伤线上质量。

## 核心特性

- **声明式路由规则引擎**：按复杂度、Token 区间、`require_tools`、`require_json` 与 `prompt_regex` 顺序匹配并支持自动回退模型。
- **逐条回归精准定位**：精确列出被便宜模型误伤的请求 ID、命中规则与单条省钱额。
- **CI 质量与预算门禁**：支持 `--min-pass-rate`、`--max-quality-drop`、`--max-cost`，输出 Table / JSON / PR Markdown / 零 CDN SVG 成本-质量对比 HTML。

## 快速开始

```bash
go install github.com/zhaizhoux/routeknit/cmd/routeknit@latest

# 1) 100% 离线体验三策略对比演示与 SVG 仪表盘
routeknit demo --html routing-sim.html

# 2) 在 CI 中校验路由策略变更
routeknit sim --policy policy.json --log shadow_evals.jsonl --baseline claude-3-7-sonnet --min-pass-rate 92 --max-quality-drop 5
```

## 开源协议

MIT License — 详见 [LICENSE](LICENSE)。
