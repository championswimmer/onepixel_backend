package e2e

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"onepixel_backend/src/config"
	"onepixel_backend/src/security"
	"onepixel_backend/tests"
	"strings"
	"testing"

	"github.com/samber/lo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	oauthRedirectURI = "http://127.0.0.1:8123/callback"
	oauthVerifier    = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

func oauthChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func oauthJSON(t *testing.T, resp *http.Response) map[string]interface{} {
	t.Helper()
	var out map[string]interface{}
	require.NoError(t, json.Unmarshal(lo.Must(io.ReadAll(resp.Body)), &out))
	return out
}

func oauthRegister(t *testing.T, body string) (*http.Response, map[string]interface{}) {
	t.Helper()
	req := httptest.NewRequest("POST", "/oauth/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp := lo.Must(tests.App.Test(req))
	return resp, oauthJSON(t, resp)
}

func oauthRegisterClient(t *testing.T) string {
	t.Helper()
	return oauthRegisterNamedClient(t, "Test <b>Client</b>")
}

// client ids are deterministic per second for the same metadata, so tests that
// need two distinct clients use different names
func oauthRegisterNamedClient(t *testing.T, name string) string {
	t.Helper()
	resp, body := oauthRegister(t, `{"client_name":"`+name+`","redirect_uris":["`+oauthRedirectURI+`"]}`)
	require.Equal(t, 201, resp.StatusCode)
	return body["client_id"].(string)
}

func oauthAuthorizeQuery(clientID, redirectURI, state, challenge string) url.Values {
	return url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"resource":              {config.McpResourceUrl},
	}
}

func oauthForm(method, path string, form url.Values) *http.Response {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return lo.Must(tests.App.Test(req))
}

// oauthAuthorizePost submits the sign-in form for an authorize request
func oauthAuthorizePost(q url.Values, email, password string) *http.Response {
	form := url.Values{}
	for k, v := range q {
		form[k] = v
	}
	form.Set("email", email)
	form.Set("password", password)
	return oauthForm("POST", "/oauth/authorize", form)
}

func oauthTokenForm(clientID, code string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {code},
		"redirect_uri":  {oauthRedirectURI},
		"code_verifier": {oauthVerifier},
	}
}

// oauthLogin runs register-less authorize POST and returns the code
func oauthGetCode(t *testing.T, clientID, email, password string) string {
	t.Helper()
	q := oauthAuthorizeQuery(clientID, oauthRedirectURI, "st4te", oauthChallenge(oauthVerifier))
	resp := oauthAuthorizePost(q, email, password)
	require.Equal(t, 302, resp.StatusCode)
	loc := lo.Must(url.Parse(resp.Header.Get("Location")))
	assert.Equal(t, "st4te", loc.Query().Get("state"))
	code := loc.Query().Get("code")
	require.NotEmpty(t, code)
	return code
}

func TestOAuth_Metadata(t *testing.T) {
	for _, path := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp"} {
		resp := lo.Must(tests.App.Test(httptest.NewRequest("GET", path, nil)))
		assert.Equal(t, 200, resp.StatusCode)
		assert.Equal(t, "*", resp.Header.Get("Access-Control-Allow-Origin"))
		body := oauthJSON(t, resp)
		assert.Equal(t, config.McpResourceUrl, body["resource"])
		assert.Equal(t, []interface{}{config.AdminBaseUrl}, body["authorization_servers"])
		assert.Equal(t, []interface{}{"header"}, body["bearer_methods_supported"])
	}

	resp := lo.Must(tests.App.Test(httptest.NewRequest("GET", "/.well-known/oauth-authorization-server", nil)))
	assert.Equal(t, 200, resp.StatusCode)
	assert.Equal(t, "*", resp.Header.Get("Access-Control-Allow-Origin"))
	body := oauthJSON(t, resp)
	assert.Equal(t, config.AdminBaseUrl, body["issuer"])
	assert.Equal(t, config.AdminBaseUrl+"/oauth/authorize", body["authorization_endpoint"])
	assert.Equal(t, config.AdminBaseUrl+"/oauth/token", body["token_endpoint"])
	assert.Equal(t, config.AdminBaseUrl+"/oauth/register", body["registration_endpoint"])
	assert.Equal(t, []interface{}{"code"}, body["response_types_supported"])
	assert.Equal(t, []interface{}{"authorization_code", "refresh_token"}, body["grant_types_supported"])
	assert.Equal(t, []interface{}{"S256"}, body["code_challenge_methods_supported"])
	assert.Equal(t, []interface{}{"none"}, body["token_endpoint_auth_methods_supported"])

	// CORS is only for the metadata documents
	preflight := lo.Must(tests.App.Test(httptest.NewRequest("OPTIONS", "/.well-known/oauth-authorization-server", nil)))
	assert.Equal(t, 204, preflight.StatusCode)
	reg, _ := oauthRegister(t, `{"redirect_uris":["`+oauthRedirectURI+`"]}`)
	assert.Empty(t, reg.Header.Get("Access-Control-Allow-Origin"))
}

