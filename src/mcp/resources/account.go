// Package resources registers the MCP resources.
package resources

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"onepixel_backend/src/controllers"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/mcp/internal/toolkit"
)

// AccountURI is the URI of the account resource.
const AccountURI = "onepixel://account"

// RegisterAccount adds the account resource: the signed-in user's tier, limits and capabilities.
func RegisterAccount(s *sdk.Server, users *controllers.UsersController) {
	s.AddResource(&sdk.Resource{
		URI:      AccountURI,
		Name:     "account",
		Title:    "Your onepixel account",
		MIMEType: "application/json",
		Description: "Your account tier, subscription state, limits, and whether you can currently create links " +
			"(can_create_urls) and use URL groups (can_use_groups). Read it to understand 402 errors.",
	}, func(ctx context.Context, req *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, err
		}
		user, err := users.FindUserByID(userID)
		if err != nil {
			return nil, toolkit.ToolError(err)
		}
		text, err := json.Marshal(dtos.CreateUserResponseFromUser(user, nil))
		if err != nil {
			return nil, err
		}
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: AccountURI, MIMEType: "application/json", Text: string(text)}}}, nil
	})
}
