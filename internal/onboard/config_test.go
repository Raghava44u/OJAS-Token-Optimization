package onboard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigPreservesExistingJSONC(t *testing.T) {
	value := json.RawMessage("{\"type\":\"stdio\",\"command\":\"/opt/ojas\",\"args\":[\"mcp\"]}")
	fixtures := []string{
		"{}\n",
		"{\"setting\":true}\n",
		"{\n// preserve,\n\"servers\": {\"other\": {\"command\":\"existing\"}, // owner,\n},\n\"setting\":true,\n}\n",
		"{\"servers\": {\"other\": {\"command\":\"existing\"} /* owner, */}}\n",
	}
	for _, fixture := range fixtures {
		c, err := parseConfig([]byte(fixture), "servers")
		if err != nil {
			t.Fatal(err)
		}
		connected := c.add("servers", value)
		c, err = parseConfig(connected, "servers")
		if err != nil || c.entry == nil {
			t.Fatalf("connect produced invalid configuration %q: %v", connected, err)
		}
		if !bytes.Contains(connected, value) {
			t.Fatal("entry missing")
		}
		for _, text := range []string{"// preserve,", "// owner,", "/* owner, */", "\"other\": {\"command\":\"existing\"}", "\"setting\":true"} {
			if bytes.Contains([]byte(fixture), []byte(text)) && !bytes.Contains(connected, []byte(text)) {
				t.Fatalf("lost %q", text)
			}
		}
		removed := c.remove()
		c, err = parseConfig(removed, "servers")
		if err != nil || c.entry != nil {
			t.Fatalf("disconnect produced invalid configuration %q: %v", removed, err)
		}
	}
}
func TestPreservesDuplicateOrEditedEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mcp.json")
	content := []byte("{\"servers\":{\"custom\":{\"command\":\"/other/ojas\",\"args\":[\"mcp\"]}}}")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	c := Client{ID: "vscode", Key: "servers", Path: path}
	if err := register(t.Context(), c, "/opt/ojas", true, nil); err == nil {
		t.Fatal("duplicated existing alias")
	}
	if err := register(t.Context(), c, "/opt/ojas", false, json.RawMessage("{}")); err == nil {
		t.Fatal("removed existing alias")
	}
	actual, _ := os.ReadFile(path)
	if !bytes.Equal(content, actual) {
		t.Fatal("configuration changed")
	}
}
