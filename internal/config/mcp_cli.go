package axconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
)

// ReadClaudeMCPConfigs reads repeatable Claude-style MCP configuration files
// ({"mcpServers": {...}}). A server is either stdio ({command, args, env}) or
// Streamable HTTP ({type: "http" | "streamable_http", url, headers}); both
// shapes may share one file and several files. Each entry goes through the same
// normalization as mcp.servers (command and url mutually exclusive, transport
// names, an http/https url, headers only on HTTP), with the map key as the
// server id; a duplicate id across or within the files is an error. ${VAR} in
// headers is expanded from the process environment or $SUGA_HOME/.env and an
// error never repeats a header value.
func ReadClaudeMCPConfigs(paths []string) ([]mcp.ServerSettings, error) {
	var servers []mcp.ServerSettings
	seen := make(map[string]bool)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read MCP config %q: %w", path, err)
		}
		var config struct {
			Servers map[string]json.RawMessage `json:"mcpServers"`
		}
		if err := json.Unmarshal(data, &config); err != nil {
			return nil, fmt.Errorf("parse MCP config %q: %w", path, err)
		}
		if config.Servers == nil {
			return nil, fmt.Errorf("MCP config %q requires mcpServers", path)
		}
		names := make([]string, 0, len(config.Servers))
		for name := range config.Servers {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			id := strings.TrimSpace(name)
			if id == "" {
				return nil, fmt.Errorf("MCP config %q has an empty server name", path)
			}
			if seen[id] {
				return nil, fmt.Errorf("duplicate MCP server %q", id)
			}
			var item map[string]any
			if err := json.Unmarshal(config.Servers[name], &item); err != nil {
				return nil, fmt.Errorf("MCP config %q: mcp server %q: %w", path, id, err)
			}
			if item == nil {
				return nil, fmt.Errorf("MCP config %q: mcp server %q needs a command or a url", path, id)
			}
			// Claude writes the transport as "type"; mcp.servers names the same
			// field "transport". Accept one spelling only, so they cannot conflict.
			if rawType, ok := item["type"]; ok {
				if _, isString := rawType.(string); !isString {
					return nil, fmt.Errorf("MCP config %q: mcp server %q: type must be a string", path, id)
				}
				if _, has := item["transport"]; has {
					return nil, fmt.Errorf("MCP config %q: mcp server %q: use type or transport, not both", path, id)
				}
				item["transport"] = rawType
			}
			item["id"] = id
			server, err := normalizeMCPServerSettings(item)
			if err != nil {
				return nil, fmt.Errorf("MCP config %q: %w", path, err)
			}
			seen[id] = true
			servers = append(servers, server)
		}
	}
	return servers, nil
}
