package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/gateway"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/mcp"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/server"
)

//go:embed web/*
var webFS embed.FS

const Version = "1.0.0"

func main() {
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

	eng, err := engine.New("")
	if err != nil {
		log.Fatalf("failed to initialize OJAS engine: %v", err)
	}

	switch cmd {

	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		addr := fs.String("addr", "127.0.0.1:4242", "HTTP listen address")
		_ = fs.Parse(os.Args[2:])
		gw := gateway.New(eng, gateway.Config{})
		srv := server.New(eng, gw, webFS)
		fmt.Printf("OJAS-Layer v%s listening on http://%s\n", Version, *addr)
		fmt.Printf("  Dashboard: http://%s/\n", *addr)
		fmt.Printf("  Gateway:   http://%s/v1/chat/completions\n", *addr)
		log.Fatal(http.ListenAndServe(*addr, srv.Handler()))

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
		model := fs.String("model", "gpt-4o", "Target model")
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
		sum, err := eng.Analytics.Summarize()
		if err != nil {
			log.Fatalf("analytics error: %v", err)
		}
		out, _ := json.MarshalIndent(sum, "", "  ")
		fmt.Println(string(out))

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
  ojas index <repo_path>               Index or incrementally update a repository
  ojas optimize --repo <p> --query <q> Optimize context for a task
  ojas distill <log_file>              Distill noisy terminal/test logs
  ojas analytics                       Show local token & cost savings summary
  ojas version                         Print version`)
}
