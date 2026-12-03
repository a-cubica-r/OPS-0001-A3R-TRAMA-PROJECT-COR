package mcp

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseLocal(t *testing.T) {
	data := []byte(`{
  "format": 1,
  "type": "local",
  "command": "npx",
  "args": ["-y", "@acme/server"],
  "env": {"DB_HOST": "${DB_HOST}", "TOKEN": "${DB_PASSWORD}"},
  "repos": ["api"],
  "claude": {"timeout": 30},
  "opencode": {"enabled": true}
}`)
	def, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if def.Type != TypeLocal || def.Command != "npx" || len(def.Args) != 2 {
		t.Fatalf("def = %+v", def)
	}
	if got := strings.Join(def.References(), ","); got != "DB_HOST,DB_PASSWORD" {
		t.Errorf("references = %q", got)
	}
	if !def.AppliesTo("api") || def.AppliesTo("web") {
		t.Error("repo selection is wrong")
	}
	if def.Repos[0] != "api" {
		t.Errorf("repos = %v", def.Repos)
	}
}

func TestParseRemote(t *testing.T) {
	data := []byte(`{
  "format": 1,
  "type": "remote",
  "url": "https://${MCP_USER}:${MCP_PASS}@mcp.example.com/sse",
  "headers": {"Authorization": "${MCP_TOKEN}"},
  "repos": ["*"]
}`)
	def, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if def.Type != TypeRemote {
		t.Fatalf("type = %q", def.Type)
	}
	if got := strings.Join(def.References(), ","); got != "MCP_PASS,MCP_TOKEN,MCP_USER" {
		t.Errorf("references = %q", got)
	}
}

