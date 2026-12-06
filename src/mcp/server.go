// Package mcp is the Model Context Protocol server of onepixel. Its tools and resources are thin
// adapters over the same validators, controllers and DTOs as the HTTP API, and hold no logic of their own.
package mcp

import (
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"onepixel_backend/src/mcp/resources"
	"onepixel_backend/src/mcp/tools"
)

const serverVersion = "1.0.0"

const instructions = `onepixel (1px.li) is a URL shortener. These tools manage the short links of the signed-in user.

- Tools: list_urls, get_url (with hit statistics), create_url, update_url, list_groups, create_group. The resource onepixel://account shows the account tier, limits and whether it can create links.
- A short link is identified by its short code and, optionally, a group. Short codes and group names use only the characters 0-9 A-Z a-z - _ and are at most 10 characters long. Group names cannot start with 0 and must be at least 5 characters on pro accounts (3 on max). Omit the group for the default group.
- Leave short_code out of create_url to get a random 6 character code.
- URL groups (and so links inside a group) need a pro or max account. Free and trial accounts get a 402 error. 402 also means a read-only account or that a link limit was reached, so check the account resource before retrying.
- update_url only changes the destination (long_url) of an existing link. The short code and the group cannot be changed. Browsers may cache redirects, so people who already visited a link might keep going to the old destination for a while.
- Errors come back as a tool error whose text starts with an HTTP-style status, for example "404: URL not found".`

// NewServer creates the MCP server with all tools and resources registered.
func NewServer(deps *Deps) *sdk.Server {
	server := sdk.NewServer(
		&sdk.Implementation{Name: "onepixel", Title: "onepixel URL shortener", Version: serverVersion},
		&sdk.ServerOptions{Instructions: instructions},
	)
	tools.RegisterUrlTools(server, deps.Urls)
	tools.RegisterGroupTools(server, deps.Urls)
	resources.RegisterAccount(server, deps.Users)
	return server
}
