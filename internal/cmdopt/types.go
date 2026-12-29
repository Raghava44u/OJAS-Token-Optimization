package cmdopt

import "time"

// OutputKind classifies command output structure for safe parsing.
type OutputKind string

const (
	OutputPlainText     OutputKind = "plain_text"
	OutputJSON          OutputKind = "json"
	OutputJSONLines     OutputKind = "json_lines"
	OutputTabular       OutputKind = "tabular"
	OutputCompilerDiag  OutputKind = "compiler_diag"
	OutputTestReport    OutputKind = "test_report"
	OutputGit           OutputKind = "git"
	OutputStructuredLog OutputKind = "structured_log"
)

// CommandSpec represents a parsed command invocation without shell interpolation.
type CommandSpec struct {
	Executable string   `json:"executable"`
	BaseName   string   `json:"base_name"`
	Subcommand string   `json:"subcommand,omitempty"`
	Args       []string `json:"args"`
	RawCommand string   `json:"raw_command"`
}

// ExecOptions configures command execution and optimization behavior.
type ExecOptions struct {
	WorkDir          string
	Env              []string
	ForceBypass      bool
	ForceFilter      string
	EnableRecovery   bool
	ProjectApproved  bool
	MaxOutputLines   int
	FilterConfigPath string
	Timeout          time.Duration
}

// ExecResult holds the exact execution outcome and optimization metadata.
type ExecResult struct {
	ExitCode         int        `json:"exit_code"`
	Stdout           string     `json:"stdout"`
	Stderr           string     `json:"stderr"`
	RawStdoutBytes   int        `json:"raw_stdout_bytes"`
	OptStdoutBytes   int        `json:"opt_stdout_bytes"`
	RawStderrBytes   int        `json:"raw_stderr_bytes"`
	OptStderrBytes   int        `json:"opt_stderr_bytes"`
	OriginalTokens   int        `json:"original_tokens"`
	OptimizedTokens  int        `json:"optimized_tokens"`
	TokensSaved      int        `json:"tokens_saved"`
	ReductionPercent float64    `json:"reduction_percent"`
	FilterUsed       string     `json:"filter_used"`
	OutputKind       OutputKind `json:"output_kind"`
	Bypassed         bool       `json:"bypassed"`
	BypassReason     string     `json:"bypass_reason,omitempty"`
	FallbackUsed     bool       `json:"fallback_used"`
	FilterFailed     bool       `json:"filter_failed"`
	OutputID         string     `json:"output_id,omitempty"`
	LatencyMs        float64    `json:"latency_ms"`
}

// FilterResult is returned by an individual command or declarative filter.
type FilterResult struct {
	Output     string
	FilterName string
	OutputKind OutputKind
	Applied    bool
	Err        error
}

// MatchOutputRule short-circuits output when Pattern matches and Unless does not.
type MatchOutputRule struct {
	Pattern string `json:"pattern"`
	Message string `json:"message"`
	Unless  string `json:"unless,omitempty"`
}

// ReplaceRule applies a regex substitution line-by-line.
type ReplaceRule struct {
	Pattern     string `json:"pattern"`
	Replacement string `json:"replacement"`
}

// FilterRule defines a declarative command filter compatible with TOML configs.
type FilterRule struct {
	Name              string            `json:"name"`
	Description       string            `json:"description,omitempty"`
	Category          string            `json:"category,omitempty"`
	MatchCommand      string            `json:"match_command"`
	ExcludeCommand    string            `json:"exclude_command,omitempty"`
	StripANSI         bool              `json:"strip_ansi"`
	RemoveProgress    bool              `json:"remove_progress"`
	GroupRepeated     bool              `json:"group_repeated_lines"`
	PreserveErrors    bool              `json:"preserve_errors"`
	PreserveWarnings  bool              `json:"preserve_warnings"`
	PreserveFileLines bool              `json:"preserve_line_numbers"`
	Replace           []ReplaceRule     `json:"replace,omitempty"`
	MatchOutput       []MatchOutputRule `json:"match_output,omitempty"`
	StripLines        []string          `json:"strip_lines_matching,omitempty"`
	KeepLines         []string          `json:"keep_lines_matching,omitempty"`
	TruncateLineAt    int               `json:"truncate_lines_at,omitempty"`
	HeadLines         int               `json:"head_lines,omitempty"`
	TailLines         int               `json:"tail_lines,omitempty"`
	MaxLines          int               `json:"max_lines,omitempty"`
	OnEmpty           string            `json:"on_empty,omitempty"`
	Source            string            `json:"source,omitempty"` // "builtin" or "project"
	Trusted           bool              `json:"trusted"`
}

// FilterInfo summarizes a filter for CLI/MCP/dashboard inspection.
type FilterInfo struct {
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Description    string   `json:"description"`
	SupportedArgs  []string `json:"supported_args,omitempty"`
	NeverRemoved   []string `json:"never_removed"`
	FallbackPolicy string   `json:"fallback_policy"`
	Source         string   `json:"source"`
	Trusted        bool     `json:"trusted"`
}
