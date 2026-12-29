package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/zhaizhoux/routeknit/internal/route"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	switch args[0] {
	case "sim":
		return runSim(args[1:], stdout, stderr)
	case "demo":
		return runDemo(args[1:], stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "routeknit v%s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "routeknit: unknown subcommand %q\n\n", args[0])
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `routeknit — Multi-model LLM routing policy simulator & cost/quality CI gate

Usage:
  routeknit sim  --policy policy.json --log requests.jsonl [--baseline model] [--min-pass-rate 90] [--max-quality-drop 5] [--max-cost 0] [--format table|json|markdown|html] [--out file]
  routeknit demo [--html report.html]
  routeknit version
`)
}

func runSim(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sim", flag.ContinueOnError)
	fs.SetOutput(stderr)
	policyPath := fs.String("policy", "", "path to routing policy JSON")
	logPath := fs.String("log", "", "path to multi-model shadow/eval JSONL log")
	baseline := fs.String("baseline", "", "baseline frontier model name for cost/quality delta")
	minPass := fs.Float64("min-pass-rate", 0, "fail CI if pass rate (%) falls below threshold")
	maxDrop := fs.Float64("max-quality-drop", -1, "fail CI if quality drop vs baseline (pp) exceeds threshold")
	maxCost := fs.Float64("max-cost", 0, "fail CI if simulated spend (USD) exceeds threshold")
	format := fs.String("format", "table", "output format: table, json, markdown, or html")
	outPath := fs.String("out", "", "optional file path to write rendered output")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *policyPath == "" || *logPath == "" {
		fmt.Fprintln(stderr, "routeknit sim: --policy and --log are required")
		return 2
	}

	pol, err := route.LoadPolicy(*policyPath)
	if err != nil {
		fmt.Fprintf(stderr, "routeknit sim: %v\n", err)
		return 2
	}
	reqs, err := route.LoadRequests(*logPath)
	if err != nil {
		fmt.Fprintf(stderr, "routeknit sim: %v\n", err)
		return 2
	}
	rep, err := route.Simulate(*pol, reqs, *baseline)
	if err != nil {
		fmt.Fprintf(stderr, "routeknit sim: %v\n", err)
		return 2
	}

	var rendered string
	switch strings.ToLower(*format) {
	case "table":
		rendered = route.FormatTable(rep)
	case "markdown", "md":
		rendered = route.FormatMarkdown([]*route.SimReport{rep})
	case "html":
		rendered = route.FormatHTML([]*route.SimReport{rep})
	case "json":
		b, err := route.FormatJSON(rep)
		if err != nil {
			fmt.Fprintf(stderr, "routeknit sim: marshal json: %v\n", err)
			return 2
		}
		rendered = string(b) + "\n"
	default:
		fmt.Fprintf(stderr, "routeknit sim: unsupported format %q\n", *format)
		return 2
	}

	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(rendered), 0o644); err != nil {
			fmt.Fprintf(stderr, "routeknit sim: write %s: %v\n", *outPath, err)
			return 2
		}
		fmt.Fprintf(stdout, "Wrote %s simulation report -> %s\n", *format, *outPath)
	} else {
		fmt.Fprint(stdout, rendered)
	}

	gateErrs := route.CheckGate(rep, *minPass, *maxDrop, *maxCost)
	if len(gateErrs) > 0 {
		for _, e := range gateErrs {
			fmt.Fprintf(stderr, "GATE FAIL: %s\n", e)
		}
		return 1
	}
	return 0
}

func runDemo(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(stderr)
	htmlPath := fs.String("html", "", "optional path to save zero-CDN SVG comparison dashboard")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	reqs := route.DemoDataset()
	pFront, pCheap, pSmart := route.DemoPolicies()
	rFront, _ := route.Simulate(pFront, reqs, "claude-3-7-sonnet")
	rCheap, _ := route.Simulate(pCheap, reqs, "claude-3-7-sonnet")
	rSmart, _ := route.Simulate(pSmart, reqs, "claude-3-7-sonnet")

	all := []*route.SimReport{rFront, rCheap, rSmart}
	fmt.Fprintln(stdout, route.FormatCompareTable(all))
	fmt.Fprintln(stdout)
	fmt.Fprint(stdout, route.FormatTable(rSmart))

	if *htmlPath != "" {
		if err := os.WriteFile(*htmlPath, []byte(route.FormatHTML(all)), 0o644); err != nil {
			fmt.Fprintf(stderr, "routeknit demo: write html: %v\n", err)
			return 2
		}
		fmt.Fprintf(stdout, "\nSaved zero-CDN SVG dashboard -> %s\n", *htmlPath)
	}
	return 0
}
