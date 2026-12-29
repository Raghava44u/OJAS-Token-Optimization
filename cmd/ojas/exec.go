package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/cmdopt"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/onboard"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/router"
)

func runExecCLI(eng *engine.Engine, args []string, bypass bool) int {
	fs := flag.NewFlagSet("exec", flag.ContinueOnError)
	rawRecovery := fs.Bool("raw-recovery", false, "Persist bounded local raw output for later recovery")
	filterName := fs.String("filter", "", "Override built-in filter name")
	maxLines := fs.Int("max-lines", 0, "Optional maximum output lines")
	jsonOut := fs.Bool("json", false, "Emit structured JSON execution result")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cmdArgs := fs.Args()
	if len(cmdArgs) > 0 && cmdArgs[0] == "--" {
		cmdArgs = cmdArgs[1:]
	}
	if len(cmdArgs) == 0 {
		fmt.Fprintln(os.Stderr, "usage: ojas exec [--raw-recovery] [--filter <name>] -- <command> [args...]")
		return 2
	}

	cwd, _ := os.Getwd()
	r := router.New(eng)
	res, err := r.Route(context.Background(), router.Request{
		RepoPath:       cwd,
		Command:        cmdArgs,
		Environment:    "cli-exec",
		EnableRecovery: *rawRecovery,
		ForceBypass:    bypass,
		ForceFilter:    *filterName,
		MaxOutputLines: *maxLines,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ojas exec error: %v\n", err)
		return 1
	}
	cr := res.CommandResult

	if *jsonOut {
		b, _ := json.MarshalIndent(cr, "", "  ")
		fmt.Println(string(b))
		return cr.ExitCode
	}
	if cr.Stdout != "" {
		fmt.Print(cr.Stdout)
		if !strings.HasSuffix(cr.Stdout, "\n") {
			fmt.Println()
		}
	}
	if cr.Stderr != "" {
		fmt.Fprint(os.Stderr, cr.Stderr)
		if !strings.HasSuffix(cr.Stderr, "\n") {
			fmt.Fprintln(os.Stderr)
		}
	}
	if cr.OutputID != "" {
		fmt.Fprintf(os.Stderr, "[OJAS recovery id: %s]\n", cr.OutputID)
	}
	return cr.ExitCode
}

func runRecoverCLI(eng *engine.Engine, args []string) error {
	fs := flag.NewFlagSet("recover", flag.ExitOnError)
	start := fs.Int("start", 0, "Start line (1-based)")
	end := fs.Int("end", 0, "End line (1-based)")
	errorsOnly := fs.Bool("errors", false, "Return only error/warning lines")
	repo := fs.String("repo", ".", "Workspace path for isolation verification")
	_ = fs.Parse(args)
	if fs.NArg() < 1 {
		return fmt.Errorf("usage: ojas recover <output-id> [--start N] [--end M] [--errors]")
	}
	store := cmdopt.NewRecoveryStore(filepath.Join(eng.HomeDir, "recovery"))
	out, err := store.Recover(fs.Arg(0), *repo, *start, *end, *errorsOnly)
	if err != nil {
		return err
	}
	spec := cmdopt.ParseCommand([]string{"recover"})
	_ = eng.Analytics.Record(analytics.RequestRecord{
		RequestID:         fmt.Sprintf("rec_%d", time.Now().UnixNano()),
		Category:          "command",
		CommandName:       spec.BaseName,
		RecoveryRequested: true,
		RetrievalCount:    1,
	})
	fmt.Println(out)
	return nil
}

func runFiltersCLI(args []string) error {
	if len(args) == 0 || args[0] == "list" {
		b, _ := json.MarshalIndent(cmdopt.BuiltInFilters(), "", "  ")
		fmt.Println(string(b))
		return nil
	}
	switch args[0] {
	case "inspect":
		if len(args) < 2 {
			return fmt.Errorf("usage: ojas filters inspect <name>")
		}
		info, ok := cmdopt.InspectFilter(args[1])
		if !ok {
			return fmt.Errorf("filter %q not found", args[1])
		}
		b, _ := json.MarshalIndent(info, "", "  ")
		fmt.Println(string(b))
		return nil
	case "test":
		fs := flag.NewFlagSet("filters test", flag.ExitOnError)
		inputPath := fs.String("input", "", "Sample output file (defaults to stdin)")
		if len(args) < 2 {
			return fmt.Errorf("usage: ojas filters test <name> [--input <file>]")
		}
		name := args[1]
		_ = fs.Parse(args[2:])
		var raw []byte
		var err error
		if *inputPath != "" {
			raw, err = os.ReadFile(*inputPath)
		} else {
			raw, err = io.ReadAll(os.Stdin)
		}
		if err != nil {
			return err
		}
		res := cmdopt.TestFilter(name, string(raw))
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return nil
	default:
		return fmt.Errorf("unknown filters subcommand: %s", args[0])
	}
}

func runAnalyticsCLI(eng *engine.Engine, args []string) error {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	var payload any
	var err error
	switch sub {
	case "commands":
		payload, err = eng.Analytics.SummarizeCommands()
	case "task", "tasks":
		payload, err = eng.Analytics.SummarizeTasks()
	case "session", "history":
		payload, err = eng.Analytics.SummarizeHistory()
	case "", "savings":
		payload, err = eng.Analytics.Summarize()
	default:
		return fmt.Errorf("usage: ojas analytics [savings|commands|task|session]")
	}
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	fmt.Println(string(b))
	return nil
}

func runDoctorCLI(eng *engine.Engine) {
	clients := onboard.Discover()
	report := map[string]any{
		"status":          "ok",
		"version":         Version,
		"home_dir":        eng.HomeDir,
		"builtin_filters": len(cmdopt.BuiltInFilters()),
		"detected_hosts":  clients,
		"mode":            "read-only-diagnostic",
	}
	b, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(b))
}