func TestOAuth_Register(t *testing.T) {
	resp, body := oauthRegister(t, `{"client_name":"Claude","redirect_uris":["https://example.com/cb","http://localhost:9/cb","http://[::1]:9/cb","cursor://anysphere.cursor-mcp/oauth/callback"]}`)
	assert.Equal(t, 201, resp.StatusCode)
	assert.Equal(t, "Claude", body["client_name"])
	assert.Equal(t, "none", body["token_endpoint_auth_method"])
	assert.Equal(t, []interface{}{"authorization_code", "refresh_token"}, body["grant_types"])
	assert.Equal(t, []interface{}{"code"}, body["response_types"])
	assert.Len(t, body["redirect_uris"], 4)
	_, err := security.ParseOAuthClientID(body["client_id"].(string))
	assert.NoError(t, err)

	// missing name gets a default
	_, body = oauthRegister(t, `{"redirect_uris":["https://example.com/cb"]}`)
	assert.Equal(t, "Unnamed application", body["client_name"])

	for _, uri := range []string{
		"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "vbscript:x",
		"http://example.com/cb", "https://example.com/cb#frag", "https:///cb", "not a uri", "https://u:p@example.com/cb",
		"https://example.com/" + strings.Repeat("a", 600),
	} {
		resp, body := oauthRegister(t, `{"redirect_uris":[`+string(lo.Must(json.Marshal(uri)))+`]}`)
		assert.Equal(t, 400, resp.StatusCode, uri)
		assert.Equal(t, "invalid_redirect_uri", body["error"], uri)
	}

	resp, body = oauthRegister(t, `{}`)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_redirect_uri", body["error"])

	resp, body = oauthRegister(t, `not json`)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_client_metadata", body["error"])

	resp, body = oauthRegister(t, `{"redirect_uris":["https://example.com/cb"],"token_endpoint_auth_method":"client_secret_basic"}`)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_client_metadata", body["error"])
}

func TestOAuth_FullFlow(t *testing.T) {
	user := tests.TestUtil_CreateUser(t, "oauth-flow@test.com", "password123")
	clientID := oauthRegisterClient(t)
	challenge := oauthChallenge(oauthVerifier)

	// GET /oauth/authorize renders the consent page
	q := oauthAuthorizeQuery(clientID, oauthRedirectURI, "st4te", challenge)
	resp := lo.Must(tests.App.Test(httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil)))
	assert.Equal(t, 200, resp.StatusCode)
	assert.Contains(t, resp.Header.Get("Content-Type"), "text/html")
	assert.Contains(t, resp.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'")
	assert.Equal(t, "DENY", resp.Header.Get("X-Frame-Options"))
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
	page := string(lo.Must(io.ReadAll(resp.Body)))
	assert.Contains(t, page, "wants to access your onepixel links")
	assert.Contains(t, page, "Test &lt;b&gt;Client&lt;/b&gt;") // escaped
	assert.NotContains(t, page, "<b>Client</b>")
	assert.Contains(t, page, "http://127.0.0.1:8123")
	assert.Contains(t, page, `name="code_challenge" value="`+challenge+`"`)

	// POST /oauth/authorize -> code
	code := oauthGetCode(t, clientID, "oauth-flow@test.com", "password123")

	// POST /oauth/token
	tokenResp := oauthForm("POST", "/oauth/token", oauthTokenForm(clientID, code))
	assert.Equal(t, 200, tokenResp.StatusCode)
	assert.Equal(t, "no-store", tokenResp.Header.Get("Cache-Control"))
	assert.Equal(t, "no-cache", tokenResp.Header.Get("Pragma"))
	tokens := oauthJSON(t, tokenResp)
	assert.Equal(t, "Bearer", tokens["token_type"])
	assert.EqualValues(t, 3600, tokens["expires_in"])
	access := tokens["access_token"].(string)
	refresh := tokens["refresh_token"].(string)
	userID, _, err := security.VerifyMcpAccessToken(access)
	require.NoError(t, err)
	assert.Equal(t, user.ID, userID)

	// code replay is rejected
	replay := oauthForm("POST", "/oauth/token", oauthTokenForm(clientID, code))
	assert.Equal(t, 400, replay.StatusCode)
	assert.Equal(t, "invalid_grant", oauthJSON(t, replay)["error"])

	// the OAuth access token is not a REST token
	meReq := httptest.NewRequest("GET", "/api/v1/users/me", nil)
	meReq.Header.Set("Authorization", "Bearer "+access)
	assert.Equal(t, 401, lo.Must(tests.App.Test(meReq)).StatusCode)

	// refresh
	refreshResp := oauthForm("POST", "/oauth/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {refresh},
	})
	assert.Equal(t, 200, refreshResp.StatusCode)
	refreshed := oauthJSON(t, refreshResp)
	_, _, err = security.VerifyMcpAccessToken(refreshed["access_token"].(string))
	assert.NoError(t, err)
	assert.NotEmpty(t, refreshed["refresh_token"])

	// refresh with another client, or with an access token, fails
	otherClient := oauthRegisterNamedClient(t, "Other")
	bad := oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {otherClient}, "refresh_token": {refresh}})
	assert.Equal(t, 400, bad.StatusCode)
	assert.Equal(t, "invalid_grant", oauthJSON(t, bad)["error"])
	bad = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {access}})
	assert.Equal(t, "invalid_grant", oauthJSON(t, bad)["error"])
}