func TestParseDefaultsRepos(t *testing.T) {
	def, err := Parse([]byte(`{"format":1,"type":"remote","url":"https://example.com/mcp"}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(def.Repos) != 1 || def.Repos[0] != "*" {
		t.Errorf("repos = %v", def.Repos)
	}
}

func TestOverridesAllowed(t *testing.T) {
	data := []byte(`{
  "format": 1,
  "type": "local",
  "command": "npx",
  "claude": {"timeout": 30},
  "opencode": {
    "timeout": 10000,
    "enabled": true,
    "oauth": {
      "clientId": "${OAUTH_CLIENT_ID}",
      "clientSecret": "${OAUTH_CLIENT_SECRET}",
      "scope": "read write"
    }
  }
}`)
	def, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if string(def.Claude["timeout"]) != "30" {
		t.Errorf("claude timeout = %s", def.Claude["timeout"])
	}
	if string(def.OpenCode["enabled"]) != "true" {
		t.Errorf("opencode enabled = %s", def.OpenCode["enabled"])
	}
}

func TestOverridesOAuthFalseAndEmpty(t *testing.T) {
	for _, body := range []string{`false`, `{}`} {
		data := []byte(`{"format":1,"type":"local","command":"npx","opencode":{"oauth":` + body + `}}`)
		if _, err := Parse(data); err != nil {
			t.Errorf("oauth %s: %v", body, err)
		}
	}
}

func TestParseInvalid(t *testing.T) {
	cases := map[string]string{
		"missing format":       `{"type":"local","command":"npx"}`,
		"newer format":         `{"format":2,"type":"local","command":"npx"}`,
		"unknown field":        `{"format":1,"type":"local","command":"npx","extra":1}`,
		"bad type":             `{"format":1,"type":"docker","command":"npx"}`,
		"missing command":      `{"format":1,"type":"local","args":["x"]}`,
		"local with url":       `{"format":1,"type":"local","command":"npx","url":"https://x"}`,
		"remote with command":  `{"format":1,"type":"remote","command":"npx","url":"https://x"}`,
		"literal env":          `{"format":1,"type":"local","command":"npx","env":{"A":"secret"}}`,
		"default ref":          `{"format":1,"type":"local","command":"npx","env":{"A":"${B:-x}"}}`,
		"literal header":       `{"format":1,"type":"remote","url":"https://x","headers":{"A":"Bearer x"}}`,
		"file url":             `{"format":1,"type":"remote","url":"file:///tmp/x"}`,
		"literal url user":     `{"format":1,"type":"remote","url":"https://user:pass@x"}`,
		"bad repo":             `{"format":1,"type":"local","command":"npx","repos":["../x"]}`,
		"wildcard and name":    `{"format":1,"type":"local","command":"npx","repos":["*","api"]}`,
		"bad override":         `{"format":1,"type":"local","command":"npx","claude":{"x":}}`,
		"claude command":       `{"format":1,"type":"local","command":"npx","claude":{"command":"other"}}`,
		"claude args":          `{"format":1,"type":"local","command":"npx","claude":{"args":["x"]}}`,
		"claude env":           `{"format":1,"type":"local","command":"npx","claude":{"env":{"A":"b"}}}`,
		"claude unknown":       `{"format":1,"type":"local","command":"npx","claude":{"mode":"x"}}`,
		"opencode environment": `{"format":1,"type":"local","command":"npx","opencode":{"environment":{"A":"b"}}}`,
		"opencode url":         `{"format":1,"type":"local","command":"npx","opencode":{"url":"https://x"}}`,
		"opencode headers":     `{"format":1,"type":"local","command":"npx","opencode":{"headers":{"A":"b"}}}`,
		"opencode type":        `{"format":1,"type":"local","command":"npx","opencode":{"type":"remote"}}`,
		"opencode unknown":     `{"format":1,"type":"local","command":"npx","opencode":{"command":"x"}}`,
		"oauth true":           `{"format":1,"type":"local","command":"npx","opencode":{"oauth":true}}`,
		"oauth null":           `{"format":1,"type":"local","command":"npx","opencode":{"oauth":null}}`,
		"oauth string":         `{"format":1,"type":"local","command":"npx","opencode":{"oauth":"x"}}`,
		"oauth literal":        `{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"secret"}}}`,
		"oauth non-string":     `{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":1}}}`,
		"oauth bad scope":      `{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"scope":1}}}`,
		"enabled and disabled": `{"format":1,"type":"local","command":"npx","opencode":{"enabled":true,"disabled":false}}`,
		"disabled string":      `{"format":1,"type":"local","command":"npx","opencode":{"disabled":"no"}}`,
		"timeout negative":     `{"format":1,"type":"local","command":"npx","claude":{"timeout":-1}}`,
		"timeout string":       `{"format":1,"type":"local","command":"npx","claude":{"timeout":"10"}}`,
		"enabled string":       `{"format":1,"type":"local","command":"npx","opencode":{"enabled":"yes"}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse([]byte(body)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestNormalizeJSONC(t *testing.T) {
	input := `{
  // a line comment
  "url": "https://example.com/a//b",
  /* a block
     comment */
  "servers": {"db": {"command": ["npx", "x"],}},
  "escaped": "quote \" // not a comment",
}`
	out, err := NormalizeJSONC([]byte(input))
	if err != nil {
		t.Fatalf("NormalizeJSONC: %v", err)
	}
	if !json.Valid(out) {
		t.Fatalf("output is not valid JSON: %s", out)
	}
	if !strings.Contains(string(out), "https://example.com/a//b") {
		t.Errorf("comment markers inside a string were removed: %s", out)
	}
	if strings.Contains(string(out), "line comment") || strings.Contains(string(out), "block") {
		t.Errorf("comments survived: %s", out)
	}
	if !strings.Contains(string(out), `quote \" // not a comment`) {
		t.Errorf("escaped string was altered: %s", out)
	}
}

