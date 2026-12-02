package axconfig

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/gookit/goutil/x/assert"
)

var updateSchema = flag.Bool("update-schema", false, "rewrite schema/config.schema.json from the registry (make schema)")

func schemaFilePath(t *testing.T) string {
	t.Helper()
	_, src, _, ok := runtime.Caller(0)
	assert.True(t, ok)
	return filepath.Join(filepath.Dir(src), "..", "..", "schema", "config.schema.json")
}

// TestConfigSchemaUpToDate compares the committed schema with the registry.
func TestConfigSchemaUpToDate(t *testing.T) {
	want, err := ConfigJSONSchema()
	assert.Require(t, assert.NoErr(t, err))
	path := schemaFilePath(t)
	if *updateSchema {
		assert.Require(t, assert.NoErr(t, os.MkdirAll(filepath.Dir(path), 0o755)))
		assert.Require(t, assert.NoErr(t, os.WriteFile(path, want, 0o644)))
		return
	}
	got, err := os.ReadFile(path)
	assert.Require(t, assert.NoErr(t, err))
	// A checkout with autocrlf turns LF into CRLF; the content is what counts.
	got = bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(got, want) {
		t.Fatalf("schema/config.schema.json is out of date with the config registry: run make schema")
	}
}

func TestConfigJSONSchema(t *testing.T) {
	data, err := ConfigJSONSchema()
	assert.Require(t, assert.NoErr(t, err))
	var doc map[string]any
	assert.Require(t, assert.NoErr(t, json.Unmarshal(data, &doc)))
	assert.Eq(t, "http://json-schema.org/draft-07/schema#", doc["$schema"])
	assert.True(t, bytes.HasSuffix(data, []byte("}\n")))

	// at walks properties (and additionalProperties for the <id> segments).
	at := func(path ...string) map[string]any {
		cur := doc
		for _, seg := range path {
			var next any
			if seg == "*" {
				next = cur["additionalProperties"]
			} else if props, ok := cur["properties"].(map[string]any); ok {
				next = props[seg]
			}
			m, ok := next.(map[string]any)
			assert.Require(t, assert.True(t, ok, "missing schema at %v (%s)", path, seg))
			cur = m
		}
		return cur
	}

	t.Run("types", func(t *testing.T) {
		assert.Eq(t, "number", at("context", "autocompact_ratio")["type"])
		assert.Eq(t, "integer", at("providers", "*", "models", "*", "context_window")["type"])
		assert.Eq(t, "boolean", at("tools", "allow_write")["type"])
		assert.Eq(t, "array", at("tools", "read_roots")["type"])
		assert.Eq(t, "object", at("providers", "*", "headers")["type"])
		assert.Eq(t, "number", at("providers", "*", "models", "*", "price", "input")["type"])
	})
	t.Run("enum", func(t *testing.T) {
		assert.Eq(t, []any{"ask", "auto"}, at("tools", "approval")["enum"])
	})
	t.Run("language uses examples not enum", func(t *testing.T) {
		lang := at("language")
		_, hasEnum := lang["enum"]
		assert.False(t, hasEnum)
		assert.Eq(t, []any{"auto", "zh", "en"}, lang["examples"])
	})
	t.Run("duration and switch accept both forms", func(t *testing.T) {
		assert.Eq(t, []any{"string", "number"}, at("retry", "base_delay")["type"])
		assert.Eq(t, []any{"boolean", "string"}, at("chat", "markdown")["type"])
	})
	t.Run("yaml leaf has no type", func(t *testing.T) {
		_, hasType := at("mcp", "servers")["type"]
		assert.False(t, hasType)
	})
	t.Run("ranges", func(t *testing.T) {
		assert.Eq(t, 1.0, at("context", "idle_min_ratio")["maximum"])
	})
}

// TestConfigKeyDescriptions makes a registry key without a description fail,
// so a new key cannot be added without hover text in the schema.
func TestConfigKeyDescriptions(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range allRegistryKeys() {
		seen[k.Pattern] = true
		assert.NotEmpty(t, configKeyDescriptions[k.Pattern], "no description for %s (settings_registry_desc.go)", k.Pattern)
	}
	for pattern := range configKeyDescriptions {
		assert.True(t, seen[pattern], "description for unknown key %s", pattern)
	}
}

// TestParseConfigValueSpillEnums: tools.spill.compression and on_quota are
// enum keys; before their values were listed every `config set` of them failed
// with "no enum values registered".
func TestParseConfigValueSpillEnums(t *testing.T) {
	t.Run("accepted", func(t *testing.T) {
		for key, raw := range map[string]string{"tools.spill.compression": "gzip", "tools.spill.on_quota": "refuse"} {
			got, err := ParseConfigValue(key, raw)
			assert.NoErr(t, err)
			assert.Eq(t, raw, got)
		}
	})
	t.Run("rejected", func(t *testing.T) {
		_, err := ParseConfigValue("tools.spill.compression", "zstd")
		assert.Err(t, err)
	})
}
