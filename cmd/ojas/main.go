package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/gateway"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/mcp"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/onboard"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/server"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/service"
)

//go:embed web/*
var webFS embed.FS

const Version = "1.2.0"

func main() {
	log.SetOutput(os.Stderr)
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	if cmd == "version" || cmd == "-v" || cmd == "--version" {
		fmt.Printf("OJAS-Layer v%s — Make Every Token Count.\n", Version)
		return
	}
	if cmd == "-h" || cmd == "--help" || cmd == "help" {
		printUsage()
		return
	}

	eng, err := engine.New(os.Getenv("OJAS_DATA_DIR"))
	if cmd == "hook" {
		var output any
		if err == nil && len(os.Args) == 3 {
			output = runHook(eng, os.Args[2], os.Stdin)
		}
		if output == nil {
			output = struct{}{}
		}
		_ = json.NewEncoder(os.Stdout).Encode(output)
		return
	}
	if err != nil {
		log.Fatalf("failed to initialize OJAS engine: %v", err)
	}

	bin, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	if cmd != "mcp" {
		manager, err := onboard.New(eng.HomeDir)
		if err != nil {
			log.Fatal(err)
		}
		if handled, err := onboarding(cmd, os.Args[2:], manager); handled {
			if err != nil {
				log.Fatal(err)
			}
			return
		}
	}

	switch cmd {

	case "exec":
		os.Exit(runExecCLI(eng, os.Args[2:], false))

	case "bypass":
		os.Exit(runExecCLI(eng, os.Args[2:], true))

	case "recover":
		if err := runRecoverCLI(eng, os.Args[2:]); err != nil {
			log.Fatalf("recover error: %v", err)
		}

	case "filters":
		if err := runFiltersCLI(os.Args[2:]); err != nil {
			log.Fatalf("filters error: %v", err)
		}

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("addr", "127.0.0.1:4242", "HTTP listen address")
		managed := fs.Bool("managed", false, "run under the local service manager")
		_ = fs.Parse(os.Args[2:])
		gw := gateway.New(eng, gateway.Config{CompatibleBaseURL: os.Getenv("OJAS_COMPATIBLE_BASE_URL")})
		srv := server.New(eng, gw, webFS)
		fmt.Printf("OJAS-Layer v%s listening on http://%s\n", Version, *addr)
		fmt.Printf("  Dashboard: http://%s/\n", *addr)
		fmt.Printf("  Gateway:   http://%s/v1/chat/completions\n", *addr)
		if err := (service.Manager{Dir: eng.HomeDir, Executable: bin}).Serve(*addr, srv.Handler(), *managed); err != nil {
			log.Fatal(err)
		}

	case "mcp":
		if err := mcp.RunStdio(eng); err != nil {
			log.Fatalf("MCP server error: %v", err)
		}

	case "index":
		if len(os.Args) < 3 {
			log.Fatal("usage: ojas index <repo_path>")
		}
		idx, stats, err := eng.IndexRepository(os.Args[2])
		if err != nil {
			log.Fatalf("index error: %v", err)
		}
		out, _ := json.MarshalIndent(map[string]any{"repo": idx.RepoPath, "stats": stats, "languages": idx.Languages}, "", "  ")
		fmt.Println(string(out))

	case "optimize":
		fs := flag.NewFlagSet("optimize", flag.ExitOnError)
		repo := fs.String("repo", ".", "Repository path")
		query := fs.String("query", "", "Task query")
		logFile := fs.String("log", "", "Optional raw log file path")
		model := fs.String("model", "", "Optional local token estimation hint")
		includeDetails := fs.Bool("include-details", false, "Repeat embedded manifest, log, and folded file content as separate JSON fields")
		format := fs.String("format", "json", "Output format: json (compact by default) or text (raw optimized context only)")
		_ = fs.Parse(os.Args[2:])
		var rawLog string
		if *logFile != "" {
			b, err := os.ReadFile(*logFile)
			if err != nil {
				log.Fatalf("failed to read log file: %v", err)
			}
			rawLog = string(b)
		}
		res, err := eng.Optimize(engine.OptimizeRequest{
			RepoPath:    *repo,
			Query:       *query,
			RawLog:      rawLog,
			Model:       *model,
			Environment: "cli",
		})
		if err != nil {
			log.Fatalf("optimize error: %v", err)
		}
		if *format == "text" {
			fmt.Print(res.OptimizedContext)
			return
		}
		if !*includeDetails {
			res.Manifest = ""
			res.DistilledLog = ""
			for _, f := range res.FoldedFiles {
				f.Content = ""
			}
		}
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))

	case "distill":
		if len(os.Args) < 3 {
			log.Fatal("usage: ojas distill <log_file>")
		}
		b, err := os.ReadFile(os.Args[2])
		if err != nil {
			log.Fatalf("read error: %v", err)
		}
		res := distiller.Distill(string(b))
		out, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(out))

	case "analytics":
		if err := runAnalyticsCLI(eng, os.Args[2:]); err != nil {
			log.Fatalf("analytics error: %v", err)
		}

	default:
		if strings.HasPrefix(cmd, "-") {
			printUsage()
			os.Exit(0)
		}
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`OJAS-Layer — Make Every Token Count.

Usage:
  ojas serve [--addr 127.0.0.1:4242]   Start local dashboard & AI gateway
  ojas mcp                             Start MCP server over stdio
  ojas hook <client>                   Process one supported host hook via stdio
  ojas exec [--raw-recovery] -- <cmd>  Execute command once and optimize output
  ojas bypass -- <cmd>                 Execute command once without output filtering
  ojas recover <output-id>             Recover stored raw command output locally
  ojas filters list|inspect|test       Inspect and test command-output filters
  ojas index <repo_path>               Index or incrementally update a repository
  ojas optimize --repo <p> --query <q> Optimize context for a task [--format json|text] [--include-details] [--log <f>] [--model <m>]
  ojas distill <log_file>              Distill noisy terminal/test logs
  ojas install [clients...]            Install the CLI for the current user and run setup
  ojas setup [clients...]              Detect and connect local coding environments
  ojas connect <clients...>            Configure selected MCP clients
  ojas disconnect <clients...>         Remove only OJAS-managed registrations
  ojas status                          Show client setup and gateway status
  ojas doctor                          Test the MCP handshake and show diagnostics
  ojas start | stop | restart           Manage the local gateway
  ojas desktop                         Open Integrations and start the gateway
  ojas uninstall                       Stop the gateway and disconnect managed clients
  ojas analytics [savings|commands|task|session] Show local context estimates and reported usage
  ojas version                         Print version`)
}
