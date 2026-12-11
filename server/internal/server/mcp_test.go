package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"rill/internal/version"
)

type headerRoundTripper struct {
	base http.RoundTripper
	auth string
}

func (h headerRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	request = request.Clone(request.Context())
	request.Header.Set("Authorization", h.auth)
	return h.base.RoundTrip(request)
}

func mcpPost(t *testing.T, client *testClient, token string, payload map[string]any, wantStatus int) map[string]any {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, client.base+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != wantStatus {
		t.Fatalf("mcp status %d, want %d: %s", response.StatusCode, wantStatus, data)
	}
	if wantStatus != http.StatusOK {
		return nil
	}
	// Streamable HTTP defaults to SSE; accept a plain JSON body as well.
	raw := strings.TrimSpace(string(data))
	if strings.HasPrefix(raw, "{") {
		var result map[string]any
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatalf("decode MCP JSON: %v: %s", err, data)
		}
		return result
	}
	var result map[string]any
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" {
			continue
		}
		if err := json.Unmarshal([]byte(payload), &result); err != nil {
			t.Fatalf("decode MCP SSE: %v: %s", err, payload)
		}
	}
	if result == nil {
		t.Fatalf("empty MCP response: %s", data)
	}
	return result
}

func TestMCPBearerAuthToolsAndTokenLifecycle(t *testing.T) {
	app, client := newTestApp(t, true)
	client.login()

	// 默认关闭。
	mcpPost(t, client, "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/list",
	}, http.StatusNotFound)

	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)

	mcpPost(t, client, "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/list",
	}, http.StatusUnauthorized)
	mcpPost(t, client, "rill_mcp_wrong", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/list",
	}, http.StatusUnauthorized)

	var created MCPTokenCreated
	client.decode(http.MethodPost, "/api/v1/mcp/tokens", map[string]any{"name": "测试 Agent"}, true, http.StatusCreated, &created)
	if !strings.HasPrefix(created.Token, mcpTokenPrefix) || created.Masked == created.Token {
		t.Fatalf("unexpected token payload: %+v", created)
	}
	var tokens []MCPToken
	client.decode(http.MethodGet, "/api/v1/mcp/tokens", nil, false, http.StatusOK, &tokens)
	if len(tokens) != 1 || tokens[0].Name != "测试 Agent" || tokens[0].Masked != created.Masked {
		t.Fatalf("token list: %+v", tokens)
	}

	list := mcpPost(t, client, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list",
	}, http.StatusOK)
	result, _ := list["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	if len(tools) < 10 {
		t.Fatalf("tools/list returned %d tools: %+v", len(tools), list)
	}
	names := map[string]bool{}
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		name, _ := tool["name"].(string)
		names[name] = true
	}
	for _, want := range []string{"list_sources", "list_items", "get_item", "create_source", "update_item_state", "create_filter_rule", "create_digest_rule"} {
		if !names[want] {
			t.Fatalf("missing tool %q in %v", want, names)
		}
	}
	// REQ-052：全权限 Token 的 tools/list 包含全部删除工具。
	for _, want := range []string{
		"delete_folder", "delete_source", "delete_sources", "delete_item_note",
		"delete_filter_rule", "delete_digest_rule", "delete_push_channel",
	} {
		if !names[want] {
			t.Fatalf("missing delete tool %q in %v", want, names)
		}
	}

	call := mcpPost(t, client, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "create_folder", "arguments": map[string]any{"name": "MCP 创建"}},
	}, http.StatusOK)
	callResult, _ := call["result"].(map[string]any)
	content, _ := callResult["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("empty tool result: %+v", call)
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	var folder Folder
	if err := json.Unmarshal([]byte(text), &folder); err != nil {
		t.Fatalf("tool result is not folder JSON: %v: %s", err, text)
	}
	if folder.ID == 0 || folder.Name != "MCP 创建" {
		t.Fatalf("created folder: %+v", folder)
	}

	client.decode(http.MethodGet, "/api/v1/mcp/tokens", nil, false, http.StatusOK, &tokens)
	if len(tokens) != 1 || tokens[0].LastUsedAt == nil || *tokens[0].LastUsedAt == "" {
		t.Fatalf("token last_used_at not updated: %+v", tokens)
	}

	client.decode(http.MethodDelete, "/api/v1/mcp/tokens/"+strconv.FormatInt(created.ID, 10), nil, true, http.StatusNoContent, nil)
	mcpPost(t, client, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/list",
	}, http.StatusUnauthorized)

	if _, err := app.db.ExecContext(context.Background(), `SELECT 1`); err != nil {
		t.Fatal(err)
	}
}

