package axconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ConfigSchemaURL is where the committed schema/config.schema.json is served
// from; config.yaml points at it with a yaml-language-server modeline.
const ConfigSchemaURL = "https://raw.githubusercontent.com/inhere/suga/main/schema/config.schema.json"

// schemaNode is one level of the key tree built from the registry patterns.
// A path segment written <id> / <name> is a free-form map key: it becomes the
// node's wild child (JSON Schema additionalProperties).
type schemaNode struct {
	props map[string]*schemaNode
	wild  *schemaNode
	leaf  *ConfigKey // set when a registry key ends at this node
}

func (n *schemaNode) child(seg string) *schemaNode {
	if strings.HasPrefix(seg, "<") && strings.HasSuffix(seg, ">") {
		if n.wild == nil {
			n.wild = &schemaNode{}
		}
		return n.wild
	}
	if n.props == nil {
		n.props = map[string]*schemaNode{}
	}
	c := n.props[seg]
	if c == nil {
		c = &schemaNode{}
		n.props[seg] = c
	}
	return c
}

// allRegistryKeys lists every descriptor the registry knows: the fixed keys and
// the provider / model tables (whose patterns carry <id> / <name>).
func allRegistryKeys() []ConfigKey {
	out := append([]ConfigKey(nil), configKeyDescriptors...)
	for _, table := range []map[string]ConfigKey{
		providerKeyDescriptors, providerModelKeyDescriptors,
		providerModelNestedDescriptors, providerNestedDescriptors,
	} {
		for _, d := range table {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pattern < out[j].Pattern })
	return out
}

// ConfigJSONSchema renders the JSON Schema (draft-07) of config.yaml from the
// key registry. The output is stable (map keys sorted, 2-space indent, trailing
// newline) so the committed copy can be compared byte for byte.
//
// Objects are deliberately left open (no additionalProperties: false): suga does
// not reject unknown keys in general (only a few sections such as gc.retention,
// tools.spill and timeouts check their own fields), and a schema must never
// flag a key suga accepts.
func ConfigJSONSchema() ([]byte, error) {
	root := &schemaNode{}
	for _, key := range allRegistryKeys() {
		node := root
		for _, seg := range strings.Split(key.Pattern, ".") {
			node = node.child(seg)
		}
		if node.leaf != nil {
			return nil, fmt.Errorf("schema: duplicate pattern %q", key.Pattern)
		}
		k := key
		node.leaf = &k
	}
	if err := checkLeafParents(root, ""); err != nil {
		return nil, err
	}
	doc := root.schema("")
	doc["$schema"] = "http://json-schema.org/draft-07/schema#"
	doc["title"] = "suga config.yaml"
	doc["description"] = "suga 用户配置 $SUGA_HOME/config.yaml；由 internal/config 的键注册表生成（make schema），对象保持开放，未登记的键不报错"
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// checkLeafParents rejects a leaf that also has children unless it is a
// string_map (providers.<id>.models.<name>.price is registered both as a map
// and with its four fields; the fields win in the schema).
func checkLeafParents(n *schemaNode, path string) error {
	if n.leaf != nil && (len(n.props) > 0 || n.wild != nil) && n.leaf.Type != ConfigTypeStringMap {
		return fmt.Errorf("schema: %q is both a %s value and a section", path, n.leaf.Type)
	}
	for name, c := range n.props {
		if err := checkLeafParents(c, path+"."+name); err != nil {
			return err
		}
	}
	if n.wild != nil {
		return checkLeafParents(n.wild, path+".*")
	}
	return nil
}

// schema renders the node: a section (object with properties) or a leaf.
func (n *schemaNode) schema(path string) map[string]any {
	if len(n.props) == 0 && n.wild == nil {
		return leafSchema(*n.leaf)
	}
	out := map[string]any{"type": "object"}
	if n.leaf != nil {
		if d := configKeyDescriptions[n.leaf.Pattern]; d != "" {
			out["description"] = d
		}
	}
	if len(n.props) > 0 {
		props := make(map[string]any, len(n.props))
		for name, c := range n.props {
			props[name] = c.schema(path + "." + name)
		}
		out["properties"] = props
	}
	if n.wild != nil {
		out["additionalProperties"] = n.wild.schema(path + ".*")
	}
	return out
}

// leafSchema maps a registry type to its JSON Schema, mirroring what the
// readers accept (see parseConfigValue / validateSimpleConfigValue).
func leafSchema(k ConfigKey) map[string]any {
	s := map[string]any{}
	switch k.Type {
	case ConfigTypeString:
		s["type"] = "string"
	case ConfigTypeBool:
		s["type"] = "boolean"
	case ConfigTypeSwitch:
		// A switch is a bool or a string ("off" / "false" turn it off, any other
		// string leaves it on), so both forms must stay valid.
		s["type"] = []string{"boolean", "string"}
	case ConfigTypeInt, ConfigTypeInt64:
		s["type"] = "integer"
	case ConfigTypeFloat:
		s["type"] = "number"
	case ConfigTypeDuration:
		// Go durations ("15m"), day counts ("30d") or bare seconds (90).
		s["type"] = []string{"string", "number"}
	case ConfigTypeStringList:
		s["type"] = "array"
		s["items"] = map[string]any{"type": "string"}
		if k.Pattern == "tools.interpreters" {
			// parseConfigValue / ParseInterpreterSetting also take false / off
			// and a single name here.
			delete(s, "type")
			delete(s, "items")
			s["anyOf"] = []any{
				map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
				map[string]any{"type": "boolean"},
				map[string]any{"type": "string"},
			}
		}
	case ConfigTypeStringMap:
		s["type"] = "object"
		s["additionalProperties"] = map[string]any{"type": "string"}
	case ConfigTypeYAML:
		// any YAML value: no type constraint.
	case ConfigTypeEnum:
		s["type"] = "string"
		if values := ConfigEnumValues(k.Pattern); values != nil {
			if k.Pattern == "language" {
				// language also accepts locale aliases (en_US, 中文, ...), which an
				// enum would flag, so the canonical values are only examples.
				s["examples"] = values
			} else {
				s["enum"] = values
			}
		}
	}
	for name, v := range schemaRanges[k.Pattern] {
		s[name] = v
	}
	if d := configKeyDescriptions[k.Pattern]; d != "" {
		s["description"] = d
	}
	return s
}

// schemaRanges holds the numeric bounds the readers enforce (and only those).
var schemaRanges = map[string]map[string]any{
	"context.idle_min_ratio": {"minimum": 0, "maximum": 1},
	"context.fold_every":     {"minimum": 0},
	"context.fold_keep":      {"minimum": 1},
	"context.fold_at":        {"minimum": 0, "exclusiveMaximum": 1},
	// 0 (or unset) keeps the default threshold, otherwise 0.3..0.95.
	"context.autocompact_ratio": {"anyOf": []any{
		map[string]any{"const": 0},
		map[string]any{"minimum": MinAutocompactRatio, "maximum": MaxAutocompactRatio},
	}},
}
