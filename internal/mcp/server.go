package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Raghava44u/OJAS-Token-Optimization/internal/cmdopt"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/distiller"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/engine"
	"github.com/Raghava44u/OJAS-Token-Optimization/internal/security"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Server implements Model Context Protocol (MCP) over stdio for Cursor, Antigravity, and Claude Code.
type Server struct {
	Engine *engine.Engine
}

// ServeStdio reads JSON-RPC 2.0 requests from in and writes responses to out.
func (s *Server) ServeStdio(in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	enc := json.NewEncoder(out)

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error"},
			})
			continue
		}
		if len(req.ID) == 0 || string(req.ID) == "null" {
			// Notification (e.g. notifications/initialized, notifications/cancelled) requires no response
			continue
		}
		resp := s.HandleRequest(req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

// HandleRequest processes a single MCP JSON-RPC request.
func (s *Server) HandleRequest(req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		protoVersion := "2024-11-05"
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &initParams) == nil {
			switch initParams.ProtocolVersion {
			case "2024-11-05", "2025-03-26", "2025-06-18":
				protoVersion = initParams.ProtocolVersion
			}
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": protoVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{
						"listChanged": false,
					},
				},
				"serverInfo": map[string]any{
					"name":    "ojas-layer",
					"version": "1.2.0",
				},
			},
		}
	case "ping":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}
	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": toolDefinitions(),
			},
		}
	case "tools/call":
		return s.handleToolCall(req.ID, req.Params)
	default:
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}
	}
}

func (s *Server) handleToolCall(id json.RawMessage, rawParams json.RawMessage) rpcResponse {
	var params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	}
	if err := json.Unmarshal(rawParams, &params); err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32602, Message: "invalid params"}}
	}

	var resultText string
	switch params.Name {
	case "ojas_index_repo":
		repoPath, _ := params.Arguments["repo_path"].(string)
		idx, stats, err := s.Engine.IndexRepository(repoPath)
		if err != nil {
			return toolErr(id, err)
		}
		b, _ := json.Marshal(map[string]any{"stats": stats, "languages": idx.Languages, "git_head": idx.GitHead})
		resultText = string(b)

	case "ojas_select_context":
		repoPath, _ := params.Arguments["repo_path"].(string)
		query, _ := params.Arguments["query"].(string)
		rawLog, _ := params.Arguments["raw_log"].(string)
		res, err := s.Engine.Optimize(engine.OptimizeRequest{
			RepoPath:    repoPath,
			Query:       query,
			RawLog:      rawLog,
			Environment: "mcp",
		})
		if err != nil {
			return toolErr(id, err)
		}
		if format, _ := params.Arguments["format"].(string); format == "text" {
			resultText = res.OptimizedContext
			break
		}
		// The optimized context already embeds the manifest, log and folded source.
		if details, _ := params.Arguments["include_details"].(bool); !details {
			res.Manifest = ""
			res.DistilledLog = ""
			for _, f := range res.FoldedFiles {
				f.Content = ""
			}
		}
		b, _ := json.Marshal(res)
		resultText = string(b)

	case "ojas_distill_log":
		rawLog, _ := params.Arguments["raw_log"].(string)
		dr := distiller.Distill(security.RedactSecrets(rawLog))
		b, _ := json.Marshal(dr)
		resultText = string(b)

	case "ojas_retrieve_symbol":
		repoPath, _ := params.Arguments["repo_path"].(string)
		file, _ := params.Arguments["file"].(string)
		symbol, _ := params.Arguments["symbol"].(string)
		src, err := s.Engine.RetrieveSymbol(repoPath, file, symbol)
		if err != nil {
			return toolErr(id, err)
		}
		resultText = src

	case "ojas_retrieve_log":
		logID, _ := params.Arguments["log_id"].(string)
		raw, err := s.Engine.RetrieveLog(logID)
		if err != nil {
			return toolErr(id, err)
		}
		resultText = raw

	case "ojas_get_analytics":
		scope, _ := params.Arguments["scope"].(string)
		var payload any
		var err error
		switch scope {
		case "commands":
			payload, err = s.Engine.Analytics.SummarizeCommands()
		case "tasks":
			payload, err = s.Engine.Analytics.SummarizeTasks()
		case "history":
			payload, err = s.Engine.Analytics.SummarizeHistory()
		default:
			payload, err = s.Engine.Analytics.Summarize()
		}
		if err != nil {
			return toolErr(id, err)
		}
		b, _ := json.Marshal(payload)
		resultText = string(b)

	case "ojas_optimize_command_output":
		command, _ := params.Arguments["command"].(string)
		rawOut, _ := params.Arguments["stdout"].(string)
		rawErr, _ := params.Arguments["stderr"].(string)
		exitCode := 0
		if ec, ok := params.Arguments["exit_code"].(float64); ok {
			exitCode = int(ec)
		}
		spec := cmdopt.ParseCommand(strings.Fields(command))
		res := cmdopt.OptimizeCaptured(spec, security.RedactSecrets(rawOut), security.RedactSecrets(rawErr), exitCode, cmdopt.ExecOptions{})
		b, _ := json.Marshal(res)
		resultText = string(b)

	case "ojas_list_filters":
		name, _ := params.Arguments["name"].(string)
		if name != "" {
			info, ok := cmdopt.InspectFilter(name)
			if !ok {
				return toolErr(id, fmt.Errorf("filter %q not found", name))
			}
			b, _ := json.Marshal(info)
			resultText = string(b)
		} else {
			b, _ := json.Marshal(cmdopt.BuiltInFilters())
			resultText = string(b)
		}

	case "ojas_recover_output":
		outputID, _ := params.Arguments["output_id"].(string)
		workDir, _ := params.Arguments["repo_path"].(string)
		errorsOnly, _ := params.Arguments["errors_only"].(bool)
		startLine, endLine := 0, 0
		if v, ok := params.Arguments["start_line"].(float64); ok {
			startLine = int(v)
		}
		if v, ok := params.Arguments["end_line"].(float64); ok {
			endLine = int(v)
		}
		store := cmdopt.NewRecoveryStore(filepath.Join(s.Engine.HomeDir, "recovery"))
		recovered, err := store.Recover(outputID, workDir, startLine, endLine, errorsOnly)
		if err != nil {
			return toolErr(id, err)
		}
		resultText = recovered

	default:
		return rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32601, Message: "unknown tool: " + params.Name}}
	}

	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": resultText},
			},
		},
	}
}

