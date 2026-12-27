package onboard

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// cleanJSON masks JSONC comments and trailing commas without moving offsets.
// Existing client settings are edited in place through those offsets.
func maskComments(src []byte) []byte {
	out := bytes.Clone(src)
	inString := false
	for i := 0; i < len(src); i++ {
		switch {
		case inString && src[i] == '\\':
			i++
		case src[i] == '"':
			inString = !inString
		case !inString && i+1 < len(src) && src[i] == '/' && src[i+1] == '/':
			for ; i < len(src) && src[i] != '\n' && src[i] != '\r'; i++ {
				out[i] = ' '
			}
		case !inString && i+1 < len(src) && src[i] == '/' && src[i+1] == '*':
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return out // json.Valid will reject the unterminated comment.
			}
			end += i + 4
			for ; i < end; i++ {
				if src[i] != '\r' && src[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
		}
	}
	return out
}

func cleanJSON(src []byte) []byte {
	out := maskComments(src)
	inString := false
	for i := 0; i < len(out); i++ {
		switch {
		case inString && out[i] == '\\':
			i++
		case out[i] == '"':
			inString = !inString
		case !inString && out[i] == ',':
			j := i + 1
			for j < len(out) && bytes.ContainsRune([]byte(" \r\n\t"), rune(out[j])) {
				j++
			}
			if j < len(out) && (out[j] == '}' || out[j] == ']') {
				out[i] = ' '
			}
		}
	}
	return out
}

type field struct {
	key               string
	start, value, end int
}

func fields(data []byte, start int) ([]field, int, error) {
	if start >= len(data) || data[start] != '{' {
		return nil, 0, errors.New("expected a JSON object")
	}
	d := json.NewDecoder(bytes.NewReader(data[start:]))
	_, _ = d.Token()
	var result []field
	keys := map[string]bool{}
	for d.More() {
		offset := start + int(d.InputOffset())
		for data[offset] != '"' {
			offset++
		}
		t, err := d.Token()
		if err != nil {
			return nil, 0, err
		}
		key := t.(string)
		if keys[key] {
			return nil, 0, fmt.Errorf("duplicate configuration key %q", key)
		}
		keys[key] = true
		value := start + int(d.InputOffset())
		for bytes.ContainsRune([]byte(" \r\n\t:"), rune(data[value])) {
			value++
		}
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return nil, 0, err
		}
		result = append(result, field{key, offset, value, start + int(d.InputOffset())})
	}
	_, err := d.Token()
	return result, start + int(d.InputOffset()) - 1, err
}

type jsonConfig struct {
	raw, clean     []byte
	section, entry *field
	members        []field
	close          int
}

func readConfig(path, key string) (jsonConfig, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		raw = []byte("{}\n")
	} else if err != nil {
		return jsonConfig{}, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = []byte("{}\n")
	}
	return parseConfig(raw, key)
}

func parseConfig(raw []byte, key string) (jsonConfig, error) {
	c := jsonConfig{raw: raw, clean: cleanJSON(raw)}
	if !json.Valid(c.clean) {
		return c, errors.New("configuration is not valid JSON or JSONC")
	}
	start := bytes.IndexByte(c.clean, '{')
	if start < 0 || bytes.TrimSpace(c.clean)[0] != '{' {
		return c, errors.New("configuration must be a JSON object")
	}
	root, end, err := fields(c.clean, start)
	if err != nil {
		return c, err
	}
	c.members, c.close = root, end
	for _, f := range root {
		if f.key != key {
			continue
		}
		c.section = &f
		c.members, c.close, err = fields(c.clean, f.value)
		if err != nil {
			return c, err
		}
		for _, member := range c.members {
			if member.key == Name {
				c.entry = &member
			}
		}
		break
	}
	return c, nil
}

func (c jsonConfig) add(key string, value json.RawMessage) []byte {
	entry := append([]byte("\""+Name+"\": "), value...)
	if c.section == nil {
		entry = append([]byte("\""+key+"\": {"), entry...)
		entry = append(entry, '}')
	}
	if n := len(c.members); n > 0 && !bytes.Contains(maskComments(c.raw[c.members[n-1].end:c.close]), []byte(",")) {
		entry = append([]byte(","), entry...)
	}
	return append(append(bytes.Clone(c.raw[:c.close]), entry...), c.raw[c.close:]...)
}

func (c jsonConfig) remove() []byte {
	out := bytes.Clone(c.raw)
	for i, f := range c.members {
		if f.key != Name {
			continue
		}
		// Erase one separator and the entry while retaining comments outside it.
		if i+1 < len(c.members) {
			j := bytes.IndexByte(c.clean[f.end:c.members[i+1].start], ',')
			if j >= 0 {
				out[f.end+j] = ' '
			}
		} else if i > 0 {
			j := bytes.IndexByte(c.clean[c.members[i-1].end:f.start], ',')
			if j >= 0 {
				out[c.members[i-1].end+j] = ' '
			}
		} else {
			// The only entry can have a trailing JSONC comma.
			if comma := bytes.IndexByte(maskComments(c.raw[f.end:c.close]), ','); comma >= 0 {
				out[f.end+comma] = ' '
			}
		}
		return append(out[:f.start], out[f.end:]...)
	}
	return out
}

func atomicWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".ojas-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if old, err := os.Stat(path); err == nil {
		if err := f.Chmod(old.Mode().Perm()); err != nil {
			f.Close()
			return err
		}
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
