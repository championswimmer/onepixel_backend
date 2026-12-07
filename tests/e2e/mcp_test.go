package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"onepixel_backend/src/config"
	"onepixel_backend/src/db"
	"onepixel_backend/src/db/models"
	"onepixel_backend/src/dtos"
	"onepixel_backend/tests"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mcpPost sends a raw JSON-RPC request to /mcp; an empty token sends no Authorization header.
func mcpPost(method, token string, body any) *http.Response {
	req := httptest.NewRequest(method, "/mcp", bytes.NewReader(lo.Must(json.Marshal(body))))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return lo.Must(tests.App.Test(req))
}

type mcpRPCResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// mcpRPC makes a JSON-RPC call and returns the result, failing on a protocol error.
func mcpRPC(t *testing.T, token, method string, params any) json.RawMessage {
	t.Helper()
	resp := mcpPost("POST", token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	raw := lo.Must(io.ReadAll(resp.Body))
	require.Equal(t, 200, resp.StatusCode, string(raw))
	var out mcpRPCResponse
	require.NoError(t, json.Unmarshal(raw, &out), string(raw))
	require.Nil(t, out.Error, string(raw))
	return out.Result
}

type mcpToolResult struct {
	IsError           bool            `json:"isError"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	Content           []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}

func (r mcpToolResult) text() string {
	if len(r.Content) == 0 {
		return ""
	}
	return r.Content[0].Text
}

func mcpCallTool(t *testing.T, token, name string, args map[string]any) mcpToolResult {
	t.Helper()
	var res mcpToolResult
	require.NoError(t, json.Unmarshal(mcpRPC(t, token, "tools/call", map[string]any{"name": name, "arguments": args}), &res))
	return res
}

// mcpGetUrlDetails is a get_url call that is safe to use in assert.Eventually (no FailNow off the test goroutine).
func mcpGetUrlDetails(token string, args map[string]any) (d dtos.UrlDetailsResponse, ok bool) {
	resp := mcpPost("POST", token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "get_url", "arguments": args}})
	var out struct {
		Result mcpToolResult `json:"result"`
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil || json.Unmarshal(raw, &out) != nil || out.Result.IsError {
		return d, false
	}
	return d, json.Unmarshal(out.Result.StructuredContent, &d) == nil
}

// mcpCallOK calls a tool that must succeed and decodes its structured output into T.
func mcpCallOK[T any](t *testing.T, token, name string, args map[string]any) T {
	t.Helper()
	res := mcpCallTool(t, token, name, args)
	require.False(t, res.IsError, res.text())
	var out T
	require.NoError(t, json.Unmarshal(res.StructuredContent, &out), string(res.StructuredContent))
	return out
}

// mcpOAuthToken runs the real OAuth flow (register, authorize, token) and returns an MCP access token.
func mcpOAuthToken(t *testing.T, email, password string) string {
	t.Helper()
	clientID := oauthRegisterClient(t)
	code := oauthGetCode(t, clientID, email, password)
	resp := oauthForm("POST", "/oauth/token", oauthTokenForm(clientID, code))
	require.Equal(t, 200, resp.StatusCode)
	return oauthJSON(t, resp)["access_token"].(string)
}

// mcpUser creates a user with the tier and returns it with an MCP access token.
func mcpUser(t *testing.T, email, tier string) (dtos.UserResponse, string) {
	t.Helper()
	user := tests.TestUtil_CreateUser(t, email, "password123")
	if tier != "free" {
		tests.TestUtil_SetUserTier(t, user.ID, tier)
	}
	return user, mcpOAuthToken(t, email, "password123")
}

// mcpAccount is a user of the MCP tests with an MCP access token.
type mcpAccount struct {
	user  dtos.UserResponse
	token string
}

var (
	mcpAccountsOnce sync.Once
	mcpAccounts     map[string]mcpAccount
)

// mcpSharedAccount returns the shared test account of the tier ("pro", "max", "max2", "max3" or "free").
// Creating users and signing them in is slow (password hashing), so the tests share them: the tests
// that count a user's links use "max" and "pro" alone, the others only check what they create.
func mcpSharedAccount(t *testing.T, name string) mcpAccount {
	t.Helper()
	mcpAccountsOnce.Do(func() {
		mcpAccounts = map[string]mcpAccount{}
		for _, name := range []string{"pro", "max", "max2", "max3", "free"} {
			tier := name
			if strings.HasPrefix(name, "max") {
				tier = "max"
			}
			user, token := mcpUser(t, "mcp-shared-"+name+"@test.com", tier)
			mcpAccounts[name] = mcpAccount{user, token}
		}
	})
	return mcpAccounts[name]
}

func hitRedirect(t *testing.T, shortURL string) *http.Response {
	t.Helper()
	req := httptest.NewRequest("GET", shortURL, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 mcp-e2e")
	req.Header.Set("X-Forwarded-For", "42.108.28.82")
	return lo.Must(tests.MainApp.Test(req))
}

func TestMcp_Auth(t *testing.T) {
	list := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/list"}
	metadataURL := config.AdminBaseUrl + "/.well-known/oauth-protected-resource/mcp"

	pro := mcpSharedAccount(t, "pro")
	user, token := pro.user, pro.token

	for name, bearer := range map[string]string{
		"no token":        "",
		"garbage token":   "not-a-token",
		"REST login JWT":  *user.Token,
		"OAuth client id": oauthRegisterClient(t),
	} {
		resp := mcpPost("POST", bearer, list)
		assert.Equal(t, 401, resp.StatusCode, name)
		assert.Contains(t, resp.Header.Get("WWW-Authenticate"), `resource_metadata="`+metadataURL+`"`, name)
	}

	assert.Equal(t, 200, mcpPost("POST", token, list).StatusCode)

	// other HTTP methods are answered (not served), without a panic
	for _, method := range []string{"GET", "DELETE", "PUT"} {
		status := mcpPost(method, token, list).StatusCode
		assert.GreaterOrEqual(t, status, 400, method)
		assert.Less(t, status, 500, method)
	}

	// the token of a deleted user stops working
	gone := tests.TestUtil_CreateUser(t, "mcp-auth-gone@test.com", "password123")
	goneToken := mcpOAuthToken(t, "mcp-auth-gone@test.com", "password123")
	assert.Equal(t, 200, mcpPost("POST", goneToken, list).StatusCode)
	require.NoError(t, db.GetAppDB().Delete(&models.User{}, gone.ID).Error)
	assert.Equal(t, 401, mcpPost("POST", goneToken, list).StatusCode)
}

func TestMcp_ToolsList(t *testing.T) {
	token := mcpSharedAccount(t, "pro").token

	var res struct {
		Tools []struct {
			Name         string         `json:"name"`
			Description  string         `json:"description"`
			InputSchema  map[string]any `json:"inputSchema"`
			OutputSchema map[string]any `json:"outputSchema"`
			Annotations  map[string]any `json:"annotations"`
		} `json:"tools"`
	}
	require.NoError(t, json.Unmarshal(mcpRPC(t, token, "tools/list", map[string]any{}), &res))

	byName := map[string]int{}
	for i, tool := range res.Tools {
		byName[tool.Name] = i
		assert.NotEmpty(t, tool.Description, tool.Name)
		assert.Equal(t, "object", tool.InputSchema["type"], tool.Name)
		assert.Equal(t, "object", tool.OutputSchema["type"], tool.Name)
	}
	require.Len(t, res.Tools, 6)
	assert.ElementsMatch(t, []string{"list_urls", "get_url", "create_url", "update_url", "list_groups", "create_group"}, lo.Keys(byName))

	required := func(name string) []any {
		r, _ := res.Tools[byName[name]].InputSchema["required"].([]any)
		return r
	}
	props := func(name string) map[string]any {
		p, _ := res.Tools[byName[name]].InputSchema["properties"].(map[string]any)
		return p
	}
	assert.Empty(t, required("list_urls"))
	assert.ElementsMatch(t, []any{"group", "limit", "offset"}, lo.Keys(props("list_urls")), "list_urls properties")
	assert.Equal(t, []any{"long_url"}, required("create_url"))
	assert.ElementsMatch(t, []any{"long_url", "short_code", "group"}, lo.Keys(props("create_url")))
	assert.Equal(t, []any{"short_code"}, required("get_url"))
	assert.ElementsMatch(t, []any{"long_url", "short_code"}, required("update_url"))
	assert.ElementsMatch(t, []any{"long_url", "short_code", "group"}, lo.Keys(props("update_url")))
	assert.Equal(t, []any{"short_path"}, required("create_group"))
	assert.Empty(t, props("list_groups"))
	for _, optional := range []string{"limit", "offset", "group"} {
		assert.NotContains(t, required("list_urls"), optional)
	}
	assert.NotContains(t, required("create_url"), "short_code")

	// time fields are strings in the output schemas
	items := res.Tools[byName["list_urls"]].OutputSchema["properties"].(map[string]any)["urls"].(map[string]any)["items"].(map[string]any)
	assert.Equal(t, "string", items["properties"].(map[string]any)["created_at"].(map[string]any)["type"])
	assert.NotContains(t, res.Tools[byName["get_url"]].OutputSchema["required"], "last_hit_at")

	// annotations
	ann := func(name string) map[string]any { return res.Tools[byName[name]].Annotations }
	for _, name := range []string{"list_urls", "get_url", "list_groups"} {
		assert.Equal(t, true, ann(name)["readOnlyHint"], name)
	}
	for _, name := range []string{"create_url", "create_group"} {
		assert.Equal(t, false, ann(name)["destructiveHint"], name)
		assert.NotEqual(t, true, ann(name)["idempotentHint"], name)
	}
	assert.Equal(t, true, ann("update_url")["idempotentHint"])
	assert.Equal(t, true, ann("update_url")["destructiveHint"])

	// initialize carries the instructions
	var init struct {
		ServerInfo   map[string]any `json:"serverInfo"`
		Instructions string         `json:"instructions"`
	}
	require.NoError(t, json.Unmarshal(mcpRPC(t, token, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "e2e", "version": "1"},
	}), &init))
	assert.Equal(t, "onepixel", init.ServerInfo["name"])
	assert.Contains(t, init.Instructions, "pro or max")
}

func TestMcp_UrlTools(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)
	account := mcpSharedAccount(t, "max")
	user, token := account.user, account.token

	// create: random, and a chosen short code
	random := mcpCallOK[dtos.UrlResponse](t, token, "create_url", map[string]any{"long_url": "https://example.com/mcp-random"})
	assert.Len(t, random.ShortCode, 6)
	assert.Equal(t, user.ID, random.CreatorID)
	assert.Equal(t, "https://example.com/mcp-random", random.LongURL)
	assert.Equal(t, config.RedirUrlBase+random.ShortCode, random.ShortURL)
	assert.False(t, random.CreatedAt.IsZero())

	custom := mcpCallOK[dtos.UrlResponse](t, token, "create_url", map[string]any{"long_url": "https://example.com/mcp-custom", "short_code": "mcpe2e1"})
	assert.Equal(t, "mcpe2e1", custom.ShortCode)
	assert.Equal(t, config.RedirUrlBase+"mcpe2e1", custom.ShortURL)

	// get_url: no hits yet, then the redirect is counted
	details := mcpCallOK[dtos.UrlDetailsResponse](t, token, "get_url", map[string]any{"short_code": "mcpe2e1"})
	assert.Equal(t, int64(0), details.HitCount)
	assert.Nil(t, details.LastHitAt)
	assert.NotNil(t, details.TopCountries)
	assert.NotNil(t, details.TopReferers)

	for i := 0; i < 2; i++ {
		redirect := hitRedirect(t, custom.ShortURL)
		assert.Equal(t, 302, redirect.StatusCode)
		assert.Equal(t, "https://example.com/mcp-custom", redirect.Header.Get("Location"))
	}
	assert.Eventually(t, func() bool {
		d, ok := mcpGetUrlDetails(token, map[string]any{"short_code": "mcpe2e1"})
		return ok && d.HitCount == 2
	}, 3*time.Second, 100*time.Millisecond)
	details = mcpCallOK[dtos.UrlDetailsResponse](t, token, "get_url", map[string]any{"short_code": "mcpe2e1"})
	assert.Equal(t, int64(2), details.HitsLast24h)
	require.NotNil(t, details.LastHitAt)
	assert.WithinDuration(t, time.Now(), *details.LastHitAt, time.Minute)

	// list_urls: all, paged
	all := mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{})
	assert.Equal(t, int64(2), all.Total)
	assert.Equal(t, 50, all.Limit)
	assert.Equal(t, 0, all.Offset)
	require.Len(t, all.Urls, 2)
	assert.Equal(t, []string{random.ShortCode, "mcpe2e1"}, lo.Map(all.Urls, func(u dtos.UrlResponse, _ int) string { return u.ShortCode }))
	page := mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{"limit": 1, "offset": 1})
	assert.Equal(t, int64(2), page.Total)
	require.Len(t, page.Urls, 1)
	assert.Equal(t, "mcpe2e1", page.Urls[0].ShortCode)
	assert.Equal(t, 1, page.Limit)
	assert.Equal(t, 1, page.Offset)
	assert.Equal(t, 200, mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{"limit": 100000}).Limit)
	empty := mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{"offset": 50})
	assert.NotNil(t, empty.Urls)
	assert.Empty(t, empty.Urls)

	// update_url: only the destination changes, and the redirect follows
	updated := mcpCallOK[dtos.UrlResponse](t, token, "update_url", map[string]any{"short_code": "mcpe2e1", "long_url": "https://example.com/mcp-updated"})
	assert.Equal(t, "https://example.com/mcp-updated", updated.LongURL)
	assert.Equal(t, "mcpe2e1", updated.ShortCode)
	assert.Equal(t, "https://example.com/mcp-updated", hitRedirect(t, custom.ShortURL).Header.Get("Location"))
}

func TestMcp_Groups(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)
	account := mcpSharedAccount(t, "pro")
	user, token := account.user, account.token

	none := mcpCallOK[dtos.UrlGroupListResponse](t, token, "list_groups", map[string]any{})
	assert.NotNil(t, none.Groups)
	assert.Empty(t, none.Groups)

	group := mcpCallOK[dtos.UrlGroupResponse](t, token, "create_group", map[string]any{"short_path": "mcpgrp"})
	assert.Equal(t, "mcpgrp", group.ShortPath)
	assert.Equal(t, user.ID, group.CreatorID)
	groups := mcpCallOK[dtos.UrlGroupListResponse](t, token, "list_groups", map[string]any{})
	assert.Equal(t, []dtos.UrlGroupResponse{group}, groups.Groups)

	// a link in the group, next to one in the default group
	grouped := mcpCallOK[dtos.UrlResponse](t, token, "create_url", map[string]any{"long_url": "https://example.com/g1", "short_code": "mcpg001", "group": "mcpgrp"})
	assert.Equal(t, "mcpgrp", grouped.Group)
	assert.Equal(t, config.RedirUrlBase+"mcpgrp/mcpg001", grouped.ShortURL)
	randomInGroup := mcpCallOK[dtos.UrlResponse](t, token, "create_url", map[string]any{"long_url": "https://example.com/g2", "group": "mcpgrp"})
	assert.Equal(t, "mcpgrp", randomInGroup.Group)
	mcpCallOK[dtos.UrlResponse](t, token, "create_url", map[string]any{"long_url": "https://example.com/plain"})

	filtered := mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{"group": "mcpgrp"})
	assert.Equal(t, int64(2), filtered.Total)
	for _, u := range filtered.Urls {
		assert.Equal(t, "mcpgrp", u.Group)
	}
	assert.Equal(t, int64(3), mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{}).Total)

	// get and update a grouped link, and hit it
	assert.Equal(t, 302, hitRedirect(t, grouped.ShortURL).StatusCode)
	assert.Eventually(t, func() bool {
		d, ok := mcpGetUrlDetails(token, map[string]any{"group": "mcpgrp", "short_code": "mcpg001"})
		return ok && d.HitCount == 1 && d.Group == "mcpgrp"
	}, 3*time.Second, 100*time.Millisecond)
	mcpCallOK[dtos.UrlResponse](t, token, "update_url", map[string]any{"group": "mcpgrp", "short_code": "mcpg001", "long_url": "https://example.com/g1-new"})
	assert.Equal(t, "https://example.com/g1-new", hitRedirect(t, grouped.ShortURL).Header.Get("Location"))

	// pro accounts have a single group
	res := mcpCallTool(t, token, "create_group", map[string]any{"short_path": "mcpgr2"})
	assert.True(t, res.IsError)
	assert.Contains(t, res.text(), "402: ")
}

func TestMcp_Errors(t *testing.T) {
	t.Cleanup(tests.TestUtil_FlushEventsDb)
	owner := mcpSharedAccount(t, "max2").token
	other := mcpSharedAccount(t, "max").token
	free := mcpSharedAccount(t, "free").token

	mcpCallOK[dtos.UrlResponse](t, owner, "create_url", map[string]any{"long_url": "https://example.com/err", "short_code": "mcperr1"})

	for name, tc := range map[string]struct {
		token string
		tool  string
		args  map[string]any
		want  string
	}{
		"free tier cannot create groups": {free, "create_group", map[string]any{"short_path": "mcpfree"}, "402: "},
		"free tier cannot create urls":   {free, "create_url", map[string]any{"long_url": "https://example.com"}, "402: "},
		"update someone else's url":      {other, "update_url", map[string]any{"short_code": "mcperr1", "long_url": "https://example.com/evil"}, "403: URL does not belong to the user"},
		"get someone else's url":         {other, "get_url", map[string]any{"short_code": "mcperr1"}, "403: URL does not belong to the user"},
		"unknown short code":             {owner, "get_url", map[string]any{"short_code": "nosuchcode"}, "404: URL not found"},
		"update unknown short code":      {owner, "update_url", map[string]any{"short_code": "nosuchcode", "long_url": "https://example.com"}, "404: URL not found"},
		"unknown group":                  {owner, "get_url", map[string]any{"group": "nosuchgrp", "short_code": "mcperr1"}, "404: URL group not found"},
		"empty long_url":                 {owner, "create_url", map[string]any{"long_url": ""}, "422: long_url is required"},
		"empty long_url on update":       {owner, "update_url", map[string]any{"short_code": "mcperr1", "long_url": ""}, "422: long_url is required"},
		"invalid short code":             {owner, "create_url", map[string]any{"long_url": "https://example.com", "short_code": "no spaces!"}, "422: invalid shortcode"},
		"duplicate short code":           {owner, "create_url", map[string]any{"long_url": "https://example.com", "short_code": "mcperr1"}, "409: URL already exists"},
		"invalid group name":             {owner, "create_group", map[string]any{"short_path": "0abc"}, "422: invalid group"},
		"group of someone else":          {other, "create_url", map[string]any{"long_url": "https://example.com", "group": "mcpgrp3"}, "404: URL group not found"},
	} {
		res := mcpCallTool(t, tc.token, tc.tool, tc.args)
		assert.True(t, res.IsError, name)
		assert.True(t, strings.HasPrefix(res.text(), tc.want), "%s: %q", name, res.text())
	}

	// someone else's group
	mcpCallOK[dtos.UrlGroupResponse](t, owner, "create_group", map[string]any{"short_path": "mcperrg"})
	res := mcpCallTool(t, other, "create_url", map[string]any{"long_url": "https://example.com", "group": "mcperrg"})
	assert.True(t, res.IsError)
	assert.Contains(t, res.text(), "403: ")
	res = mcpCallTool(t, other, "list_urls", map[string]any{"group": "mcperrg"})
	assert.True(t, res.IsError)
	assert.Contains(t, res.text(), "403: ")

	// the failed update did not change the destination
	assert.Equal(t, "https://example.com/err", mcpCallOK[dtos.UrlDetailsResponse](t, owner, "get_url", map[string]any{"short_code": "mcperr1"}).LongURL)
}

func TestMcp_UserIsolation(t *testing.T) {
	a := mcpSharedAccount(t, "max3").token
	b := mcpSharedAccount(t, "max2").token

	mcpCallOK[dtos.UrlResponse](t, a, "create_url", map[string]any{"long_url": "https://example.com/iso-a", "short_code": "mcpiso1"})
	mcpCallOK[dtos.UrlResponse](t, b, "create_url", map[string]any{"long_url": "https://example.com/iso-b", "short_code": "mcpiso2"})

	codes := func(token string) []string {
		list := mcpCallOK[dtos.UrlListResponse](t, token, "list_urls", map[string]any{})
		return lo.Map(list.Urls, func(u dtos.UrlResponse, _ int) string { return u.ShortCode })
	}
	assert.Equal(t, []string{"mcpiso1"}, codes(a))
	assert.Contains(t, codes(b), "mcpiso2")
	assert.NotContains(t, codes(b), "mcpiso1")
}

func TestMcp_AccountResource(t *testing.T) {
	pro := mcpSharedAccount(t, "pro")
	user, token := pro.user, pro.token

	var list struct {
		Resources []struct {
			URI      string `json:"uri"`
			MIMEType string `json:"mimeType"`
		} `json:"resources"`
	}
	require.NoError(t, json.Unmarshal(mcpRPC(t, token, "resources/list", map[string]any{}), &list))
	require.Len(t, list.Resources, 1)
	assert.Equal(t, "onepixel://account", list.Resources[0].URI)
	assert.Equal(t, "application/json", list.Resources[0].MIMEType)

	var read struct {
		Contents []struct {
			URI      string `json:"uri"`
			MIMEType string `json:"mimeType"`
			Text     string `json:"text"`
		} `json:"contents"`
	}
	require.NoError(t, json.Unmarshal(mcpRPC(t, token, "resources/read", map[string]any{"uri": "onepixel://account"}), &read))
	require.Len(t, read.Contents, 1)
	assert.Equal(t, "application/json", read.Contents[0].MIMEType)

	var account map[string]any
	require.NoError(t, json.Unmarshal([]byte(read.Contents[0].Text), &account))
	assert.EqualValues(t, user.ID, account["id"])
	assert.Equal(t, "mcp-shared-pro@test.com", account["email"])
	assert.Equal(t, "pro", account["tier"])
	assert.Equal(t, true, account["can_create_urls"])
	assert.Equal(t, true, account["can_use_groups"])
	assert.Contains(t, account, "limits")
	// nothing secret in it
	assert.Nil(t, account["token"])
	assert.NotContains(t, read.Contents[0].Text, "password")
}
