package axconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gookit/goutil/x/assert"
	"github.com/inhere/suga/pkg/agentcore/tools/mcp"
)

func TestReadClaudeMCPConfigs(t *testing.T) {
	first := filepath.Join(t.TempDir(), "first.json")
	second := filepath.Join(t.TempDir(), "second.json")
	assert.NoErr(t, os.WriteFile(first, []byte(`{"mcpServers":{"alpha":{"command":"server-a","args":["--stdio"],"env":{"MODE":"test"}}}}`), 0600))
	assert.NoErr(t, os.WriteFile(second, []byte(`{"mcpServers":{"beta":{"command":"server-b"}}}`), 0600))
	servers, err := ReadClaudeMCPConfigs([]string{first, second})
	assert.NoErr(t, err)
	assert.Eq(t, 2, len(servers))
	assert.Eq(t, "alpha", servers[0].ID)
	assert.Eq(t, "--stdio", servers[0].Args[0])
	assert.Eq(t, "test", servers[0].Env["MODE"])
	assert.Eq(t, mcp.TransportStdio, servers[0].Transport)
	assert.Eq(t, "beta", servers[1].ID)
}

// TestReadClaudeMCPConfigsHTTP: --mcp-config accepts the Claude-style HTTP
// entries next to stdio ones: type http / streamable_http (or a bare url, which
// implies streamable_http), url and headers with ${VAR} expanded from the
// environment or $SUGA_HOME/.env (suga-ulhh).
func TestReadClaudeMCPConfigsHTTP(t *testing.T) {
	t.Run("http, streamable_http and a bare url share a file with stdio", func(t *testing.T) {
		t.Setenv("SUGA_TEST_MCP_TOKEN", "secret-token")
		path := filepath.Join(t.TempDir(), "mcp.json")
		content := `{"mcpServers":{
			"local":{"command":"server-a","args":["--stdio"],"env":{"MODE":"test"}},
			"remote":{"type":"http","url":"https://mcp.example.test/mcp","headers":{"Authorization":"Bearer ${SUGA_TEST_MCP_TOKEN}","X-Trace":" t "}},
			"streamed":{"type":"streamable_http","url":"http://127.0.0.1:8787/mcp"},
			"inferred":{"url":"https://mcp.example.test/other"}
		}}`
		assert.NoErr(t, os.WriteFile(path, []byte(content), 0600))

		servers, err := ReadClaudeMCPConfigs([]string{path})
		assert.NoErr(t, err)
		assert.Require(t, assert.Len(t, servers, 4))
		byID := map[string]mcp.ServerSettings{}
		for _, s := range servers {
			byID[s.ID] = s
		}
		local := byID["local"]
		assert.Eq(t, mcp.TransportStdio, local.Transport)
		assert.Eq(t, "server-a", local.Command)
		assert.Eq(t, []string{"--stdio"}, local.Args)
		assert.Eq(t, "test", local.Env["MODE"])

		remote := byID["remote"]
		assert.Eq(t, mcp.TransportStreamableHTTP, remote.Transport)
		assert.Eq(t, "https://mcp.example.test/mcp", remote.URL)
		assert.Eq(t, "Bearer secret-token", remote.Headers["Authorization"])
		assert.Eq(t, "t", remote.Headers["X-Trace"])
		assert.Eq(t, mcp.TransportStreamableHTTP, byID["streamed"].Transport)
		assert.Eq(t, mcp.TransportStreamableHTTP, byID["inferred"].Transport)
		assert.Eq(t, "https://mcp.example.test/other", byID["inferred"].URL)
	})

	t.Run("rejects mixed fields and unknown transports without echoing headers", func(t *testing.T) {
		const secret = "top-secret-token-value"
		t.Setenv("SUGA_TEST_MCP_TOKEN", secret)
		path := filepath.Join(t.TempDir(), "mcp.json")
		auth := `"headers":{"Authorization":"Bearer ${SUGA_TEST_MCP_TOKEN}"}`
		cases := map[string]string{
			"command and url":    `{"mcpServers":{"bad":{"command":"server","url":"https://mcp.example.test/mcp"}}}`,
			"headers on stdio":   `{"mcpServers":{"bad":{"command":"server",` + auth + `}}}`,
			"legacy sse":         `{"mcpServers":{"bad":{"type":"sse","url":"https://mcp.example.test/sse",` + auth + `}}}`,
			"unknown transport":  `{"mcpServers":{"bad":{"type":"websocket","url":"wss://mcp.example.test/mcp"}}}`,
			"non http url":       `{"mcpServers":{"bad":{"url":"ftp://mcp.example.test/mcp",` + auth + `}}}`,
			"http without url":   `{"mcpServers":{"bad":{"type":"http","command":"server"}}}`,
			"no command or url":  `{"mcpServers":{"bad":{` + auth + `}}}`,
			"type and transport": `{"mcpServers":{"bad":{"type":"http","transport":"http","url":"https://mcp.example.test/mcp"}}}`,
			"non-string type":    `{"mcpServers":{"bad":{"type":2,"url":"https://mcp.example.test/mcp"}}}`,
		}
		for name, content := range cases {
			t.Run(name, func(t *testing.T) {
				assert.NoErr(t, os.WriteFile(path, []byte(content), 0600))
				_, err := ReadClaudeMCPConfigs([]string{path})
				assert.Require(t, assert.True(t, err != nil))
				assert.StrContains(t, err.Error(), `"bad"`)
				assert.NotContains(t, err.Error(), secret)
			})
		}
	})

	t.Run("rejects duplicates and empty names", func(t *testing.T) {
		first := filepath.Join(t.TempDir(), "first.json")
		second := filepath.Join(t.TempDir(), "second.json")
		assert.NoErr(t, os.WriteFile(first, []byte(`{"mcpServers":{"same":{"url":"https://mcp.example.test/mcp"}}}`), 0600))
		assert.NoErr(t, os.WriteFile(second, []byte(`{"mcpServers":{"same":{"command":"server"}}}`), 0600))
		_, err := ReadClaudeMCPConfigs([]string{first, second})
		assert.ErrMsgContains(t, err, `duplicate MCP server "same"`)

		blank := filepath.Join(t.TempDir(), "blank.json")
		assert.NoErr(t, os.WriteFile(blank, []byte(`{"mcpServers":{"  ":{"command":"server"}}}`), 0600))
		_, err = ReadClaudeMCPConfigs([]string{blank})
		assert.ErrMsgContains(t, err, "empty server name")
	})
}