func TestOAuth_AuthorizeErrors(t *testing.T) {
	tests.TestUtil_CreateUser(t, "oauth-errors@test.com", "password123")
	clientID := oauthRegisterClient(t)
	challenge := oauthChallenge(oauthVerifier)
	get := func(q url.Values) *http.Response {
		return lo.Must(tests.App.Test(httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil)))
	}

	// untrusted client or redirect_uri: error page, never a redirect
	q := oauthAuthorizeQuery(clientID, "http://127.0.0.1:8123/evil", "s", challenge)
	resp := get(q)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Location"))
	q = oauthAuthorizeQuery("bogus", oauthRedirectURI, "s", challenge)
	resp = get(q)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Location"))
	resp = oauthAuthorizePost(oauthAuthorizeQuery(clientID, oauthRedirectURI+"/x", "s", challenge), "oauth-errors@test.com", "password123")
	assert.Equal(t, 400, resp.StatusCode)
	assert.Empty(t, resp.Header.Get("Location"))

	// other errors redirect to the client with error and state
	cases := map[string]func(url.Values){
		"unsupported_response_type": func(q url.Values) { q.Set("response_type", "token") },
		"invalid_request":           func(q url.Values) { q.Del("code_challenge") },
		"invalid_target":            func(q url.Values) { q.Set("resource", "https://evil.example/mcp") },
	}
	for wantErr, mutate := range cases {
		q := oauthAuthorizeQuery(clientID, oauthRedirectURI, "xyz", challenge)
		mutate(q)
		resp := get(q)
		assert.Equal(t, 302, resp.StatusCode, wantErr)
		loc := lo.Must(url.Parse(resp.Header.Get("Location")))
		assert.Equal(t, wantErr, loc.Query().Get("error"))
		assert.Equal(t, "xyz", loc.Query().Get("state"))
		assert.Equal(t, "127.0.0.1:8123", loc.Host)
	}
	q = oauthAuthorizeQuery(clientID, oauthRedirectURI, "xyz", challenge)
	q.Set("code_challenge_method", "plain")
	resp = get(q)
	assert.Equal(t, 302, resp.StatusCode)
	assert.Equal(t, "invalid_request", lo.Must(url.Parse(resp.Header.Get("Location"))).Query().Get("error"))

	// a trailing slash and upper-case host on resource are normalised
	q = oauthAuthorizeQuery(clientID, oauthRedirectURI, "xyz", challenge)
	q.Set("resource", strings.ToUpper(config.AdminBaseUrl[:7])+config.McpResourceUrl[7:]+"/")
	assert.Equal(t, 200, get(q).StatusCode)
	// no resource at all defaults to the MCP resource
	q.Del("resource")
	assert.Equal(t, 200, get(q).StatusCode)

	// wrong password: generic error page, no redirect, no leak of account existence
	wrongPass := oauthAuthorizePost(oauthAuthorizeQuery(clientID, oauthRedirectURI, "s", challenge), "oauth-errors@test.com", "wrong-password")
	assert.Equal(t, 401, wrongPass.StatusCode)
	assert.Empty(t, wrongPass.Header.Get("Location"))
	wrongPassBody := string(lo.Must(io.ReadAll(wrongPass.Body)))
	assert.Contains(t, wrongPassBody, "Incorrect email or password.")
	noUser := oauthAuthorizePost(oauthAuthorizeQuery(clientID, oauthRedirectURI, "s", challenge), "nobody-here@test.com", "wrong-password")
	assert.Equal(t, 401, noUser.StatusCode)
	assert.Contains(t, string(lo.Must(io.ReadAll(noUser.Body))), "Incorrect email or password.")
}

