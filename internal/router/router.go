package router

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/cmdopt"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
)

// Request coordinates Repository Optimization (Engine 1) and Command Output Optimization (Engine 2).
type Request struct {
	TaskID         string
	SessionID      string
	RepoPath       string
	Query          string
	Command        []string
	RawLog         string
	Model          string
	Environment    string
	MaxFiles       int
	EnableRecovery bool
	ForceBypass    bool
	ForceFilter    string
	MaxOutputLines int
}

// Result combines Engine 1 and Engine 2 outputs without double compression or duplicate analytics.
type Result struct {
	RepoResult    *engine.OptimizeResult `json:"repo_result,omitempty"`
	CommandResult *cmdopt.ExecResult     `json:"command_result,omitempty"`
	CombinedText  string                 `json:"combined_text"`
	EnginesUsed   []string               `json:"engines_used"`
}

// Router dispatches repository, command, or combined optimization requests.
type Router struct {
	Engine   *engine.Engine
	Recovery *cmdopt.RecoveryStore
}

// New creates a Unified Optimization Router backed by eng and its local recovery store.
func New(eng *engine.Engine) *Router {
	var rec *cmdopt.RecoveryStore
	if eng != nil {
		rec = cmdopt.NewRecoveryStore(filepath.Join(eng.HomeDir, "recovery"))
	}
	return &Router{Engine: eng, Recovery: rec}
}

// Route executes Engine 1, Engine 2, or both in a single coordinated pass.
// It prevents double compression by keeping Engine 2 output out of Engine 1's log distiller
// when Engine 2 has already filtered the command output.
func (r *Router) Route(ctx context.Context, req Request) (*Result, error) {
	out := &Result{}
	var parts []string

	if len(req.Command) > 0 {
		workDir := req.RepoPath
		if workDir == "" {
			workDir = "."
		}
		cmdRes, err := cmdopt.Execute(ctx, req.Command, cmdopt.ExecOptions{
			WorkDir:        workDir,
			ForceBypass:    req.ForceBypass,
			ForceFilter:    req.ForceFilter,
			MaxOutputLines: req.MaxOutputLines,
			EnableRecovery: req.EnableRecovery,
		}, r.Recovery)
		if err != nil {
			return nil, err
		}
		out.CommandResult = cmdRes
		out.EnginesUsed = append(out.EnginesUsed, "command_engine")
		if cmdRes.Stdout != "" {
			parts = append(parts, fmt.Sprintf("=== COMMAND OUTPUT (%s, exit=%d) ===\n%s",
				cmdopt.ParseCommand(req.Command).BaseName, cmdRes.ExitCode, cmdRes.Stdout))
		}
		if cmdRes.Stderr != "" {
			parts = append(parts, "=== COMMAND STDERR ===\n"+cmdRes.Stderr)
		}
		if cmdRes.OutputID != "" {
			parts = append(parts, fmt.Sprintf("[OJAS recovery id: %s]", cmdRes.OutputID))
		}

		if r.Engine != nil && r.Engine.Analytics != nil {
			spec := cmdopt.ParseCommand(req.Command)
			_ = r.Engine.Analytics.Record(analytics.RequestRecord{
				RequestID:           fmt.Sprintf("cmd_%d", time.Now().UnixNano()),
				Project:             workDir,
				Environment:         req.Environment,
				Category:            "command",
				CommandName:         spec.BaseName,
				FilterUsed:          cmdRes.FilterUsed,
				RawBytes:            cmdRes.RawStdoutBytes + cmdRes.RawStderrBytes,
				OptimizedBytes:      cmdRes.OptStdoutBytes + cmdRes.OptStderrBytes,
				EstimatedBaselineIn: cmdRes.OriginalTokens,
				OptimizedIn:         cmdRes.OptimizedTokens,
				OptimizationMethods: []string{"command_" + cmdRes.FilterUsed},
				OptimizationMs:      cmdRes.LatencyMs,
				Bypassed:            cmdRes.Bypassed,
				FilterFailed:        cmdRes.FilterFailed,
				FallbackUsed:        cmdRes.FallbackUsed,
				TaskID:              req.TaskID,
				SessionID:           req.SessionID,
				ToolCalls:           1,
				FailedOps:           boolToInt(cmdRes.ExitCode != 0),
			})
		}
	}

	if req.RepoPath != "" && (req.Query != "" || req.RawLog != "") {
		// Prevent double compression: only pass RawLog when Engine 2 was not already run.
		rawLog := req.RawLog
		if out.CommandResult != nil {
			rawLog = ""
		}
		repoRes, err := r.Engine.Optimize(engine.OptimizeRequest{
			RepoPath:    req.RepoPath,
			Query:       req.Query,
			RawLog:      rawLog,
			Model:       req.Model,
			Environment: req.Environment,
			MaxFiles:    req.MaxFiles,
		})
		if err != nil {
			return nil, err
		}
		out.RepoResult = repoRes
		out.EnginesUsed = append(out.EnginesUsed, "repository_engine")
		if repoRes.OptimizedContext != "" {
			parts = append(parts, repoRes.OptimizedContext)
		}
	}

	out.CombinedText = strings.Join(parts, "\n\n")
	return out, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