func TestMCPOfficialClientHandshake(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)
	var created MCPTokenCreated
	client.decode(http.MethodPost, "/api/v1/mcp/tokens", map[string]any{"name": "官方客户端"}, true, http.StatusCreated, &created)

	httpClient := &http.Client{Transport: headerRoundTripper{
		base: http.DefaultTransport,
		auth: "Bearer " + created.Token,
	}}
	transport := &mcp.StreamableClientTransport{
		Endpoint:   client.base + "/mcp",
		HTTPClient: httpClient,
		MaxRetries: -1,
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "rill-test", Version: "1.0.0"}, nil).
		Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("connect MCP client: %v", err)
	}
	defer session.Close()
	if info := session.InitializeResult(); info == nil || info.ServerInfo == nil || info.ServerInfo.Version != version.Version {
		t.Fatalf("MCP server version = %+v, want %s", info, version.Version)
	}

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(tools.Tools) < 10 {
		t.Fatalf("only %d tools", len(tools.Tools))
	}
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_folders",
		Arguments: map[string]any{},
	})
	if err != nil {
		t.Fatalf("call list_folders: %v", err)
	}
	if result.IsError || len(result.Content) == 0 {
		t.Fatalf("list_folders result: %+v", result)
	}
}

// REQ-052：创建带 scopes 的 MCP Token。
func createScopedMCPToken(t *testing.T, client *testClient, name string, scopes []string) MCPTokenCreated {
	t.Helper()
	var created MCPTokenCreated
	client.decode(http.MethodPost, "/api/v1/mcp/tokens", map[string]any{"name": name, "scopes": scopes}, true, http.StatusCreated, &created)
	return created
}

func mcpToolNames(t *testing.T, client *testClient, token string) map[string]bool {
	t.Helper()
	list := mcpPost(t, client, token, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/list",
	}, http.StatusOK)
	result, _ := list["result"].(map[string]any)
	tools, _ := result["tools"].([]any)
	names := map[string]bool{}
	for _, entry := range tools {
		tool, _ := entry.(map[string]any)
		name, _ := tool["name"].(string)
		names[name] = true
	}
	return names
}

// REQ-052：scopes=["read"] 的 Token tools/list 只含读取工具；直接调用
// delete_source 返回 token_scope_denied。
func TestMCPTokenScopesReadOnlyFilteredAndDenied(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)
	created := createScopedMCPToken(t, client, "只读 Agent", []string{"read"})

	names := mcpToolNames(t, client, created.Token)
	if len(names) == 0 {
		t.Fatal("tools/list returned no tools")
	}
	for _, want := range []string{"list_folders", "list_items", "get_item", "get_stats"} {
		if !names[want] {
			t.Fatalf("missing read tool %q in %v", want, names)
		}
	}
	for name := range names {
		if !strings.HasPrefix(name, "list_") && !strings.HasPrefix(name, "get_") && name != "resolve_source" && name != "search_creators" {
			t.Fatalf("read token sees non-read tool %q: %v", name, names)
		}
	}

	call := mcpPost(t, client, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "delete_source", "arguments": map[string]any{"id": 1}},
	}, http.StatusOK)
	callResult, _ := call["result"].(map[string]any)
	content, _ := callResult["content"].([]any)
	if len(content) == 0 {
		t.Fatalf("empty denied result: %+v", call)
	}
	text, _ := content[0].(map[string]any)["text"].(string)
	if !strings.Contains(text, "token_scope_denied") || !strings.Contains(text, "delete_source") {
		t.Fatalf("denied result = %q", text)
	}
}