func TestOAuth_TokenErrors(t *testing.T) {
	tests.TestUtil_CreateUser(t, "oauth-token@test.com", "password123")
	clientID := oauthRegisterClient(t)

	// bad PKCE verifier: the code is rejected, and the legit exchange still works afterwards
	code := oauthGetCode(t, clientID, "oauth-token@test.com", "password123")
	form := oauthTokenForm(clientID, code)
	form.Set("code_verifier", strings.Repeat("a", 43))
	resp := oauthForm("POST", "/oauth/token", form)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_grant", oauthJSON(t, resp)["error"])

	// redirect_uri mismatch
	form = oauthTokenForm(clientID, code)
	form.Set("redirect_uri", "http://127.0.0.1:8123/other")
	resp = oauthForm("POST", "/oauth/token", form)
	assert.Equal(t, "invalid_grant", oauthJSON(t, resp)["error"])

	// another client cannot redeem the code
	resp = oauthForm("POST", "/oauth/token", oauthTokenForm(oauthRegisterNamedClient(t, "Other"), code))
	assert.Equal(t, "invalid_grant", oauthJSON(t, resp)["error"])

	resp = oauthForm("POST", "/oauth/token", oauthTokenForm(clientID, code))
	assert.Equal(t, 200, resp.StatusCode)

	// request errors
	resp = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"password"}, "client_id": {clientID}})
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "unsupported_grant_type", oauthJSON(t, resp)["error"])
	resp = oauthForm("POST", "/oauth/token", url.Values{"client_id": {clientID}})
	assert.Equal(t, "invalid_request", oauthJSON(t, resp)["error"])
	resp = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}})
	assert.Equal(t, "invalid_request", oauthJSON(t, resp)["error"])
	resp = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"authorization_code"}})
	assert.Equal(t, "invalid_request", oauthJSON(t, resp)["error"])
	resp = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {"bogus"}})
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_client", oauthJSON(t, resp)["error"])
	resp = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {"x.y.z"}, "resource": {"https://evil.example/mcp"}})
	assert.Equal(t, "invalid_target", oauthJSON(t, resp)["error"])
	assert.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
}

// A deleted/unknown user's tokens must not be issued
func TestOAuth_TokenForUnknownUser(t *testing.T) {
	clientID := oauthRegisterClient(t)
	code, err := security.CreateAuthCode(987654321, clientID, oauthRedirectURI, oauthChallenge(oauthVerifier), config.McpResourceUrl)
	require.NoError(t, err)
	resp := oauthForm("POST", "/oauth/token", oauthTokenForm(clientID, code))
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_grant", oauthJSON(t, resp)["error"])

	unknown, err := security.IssueMcpTokens(987654321, clientID, "")
	require.NoError(t, err)
	resp = oauthForm("POST", "/oauth/token", url.Values{"grant_type": {"refresh_token"}, "client_id": {clientID}, "refresh_token": {unknown.RefreshToken}})
	assert.Equal(t, "invalid_grant", oauthJSON(t, resp)["error"])
}

func TestOAuth_ClientIDAsRestBearerIsUnauthorized(t *testing.T) {
	clientID := oauthRegisterClient(t)
	for _, path := range []string{"/api/v1/users/me", "/api/v1/users/1"} {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("Authorization", "Bearer "+clientID)
		assert.NotPanics(t, func() {
			resp := lo.Must(tests.App.Test(req))
			assert.Equal(t, 401, resp.StatusCode)
		})
	}
}

// A client registered at the redirect URI size cap must still be usable in an
// authorize request URL, and larger registrations are refused.
func TestOAuth_LargeClientIDAuthorize(t *testing.T) {
	uris := make([]string, 5)
	for i := range uris {
		uris[i] = "https://example.com/" + strings.Repeat(string(rune('a'+i)), 180)
	}
	resp, body := oauthRegister(t, `{"client_name":"Big","redirect_uris":`+string(lo.Must(json.Marshal(uris)))+`}`)
	require.Equal(t, 201, resp.StatusCode)
	q := oauthAuthorizeQuery(body["client_id"].(string), uris[4], strings.Repeat("s", 200), oauthChallenge(oauthVerifier))
	getResp := lo.Must(tests.App.Test(httptest.NewRequest("GET", "/oauth/authorize?"+q.Encode(), nil)))
	assert.Equal(t, 200, getResp.StatusCode)

	tooBig := append(uris, uris...)
	resp, body = oauthRegister(t, `{"redirect_uris":`+string(lo.Must(json.Marshal(tooBig)))+`}`)
	assert.Equal(t, 400, resp.StatusCode)
	assert.Equal(t, "invalid_redirect_uri", body["error"])
}
