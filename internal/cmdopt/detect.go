package cmdopt

import (
	"path/filepath"
	"strings"
)

var interactivePrograms = map[string]bool{
	"vim": true, "nvim": true, "vi": true, "nano": true, "emacs": true,
	"less": true, "more": true, "man": true, "top": true, "htop": true,
	"btop": true, "watch": true, "tmux": true, "screen": true,
	"python": true, "python3": true, "node": true, "irb": true, "psql": true,
}

var shellWrappers = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "fish": true, "cmd": true, "powershell": true, "pwsh": true,
}

var machineReadableFlags = []string{
	"--json", "-ojson", "--output=json", "--format=json", "--format json",
	"--porcelain", "--machine", "--raw", "-z", "--null",
}

// ParseCommand parses structured executable + arguments without shell concatenation.
func ParseCommand(argv []string) CommandSpec {
	if len(argv) == 0 {
		return CommandSpec{}
	}
	exe := argv[0]
	base := strings.ToLower(filepath.Base(exe))
	base = strings.TrimSuffix(base, ".exe")
	args := make([]string, len(argv)-1)
	copy(args, argv[1:])

	sub := ""
	for _, a := range args {
		if a == "--" {
			break
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		sub = strings.ToLower(a)
		break
	}

	return CommandSpec{
		Executable: exe,
		BaseName:   base,
		Subcommand: sub,
		Args:       args,
		RawCommand: strings.Join(argv, " "),
	}
}

// ShouldBypass determines whether a command must bypass optimization to preserve
// interactive semantics, machine-readable output, or shell safety.
func ShouldBypass(spec CommandSpec) (bool, string) {
	if spec.Executable == "" {
		return true, "empty command"
	}
	if interactivePrograms[spec.BaseName] && len(spec.Args) == 0 {
		return true, "interactive REPL/editor"
	}
	if shellWrappers[spec.BaseName] {
		for _, a := range spec.Args {
			if a == "-c" || a == "-lc" || a == "/c" {
				return true, "shell wrapper expression bypassed for safety"
			}
		}
	}
	if spec.BaseName == "ssh" {
		return true, "interactive remote session"
	}

	joinedLower := strings.ToLower(spec.RawCommand)
	for _, mf := range machineReadableFlags {
		for _, a := range spec.Args {
			al := strings.ToLower(a)
			if al == mf || strings.HasPrefix(al, "--output=json") || strings.HasPrefix(al, "--format=json") {
				return true, "machine-readable output flag (" + a + ")"
			}
		}
		if mf == "--format json" && strings.Contains(joinedLower, "--format json") {
			return true, "machine-readable output flag (--format json)"
		}
	}

	for i, a := range spec.Args {
		al := strings.ToLower(a)
		if al == "-i" || al == "--interactive" || al == "-p" && spec.BaseName == "git" && spec.Subcommand == "add" {
			return true, "interactive flag (" + a + ")"
		}
		if (al == "-o" || al == "--output" || al == "--format") && i+1 < len(spec.Args) {
			next := strings.ToLower(spec.Args[i+1])
			if next == "json" || next == "yaml" || next == "wide" || next == "name" {
				return true, "structured output flag (" + a + " " + next + ")"
			}
		}
		if al == "--verbose" || al == "-vvv" {
			return true, "explicit verbose mode requested"
		}
	}

	if spec.BaseName == "git" && spec.Subcommand == "rebase" {
		for _, a := range spec.Args {
			if a == "-i" || a == "--interactive" {
				return true, "interactive git rebase"
			}
		}
	}
	if spec.BaseName == "docker" && (spec.Subcommand == "exec" || spec.Subcommand == "run") {
		for _, a := range spec.Args {
			if strings.Contains(a, "i") && strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") {
				return true, "interactive docker session"
			}
		}
	}
	return false, ""
}