// REQ-052：scopes=["read","delete_filter_rule"] 的 Token 可用读取工具与
// delete_filter_rule，其余写入工具被拒。
func TestMCPTokenScopesToolLevelGrant(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)
	created := createScopedMCPToken(t, client, "规则清理 Agent", []string{"read", "delete_filter_rule"})

	callTool := func(name string, args map[string]any) string {
		t.Helper()
		call := mcpPost(t, client, created.Token, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		}, http.StatusOK)
		callResult, _ := call["result"].(map[string]any)
		content, _ := callResult["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("empty result for %s: %+v", name, call)
		}
		text, _ := content[0].(map[string]any)["text"].(string)
		return text
	}

	if text := callTool("list_items", map[string]any{}); strings.Contains(text, "token_scope_denied") {
		t.Fatalf("list_items should be allowed: %q", text)
	}
	if text := callTool("delete_filter_rule", map[string]any{"id": 999999}); strings.Contains(text, "token_scope_denied") {
		t.Fatalf("delete_filter_rule should be granted: %q", text)
	}
	if text := callTool("create_source", map[string]any{"feed_url": "https://example.com/feed"}); !strings.Contains(text, "token_scope_denied") {
		t.Fatalf("create_source should be denied: %q", text)
	}
}

// REQ-052 回归：scopes=["delete"] 的组级授权必须覆盖全部 7 个删除工具，
// 防止工具漏标 group 导致组授权失效（只能靠逐个勾工具名放行）。
func TestMCPTokenScopesDeleteGroupCoversAllDeleteTools(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)
	created := createScopedMCPToken(t, client, "清理 Agent", []string{"delete"})

	deleteTools := map[string]map[string]any{
		"delete_folder":       {"id": 999999},
		"delete_source":       {"id": 999999},
		"delete_sources":      {"ids": []any{999999}},
		"delete_item_note":    {"id": 999999, "note_id": 999999},
		"delete_filter_rule":  {"id": 999999},
		"delete_digest_rule":  {"id": 999999},
		"delete_push_channel": {"id": 999999},
	}

	names := mcpToolNames(t, client, created.Token)
	for name := range deleteTools {
		if !names[name] {
			t.Fatalf("delete token's tools/list missing %q: %v", name, names)
		}
	}
	if names["list_items"] || names["update_source"] {
		t.Fatalf("delete token should not see read/write tools: %v", names)
	}

	for name, args := range deleteTools {
		call := mcpPost(t, client, created.Token, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "tools/call",
			"params": map[string]any{"name": name, "arguments": args},
		}, http.StatusOK)
		callResult, _ := call["result"].(map[string]any)
		content, _ := callResult["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("empty result for %s: %+v", name, call)
		}
		text, _ := content[0].(map[string]any)["text"].(string)
		if strings.Contains(text, "token_scope_denied") {
			t.Fatalf("%s should be granted by delete group: %q", name, text)
		}
	}
}

// REQ-052：scopes 含未知元素时创建与更新都返回 400 invalid_mcp_token。
func TestMCPTokenScopesValidation(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)

	_, data := client.request(http.MethodPost, "/api/v1/mcp/tokens",
		map[string]any{"name": "坏 scopes", "scopes": []string{"read", "not_a_tool"}}, true)
	if !strings.Contains(string(data), "invalid_mcp_token") {
		t.Fatalf("create invalid scopes response: %s", data)
	}

	var created MCPTokenCreated
	client.decode(http.MethodPost, "/api/v1/mcp/tokens", map[string]any{"name": "合法"}, true, http.StatusCreated, &created)
	_, data = client.request(http.MethodPatch, "/api/v1/mcp/tokens/"+strconv.FormatInt(created.ID, 10),
		map[string]any{"scopes": []string{"bogus_tool"}}, true)
	if !strings.Contains(string(data), "invalid_mcp_token") {
		t.Fatalf("patch invalid scopes response: %s", data)
	}
	// 合法工具名可以通过。
	client.decode(http.MethodPatch, "/api/v1/mcp/tokens/"+strconv.FormatInt(created.ID, 10),
		map[string]any{"scopes": []string{"delete_source"}}, true, http.StatusOK, nil)
}

