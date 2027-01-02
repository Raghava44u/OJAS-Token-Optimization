package cmdopt

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/analytics"
)

const (
	defaultExecTimeout = 10 * time.Minute
	maxCaptureBytes    = 16 << 20 // 16 MiB per stream prevents runaway OOM
)

type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	rem := l.limit - l.buf.Len()
	if rem <= 0 {
		l.truncated = true
		return len(p), nil
	}
	if len(p) > rem {
		l.buf.Write(p[:rem])
		l.truncated = true
		return len(p), nil
	}
	return l.buf.Write(p)
}

func (l *limitedBuffer) String() string {
	s := l.buf.String()
	if l.truncated {
		s += "\n[OJAS: output capped at 16 MiB to protect memory]"
	}
	return s
}

// Execute runs the requested command exactly once, captures stdout/stderr/exit code,
// applies safe command-output optimization (or bypasses when unsafe/unsupported),
// optionally saves raw output for recovery, and returns the validated result.
func Execute(ctx context.Context, argv []string, opts ExecOptions, store *RecoveryStore) (*ExecResult, error) {
	spec := ParseCommand(argv)
	if spec.Executable == "" {
		return nil, errors.New("no command specified")
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultExecTimeout
	}
	var cancel context.CancelFunc
	ctx, cancel = context.WithTimeout(ctx, timeout)
	defer cancel()

	t0 := time.Now()
	cmd := exec.CommandContext(ctx, spec.Executable, spec.Args...)
	if opts.WorkDir != "" {
		cmd.Dir = opts.WorkDir
	}
	if len(opts.Env) > 0 {
		cmd.Env = opts.Env
	}

	stdoutBuf := &limitedBuffer{limit: maxCaptureBytes}
	stderrBuf := &limitedBuffer{limit: maxCaptureBytes}
	cmd.Stdout = stdoutBuf
	cmd.Stderr = stderrBuf

	runErr := cmd.Run()
	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			return nil, runErr
		}
	}

	rawOut := stdoutBuf.String()
	rawErr := stderrBuf.String()

	res := OptimizeCaptured(spec, rawOut, rawErr, exitCode, opts)
	res.LatencyMs = float64(time.Since(t0).Microseconds()) / 1000.0

	if opts.EnableRecovery && store != nil && (res.OptStdoutBytes < res.RawStdoutBytes || rawErr != "") {
		combined := rawOut
		if rawErr != "" {
			if combined != "" {
				combined += "\n--- STDERR ---\n"
			}
			combined += rawErr
		}
		if id, err := store.Save(opts.WorkDir, spec.RawCommand, exitCode, combined); err == nil {
			res.OutputID = id
		}
	}
	return res, nil
}

// OptimizeCaptured applies command-specific or declarative filtering to already-captured
// stdout/stderr without executing any command.
func OptimizeCaptured(spec CommandSpec, rawOut, rawErr string, exitCode int, opts ExecOptions) *ExecResult {
	res := &ExecResult{
		ExitCode:       exitCode,
		Stdout:         rawOut,
		Stderr:         rawErr,
		RawStdoutBytes: len(rawOut),
		OptStdoutBytes: len(rawOut),
		RawStderrBytes: len(rawErr),
		OptStderrBytes: len(rawErr),
		FilterUsed:     "none",
		OutputKind:     DetectOutputKind(spec, rawOut),
	}

	if opts.ForceBypass {
		res.Bypassed = true
		res.BypassReason = "explicit bypass"
		res.OriginalTokens = analytics.EstimateTokens("", rawOut)
		res.OptimizedTokens = res.OriginalTokens
		return res
	}
	if bypass, reason := ShouldBypass(spec); bypass {
		res.Bypassed = true
		res.BypassReason = reason
		res.OriginalTokens = analytics.EstimateTokens("", rawOut)
		res.OptimizedTokens = res.OriginalTokens
		return res
	}

	var fr FilterResult
	if opts.FilterConfigPath != "" && opts.ForceFilter != "" {
		rules, err := LoadProjectFilters(opts.FilterConfigPath, opts.ProjectApproved)
		if err == nil {
			for _, r := range rules {
				if r.Name == opts.ForceFilter {
					out, applyErr := ApplyRule(r, rawOut)
					if applyErr != nil {
						res.FilterFailed = true
						res.FallbackUsed = true
					} else {
						fr = FilterResult{Output: out, FilterName: r.Name, OutputKind: OutputPlainText, Applied: true}
					}
					break
				}
			}
		}
	}

	if !fr.Applied && !res.FilterFailed {
		fr = ApplyBuiltInFilter(spec, rawOut, exitCode, opts.ForceFilter)
	}

	if fr.Err != nil {
		res.FilterFailed = true
		res.FallbackUsed = true
		res.OriginalTokens = analytics.EstimateTokens("", rawOut)
		res.OptimizedTokens = res.OriginalTokens
		return res
	}

	optOut := fr.Output
	if opts.MaxOutputLines > 0 {
		optOut = SmartTruncate(optOut, opts.MaxOutputLines)
	}

	// Fail-open guard: never return compressed output larger than raw output.
	if len(optOut) >= len(rawOut) && rawOut != "" {
		optOut = rawOut
		res.FallbackUsed = true
		res.FilterUsed = fr.FilterName + " (fallback_raw)"
	} else {
		res.FilterUsed = fr.FilterName
	}

	// Also safely compress noisy stderr (e.g., repeated download/debug lines) while keeping errors.
	optErr := rawErr
	if rawErr != "" && len(rawErr) > 512 {
		compErr := CompressLogOutput(rawErr, 80)
		if len(compErr) < len(rawErr) {
			optErr = compErr
		}
	}

	before, after, _ := analytics.EstimatePair("", rawOut+rawErr, optOut+optErr)
	res.Stdout = optOut
	res.Stderr = optErr
	res.OptStdoutBytes = len(optOut)
	res.OptStderrBytes = len(optErr)
	res.OriginalTokens = before
	res.OptimizedTokens = after
	res.TokensSaved = max(0, before-after)
	if before > 0 {
		res.ReductionPercent = float64(res.TokensSaved) * 100.0 / float64(before)
	}
	res.OutputKind = fr.OutputKind
	return res
}
