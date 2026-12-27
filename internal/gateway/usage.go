package gateway

import (
	"bytes"
	"encoding/json"
)

// Missing usage and an explicit zero must remain distinguishable.
type usageReport struct {
	Input   *int `json:"prompt_tokens"`
	Output  *int `json:"completion_tokens"`
	Details struct {
		Cached int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func value(n *int) int {
	if n == nil {
		return 0
	}
	return *n
}

func (u *usageReport) read(data []byte) {
	var envelope struct {
		Usage *usageReport `json:"usage"`
	}
	if json.Unmarshal(data, &envelope) == nil && envelope.Usage != nil {
		if envelope.Usage.Input != nil {
			u.Input = envelope.Usage.Input
			u.Details = envelope.Usage.Details
		}
		if envelope.Usage.Output != nil {
			u.Output = envelope.Usage.Output
		}
	}
}

// Observe complete SSE lines without buffering or altering the forwarded stream.
// Skip oversized lines and use the last cumulative counts, never sum chunks.
type streamUsage struct {
	line  []byte
	skip  bool
	usage usageReport
}

func (s *streamUsage) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		part, rest, end := bytes.Cut(p, []byte("\n"))
		if len(s.line)+len(part) > 64<<10 {
			s.skip = true
		}
		if !s.skip {
			s.line = append(s.line, part...)
		}
		if end {
			if !s.skip && bytes.HasPrefix(s.line, []byte("data:")) && bytes.Contains(s.line, []byte(`"usage"`)) {
				s.usage.read(s.line[5:])
			}
			s.line = s.line[:0]
			s.skip = false
		}
		p = rest
	}
	return n, nil
}