func TestNormalizeJSONCRejectsBroken(t *testing.T) {
	for name, input := range map[string]string{
		"unterminated string":  `{"a": "x}`,
		"unterminated comment": `{"a": 1} /* never closed`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NormalizeJSONC([]byte(input)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestParseOSFilter(t *testing.T) {
	def, err := Parse([]byte(`{"format":1,"type":"local","command":"npx","os":["windows"]}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !def.AppliesToOS("windows") || def.AppliesToOS("linux") {
		t.Errorf("os = %v", def.OS)
	}
	if got, err := Parse([]byte(`{"format":1,"type":"local","command":"npx"}`)); err != nil || !got.AppliesToOS("linux") {
		t.Errorf("omitido debe aplicar a todos: %v %v", got, err)
	}
	for _, body := range []string{
		`{"format":1,"type":"local","command":"npx","os":["plan9"]}`,
		`{"format":1,"type":"local","command":"npx","os":["windows","windows"]}`,
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("expected an error for %s", body)
		}
	}
}

func TestOSIsNotPartOfTrustHash(t *testing.T) {
	base := Definition{Format: 1, Type: TypeLocal, Command: "npx"}
	win := base
	win.OS = []string{OSWindows}
	if TrustHash(base) != TrustHash(win) {
		t.Error("the OS filter changed the trust hash")
	}
}

func TestLoomTokenOnlyInCommandAndArgs(t *testing.T) {
	valid := []string{
		`{"format":1,"type":"local","command":"${TRAMA_LOOM}/bin/server"}`,
		`{"format":1,"type":"local","command":"npx","args":["--root","${TRAMA_LOOM}"]}`,
	}
	for _, body := range valid {
		if _, err := Parse([]byte(body)); err != nil {
			t.Errorf("valid token rejected: %v (%s)", err, body)
		}
	}
	invalid := []string{
		`{"format":1,"type":"local","command":"npx","env":{"A":"${TRAMA_LOOM}"}}`,
		`{"format":1,"type":"remote","url":"https://x","headers":{"A":"${TRAMA_LOOM}"}}`,
		`{"format":1,"type":"remote","url":"https://${TRAMA_LOOM}@x"}`,
		`{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"${TRAMA_LOOM}"}}}`,
	}
	for _, body := range invalid {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("token accepted outside command/args: %s", body)
		}
	}
}

func TestResolveLoom(t *testing.T) {
	dir := `C:\work\loom`
	def := Definition{
		Format:  1,
		Type:    TypeLocal,
		Command: "${TRAMA_LOOM}/bin/server",
		Args:    []string{"--root", "${TRAMA_LOOM}"},
	}
	got := ResolveLoom(def, dir)
	if got.Command != dir+`/bin/server` {
		t.Errorf("command = %q", got.Command)
	}
	if len(got.Args) != 2 || got.Args[1] != dir || got.Args[0] != "--root" {
		t.Errorf("args = %v", got.Args)
	}
	if def.Command != "${TRAMA_LOOM}/bin/server" {
		t.Error("ResolveLoom mutated the input")
	}
	if other := ResolveLoom(Definition{Format: 1, Type: TypeLocal, Command: "npx"}, dir); other.Command != "npx" {
		t.Errorf("resolved an unrelated definition: %+v", other)
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	def := Definition{
		Name:    "db",
		Format:  1,
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"-y", "server"},
		Env:     map[string]string{"DB_HOST": "${DB_HOST}"},
	}
	data, err := Marshal(def)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	got, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got.Command != "npx" || got.Env["DB_HOST"] != "${DB_HOST}" || got.Repos[0] != "*" {
		t.Errorf("round trip = %+v", got)
	}
}

func TestTrustHashChangesWithCommand(t *testing.T) {
	a := Definition{Format: 1, Type: TypeLocal, Command: "npx", Args: []string{"a"}}
	b := Definition{Format: 1, Type: TypeLocal, Command: "npx", Args: []string{"b"}}
	if TrustHash(a) == TrustHash(b) {
		t.Error("hash does not change with the arguments")
	}
	if TrustHash(a) != TrustHash(a) {
		t.Error("hash is not stable")
	}
}

func TestTrustHashIncludesOverrides(t *testing.T) {
	base := Definition{Format: 1, Type: TypeLocal, Command: "npx"}
	timeout := func(n string) map[string]json.RawMessage {
		return map[string]json.RawMessage{"timeout": json.RawMessage(n)}
	}
	a := base
	a.Claude = timeout("10")
	b := base
	b.Claude = timeout("20")
	c := base
	c.OpenCode = map[string]json.RawMessage{
		"enabled": json.RawMessage(`true`),
		"timeout": json.RawMessage(`10`),
	}
	d := base
	d.OpenCode = map[string]json.RawMessage{
		"timeout": json.RawMessage(`10`),
		"enabled": json.RawMessage(`true`),
	}
	if TrustHash(a) == TrustHash(b) {
		t.Error("changing timeout did not change the hash")
	}
	if TrustHash(base) == TrustHash(a) {
		t.Error("adding an override did not change the hash")
	}
	if TrustHash(c) != TrustHash(d) {
		t.Error("the hash depends on map order")
	}
}

func TestRenderClaude(t *testing.T) {
	defs := []Definition{{
		Name:    "db",
		Format:  1,
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"-y", "server"},
		Env:     map[string]string{"DB_HOST": "${DB_HOST}"},
		Repos:   []string{"*"},
	}, {
		Name:    "remote",
		Format:  1,
		Type:    TypeRemote,
		URL:     "https://${USER}:${PASS}@example.com/mcp",
		Headers: map[string]string{"Authorization": "${TOKEN}"},
		Repos:   []string{"*"},
	}}
	data, err := RenderClaude(defs, Options{GOOS: "linux"})
	if err != nil {
		t.Fatalf("RenderClaude: %v", err)
	}
	var root struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("json: %v", err)
	}
	local := root.MCPServers["db"]
	if local["command"] != "npx" {
		t.Errorf("local command = %v", local["command"])
	}
	fmtArgs, _ := json.Marshal(local["args"])
	if string(fmtArgs) != `["-y","server"]` {
		t.Errorf("local args = %s", fmtArgs)
	}
	remote := root.MCPServers["remote"]
	if remote["type"] != "http" {
		t.Errorf("remote type = %v", remote["type"])
	}
}

func TestRenderClaudeWindowsWrapper(t *testing.T) {
	defs := []Definition{{Name: "db", Format: 1, Type: TypeLocal, Command: "npx", Args: []string{"server"}, Repos: []string{"*"}}}
	lookPath := func(string) (string, error) { return `C:\Program Files\nodejs\npx.cmd`, nil }
	data, err := RenderClaude(defs, Options{GOOS: "windows", LookPath: lookPath})
	if err != nil {
		t.Fatalf("RenderClaude: %v", err)
	}
	var root struct {
		MCPServers map[string]struct {
			Command string   `json:"command"`
			Args    []string `json:"args"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("json: %v", err)
	}
	got := root.MCPServers["db"]
	if got.Command != "cmd" || len(got.Args) != 3 || got.Args[0] != "/c" || got.Args[1] != "npx" || got.Args[2] != "server" {
		t.Errorf("entry = %+v", got)
	}

	data, err = RenderClaude(defs, Options{GOOS: "windows", LookPath: func(string) (string, error) { return `C:\Go\bin\uvx.exe`, nil }})
	if err != nil {
		t.Fatalf("RenderClaude: %v", err)
	}
	if strings.Contains(string(data), `"cmd"`) {
		t.Errorf("uvx.exe should not be wrapped: %s", data)
	}
}

func TestRenderOpenCodeLayouts(t *testing.T) {
	defs := []Definition{{
		Name:    "db",
		Format:  1,
		Type:    TypeLocal,
		Command: "npx",
		Args:    []string{"-y", "server"},
		Env:     map[string]string{"DB_HOST": "${DB_HOST}"},
		Repos:   []string{"*"},
	}}
	v2, err := RenderOpenCode(defs, Options{})
	if err != nil {
		t.Fatalf("RenderOpenCode: %v", err)
	}
	if !strings.Contains(string(v2), `"servers"`) {
		t.Errorf("V2 = %s", v2)
	}
	if !strings.Contains(string(v2), `"{env:DB_HOST}"`) {
		t.Errorf("reference was not translated: %s", v2)
	}
	v1, err := RenderOpenCode(defs, Options{OpenCodeMajor: 1})
	if err != nil {
		t.Fatalf("RenderOpenCode V1: %v", err)
	}
	if strings.Contains(string(v1), `"servers"`) {
		t.Errorf("V1 = %s", v1)
	}
}

func TestRenderOpenCodeEnabledDisabled(t *testing.T) {
	makeDef := func(key, value string) Definition {
		return Definition{
			Name: "db", Format: 1, Type: TypeLocal, Command: "npx", Repos: []string{"*"},
			OpenCode: map[string]json.RawMessage{key: json.RawMessage(value)},
		}
	}
	cases := []struct {
		name  string
		major int
		def   Definition
		want  string
		not   string
	}{
		{"v2 enabled false", 2, makeDef("enabled", "false"), `"disabled":true`, `"enabled"`},
		{"v2 enabled true", 2, makeDef("enabled", "true"), `"disabled":false`, `"enabled"`},
		{"v2 disabled true", 2, makeDef("disabled", "true"), `"disabled":true`, `"enabled"`},
		{"v1 disabled true", 1, makeDef("disabled", "true"), `"enabled":false`, `"disabled"`},
		{"v1 disabled false", 1, makeDef("disabled", "false"), `"enabled":true`, `"disabled"`},
		{"v1 enabled false", 1, makeDef("enabled", "false"), `"enabled":false`, `"disabled"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := RenderOpenCode([]Definition{tc.def}, Options{OpenCodeMajor: tc.major})
			if err != nil {
				t.Fatalf("RenderOpenCode: %v", err)
			}
			if !strings.Contains(string(data), tc.want) {
				t.Errorf("missing %s in %s", tc.want, data)
			}
			if strings.Contains(string(data), tc.not) {
				t.Errorf("unexpected %s in %s", tc.not, data)
			}
		})
	}
}

func TestRenderOpenCodeOAuthKeys(t *testing.T) {
	def := Definition{
		Name: "db", Format: 1, Type: TypeLocal, Command: "npx", Repos: []string{"*"},
		OpenCode: map[string]json.RawMessage{
			"oauth": json.RawMessage(`{"clientId":"${OAUTH_CLIENT_ID}","clientSecret":"${OAUTH_CLIENT_SECRET}","scope":"read"}`),
		},
	}
	v2, err := RenderOpenCode([]Definition{def}, Options{OpenCodeMajor: 2})
	if err != nil {
		t.Fatalf("V2: %v", err)
	}
	if !strings.Contains(string(v2), `"client_id":"{env:OAUTH_CLIENT_ID}"`) ||
		!strings.Contains(string(v2), `"client_secret":"{env:OAUTH_CLIENT_SECRET}"`) {
		t.Errorf("V2 oauth keys = %s", v2)
	}
	v1, err := RenderOpenCode([]Definition{def}, Options{OpenCodeMajor: 1})
	if err != nil {
		t.Fatalf("V1: %v", err)
	}
	if !strings.Contains(string(v1), `"clientId":"{env:OAUTH_CLIENT_ID}"`) ||
		!strings.Contains(string(v1), `"clientSecret":"{env:OAUTH_CLIENT_SECRET}"`) {
		t.Errorf("V1 oauth keys = %s", v1)
	}
}

func TestRenderAppliesSafeOverrides(t *testing.T) {
	def := Definition{
		Name: "db", Format: 1, Type: TypeLocal, Command: "npx", Repos: []string{"*"},
		Claude: map[string]json.RawMessage{"timeout": json.RawMessage(`30`)},
		OpenCode: map[string]json.RawMessage{
			"enabled": json.RawMessage(`false`),
			"oauth":   json.RawMessage(`{"clientSecret":"${OAUTH_CLIENT_SECRET}","scope":"read"}`),
		},
	}
	claude, err := RenderClaude([]Definition{def}, Options{GOOS: "linux"})
	if err != nil {
		t.Fatalf("RenderClaude: %v", err)
	}
	if !strings.Contains(string(claude), `"timeout": 30`) {
		t.Errorf("claude timeout not applied: %s", claude)
	}
	open, err := RenderOpenCode([]Definition{def}, Options{})
	if err != nil {
		t.Fatalf("RenderOpenCode: %v", err)
	}
	if !strings.Contains(string(open), `"disabled":true`) || !strings.Contains(string(open), `"client_secret":"{env:OAUTH_CLIENT_SECRET}"`) {
		t.Errorf("opencode overrides not applied: %s", open)
	}
}

func TestRenderRejectsUnsafeOverrides(t *testing.T) {
	claude := Definition{
		Name: "db", Format: 1, Type: TypeLocal, Command: "npx", Repos: []string{"*"},
		Claude: map[string]json.RawMessage{"command": json.RawMessage(`"other"`)},
	}
	if _, err := RenderClaude([]Definition{claude}, Options{GOOS: "linux"}); err == nil {
		t.Error("RenderClaude accepted a command override")
	}
	open := Definition{
		Name: "db", Format: 1, Type: TypeLocal, Command: "npx", Repos: []string{"*"},
		OpenCode: map[string]json.RawMessage{"environment": json.RawMessage(`{"A":"b"}`)},
	}
	if _, err := RenderOpenCode([]Definition{open}, Options{}); err == nil {
		t.Error("RenderOpenCode accepted an environment override")
	}
}

func TestFromClaude(t *testing.T) {
	data := []byte(`{
  "mcpServers": {
    "posgrados-railway": {
      "command": "npx",
      "args": ["-y", "server"],
      "env": {"MYSQL_HOST": "real-host", "MYSQL_PASSWORD": "${EXISTING}"}
    },
    "remote": {
      "type": "http",
      "url": "https://user:pass@example.com/mcp",
      "headers": {"Authorization": "{env:TOKEN}"}
    }
  }
}`)
	imported, invalid, err := FromClaude(data)
	if err != nil {
		t.Fatalf("FromClaude: %v", err)
	}
	if len(invalid) != 0 {
		t.Fatalf("invalid = %v", invalid)
	}
	if len(imported) != 2 {
		t.Fatalf("imported = %d", len(imported))
	}
	var local, remote *Imported
	for i := range imported {
		switch imported[i].Name {
		case "posgrados-railway":
			local = &imported[i]
		case "remote":
			remote = &imported[i]
		}
	}
	if local == nil || remote == nil {
		t.Fatalf("missing servers: %+v", imported)
	}
	if local.Def.Env["MYSQL_HOST"] != "${POSGRADOS_RAILWAY_MYSQL_HOST}" {
		t.Errorf("local env = %v", local.Def.Env)
	}
	if local.Def.Env["MYSQL_PASSWORD"] != "${EXISTING}" {
		t.Errorf("existing reference changed: %v", local.Def.Env)
	}
	if strings.Join(local.Vars, ",") != "POSGRADOS_RAILWAY_MYSQL_HOST" {
		t.Errorf("local vars = %v", local.Vars)
	}
	if remote.Def.URL != "https://${REMOTE_USER}:${REMOTE_PASSWORD}@example.com/mcp" {
		t.Errorf("remote url = %q", remote.Def.URL)
	}
	if remote.Def.Headers["Authorization"] != "${TOKEN}" {
		t.Errorf("header = %v", remote.Def.Headers)
	}
}

func TestFromOpenCodeV1AndV2(t *testing.T) {
	v1 := []byte(`{"mcp":{"db":{"type":"local","command":["npx","server"],"environment":{"HOST":"literal"}}}}`)
	imported, invalid, err := FromOpenCode(v1)
	if err != nil || len(invalid) != 0 || len(imported) != 1 {
		t.Fatalf("v1 = %+v %+v %v", imported, invalid, err)
	}
	if imported[0].Def.Env["HOST"] != "${DB_HOST}" {
		t.Errorf("v1 env = %v", imported[0].Def.Env)
	}

	v2 := []byte(`{"mcp":{"servers":{"db":{"type":"remote","url":"https://example.com/mcp","headers":{"X-Key":"{env:KEY}"}}}}}`)
	imported, invalid, err = FromOpenCode(v2)
	if err != nil || len(invalid) != 0 || len(imported) != 1 {
		t.Fatalf("v2 = %+v %+v %v", imported, invalid, err)
	}
	if imported[0].Def.Headers["X-Key"] != "${KEY}" {
		t.Errorf("v2 header = %v", imported[0].Def.Headers)
	}
}

func TestHasLiteralSecret(t *testing.T) {
	if !HasLiteralSecret([]byte(`{"format":1,"type":"local","command":"npx","env":{"A":"secret"}}`)) {
		t.Error("literal env not detected")
	}
	if !HasLiteralSecret([]byte(`{"format":1,"type":"remote","url":"https://user:pass@x"}`)) {
		t.Error("literal url credentials not detected")
	}
	if HasLiteralSecret([]byte(`{"format":1,"type":"local","command":"npx","env":{"A":"${A}"}}`)) {
		t.Error("reference flagged as literal")
	}
	if !HasLiteralSecret([]byte(`{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"secret"}}}`)) {
		t.Error("literal oauth value not detected")
	}
	if HasLiteralSecret([]byte(`{"format":1,"type":"local","command":"npx","opencode":{"oauth":{"clientSecret":"${OAUTH_CLIENT_SECRET}","scope":"read"}}}`)) {
		t.Error("oauth reference or scope flagged as literal")
	}
	if HasLiteralSecret([]byte(`{"format":1,"type":"local","command":"npx","opencode":{"oauth":false}}`)) {
		t.Error("oauth false flagged as literal")
	}
}

func TestStripOpenCodeMCP(t *testing.T) {
	data := []byte(`{"instructions":["AGENTS.md"],"mcp":{"db":{}}}`)
	out, had, err := StripOpenCodeMCP(data)
	if err != nil || !had {
		t.Fatalf("StripOpenCodeMCP = %v %v", had, err)
	}
	if strings.Contains(string(out), "mcp") {
		t.Errorf("mcp was not stripped: %s", out)
	}
	if !strings.Contains(string(out), "instructions") {
		t.Errorf("other keys were lost: %s", out)
	}
}

func TestVarName(t *testing.T) {
	cases := map[[2]string]string{
		{"posgrados-railway", "MYSQL_HOST"}: "POSGRADOS_RAILWAY_MYSQL_HOST",
		{"2fa", "key"}:                      "MCP_2FA_KEY",
		{"a--b", "x y"}:                     "A_B_X_Y",
	}
	for input, want := range cases {
		if got := VarName(input[0], input[1]); got != want {
			t.Errorf("VarName(%q,%q) = %q, want %q", input[0], input[1], got, want)
		}
	}
}
