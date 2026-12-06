// Package mcp mounts the MCP server on the admin app.
package mcp

import (
	"net/http"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"onepixel_backend/src/config"
	mcpserver "onepixel_backend/src/mcp"
)

// McpRoute returns the handler of the /mcp endpoint: stateless streamable HTTP, behind OAuth bearer
// token authentication. Unauthenticated requests get a 401 pointing at the protected resource metadata.
func McpRoute() fiber.Handler {
	deps := mcpserver.NewDeps()
	server := mcpserver.NewServer(deps)
	streamable := sdk.NewStreamableHTTPHandler(
		func(*http.Request) *sdk.Server { return server },
		&sdk.StreamableHTTPOptions{Stateless: true, JSONResponse: true},
	)
	protected := auth.RequireBearerToken(mcpserver.NewTokenVerifier(deps.Users), &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: config.AdminBaseUrl + "/.well-known/oauth-protected-resource/mcp",
	})(streamable)
	return adaptor.HTTPHandler(protected)
}