func toolErr(id json.RawMessage, err error) rpcResponse {
	return rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result: map[string]any{
			"isError": true,
			"content": []map[string]any{
				{"type": "text", "text": fmt.Sprintf("error: %v", err)},
			},
		},
	}
}

func toolDefinitions() []map[string]any {
	return []map[string]any{
		{
			"name":        "ojas_index_repo",
			"description": "Index or incrementally update a local repository AST and dependency graph.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo_path": map[string]any{"type": "string", "description": "Absolute path to the repository"},
				},
				"required": []string{"repo_path"},
			},
		},
		{
			"name":        "ojas_select_context",
			"description": "Select and fold relevant AST context, distill logs, and return Base+Delta manifest with local token estimates. Use before reading entire files. Retrieve omitted symbols on demand.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo_path":       map[string]any{"type": "string"},
					"query":           map[string]any{"type": "string"},
					"include_details": map[string]any{"type": "boolean", "description": "Repeat embedded source and manifest as separate fields for structured clients."},
					"format":          map[string]any{"type": "string", "enum": []string{"json", "text"}, "description": "Output format: json (compact default) or text (raw optimized_context with zero JSON overhead)."},
					"raw_log":         map[string]any{"type": "string"},
				},
				"required": []string{"repo_path", "query"},
			},
		},
		{
			"name":        "ojas_distill_log",
			"description": "Clean noisy terminal/test logs while preserving errors, warnings, and app file:line refs.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"raw_log": map[string]any{"type": "string"},
				},
				"required": []string{"raw_log"},
			},
		},
		{
			"name":        "ojas_retrieve_symbol",
			"description": "Retrieve the full original implementation of an omitted/stubbed symbol on demand.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"repo_path": map[string]any{"type": "string"},
					"file":      map[string]any{"type": "string"},
					"symbol":    map[string]any{"type": "string"},
				},
				"required": []string{"repo_path", "file", "symbol"},
			},
		},
		{
			"name":        "ojas_retrieve_log",
			"description": "Retrieve the original raw log artifact by pointer ID.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"log_id": map[string]any{"type": "string"},
				},
				"required": []string{"log_id"},
			},
		},
		{
			"name":        "ojas_get_analytics",
			"description": "Return token consumption, savings, and command/task analytics summary.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"scope": map[string]any{"type": "string", "description": "Optional scope: summary (default), commands, tasks, or history."},
				},
			},
		},
		{
			"name":        "ojas_optimize_command_output",
			"description": "Optimize already-captured command stdout/stderr using OJAS command-specific filters without executing any command.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command":   map[string]any{"type": "string"},
					"stdout":    map[string]any{"type": "string"},
					"stderr":    map[string]any{"type": "string"},
					"exit_code": map[string]any{"type": "integer"},
				},
				"required": []string{"command", "stdout"},
			},
		},
		{
			"name":        "ojas_list_filters",
			"description": "List available built-in command filters or inspect a specific filter.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"name": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name":        "ojas_recover_output",
			"description": "Recover stored raw command output by output_id within the authorized workspace.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"output_id":   map[string]any{"type": "string"},
					"repo_path":   map[string]any{"type": "string"},
					"start_line":  map[string]any{"type": "integer"},
					"end_line":    map[string]any{"type": "integer"},
					"errors_only": map[string]any{"type": "boolean"},
				},
				"required": []string{"output_id"},
			},
		},
	}
}

// RunStdio is a convenience entrypoint for the `ojas mcp` command.
func RunStdio(eng *engine.Engine) error {
	s := &Server{Engine: eng}
	return s.ServeStdio(os.Stdin, os.Stdout)
}