// REQ-052：PATCH 省略 scopes 不修改，传数组整体替换。
func TestMCPTokenScopesPatchSemantics(t *testing.T) {
	_, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)
	created := createScopedMCPToken(t, client, "范围令牌", []string{"read"})

	listScopes := func() []string {
		t.Helper()
		var tokens []MCPToken
		client.decode(http.MethodGet, "/api/v1/mcp/tokens", nil, false, http.StatusOK, &tokens)
		if len(tokens) != 1 {
			t.Fatalf("token list: %+v", tokens)
		}
		return tokens[0].Scopes
	}

	if got := listScopes(); len(got) != 1 || got[0] != "read" {
		t.Fatalf("scopes after create: %v", got)
	}
	client.decode(http.MethodPatch, "/api/v1/mcp/tokens/"+strconv.FormatInt(created.ID, 10),
		map[string]any{"name": "改名不改权限"}, true, http.StatusOK, nil)
	if got := listScopes(); len(got) != 1 || got[0] != "read" {
		t.Fatalf("scopes must survive name-only patch: %v", got)
	}
	client.decode(http.MethodPatch, "/api/v1/mcp/tokens/"+strconv.FormatInt(created.ID, 10),
		map[string]any{"scopes": []string{"write", "delete"}}, true, http.StatusOK, nil)
	if got := listScopes(); len(got) != 2 || got[0] != "write" || got[1] != "delete" {
		t.Fatalf("scopes must be replaced wholesale: %v", got)
	}
	client.decode(http.MethodPatch, "/api/v1/mcp/tokens/"+strconv.FormatInt(created.ID, 10),
		map[string]any{"scopes": []string{}}, true, http.StatusOK, nil)
	if got := listScopes(); len(got) != 0 {
		t.Fatalf("empty scopes must mean full access: %v", got)
	}
}

// REQ-052：存量令牌 scopes 列为 NULL 时仍是全部权限（tools/list 含删除工具）。
func TestMCPTokenLegacyNullScopesFullAccess(t *testing.T) {
	app, client := newTestApp(t, true)
	client.login()
	client.decode(http.MethodPatch, "/api/v1/settings", map[string]any{
		"mcp": map[string]any{"enabled": true},
	}, true, http.StatusOK, nil)
	var created MCPTokenCreated
	client.decode(http.MethodPost, "/api/v1/mcp/tokens", map[string]any{"name": "存量 Agent"}, true, http.StatusCreated, &created)
	// 模拟迁移 13 之前的存量数据：scopes 列为 NULL。
	if _, err := app.db.ExecContext(context.Background(), `UPDATE mcp_tokens SET scopes = NULL`); err != nil {
		t.Fatal(err)
	}

	names := mcpToolNames(t, client, created.Token)
	for _, want := range []string{"delete_source", "delete_folder", "list_items", "create_source"} {
		if !names[want] {
			t.Fatalf("NULL scopes token missing tool %q in %v", want, names)
		}
	}
	var tokens []MCPToken
	client.decode(http.MethodGet, "/api/v1/mcp/tokens", nil, false, http.StatusOK, &tokens)
	if len(tokens) != 1 || len(tokens[0].Scopes) != 0 {
		t.Fatalf("NULL scopes must serialize as empty array: %+v", tokens)
	}
}
