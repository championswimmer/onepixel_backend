package tools

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"onepixel_backend/src/controllers"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/mcp/internal/toolkit"
	"onepixel_backend/src/server/validators"
)

// CreateGroupInput is the input of create_group. The group is always owned by the signed-in user.
type CreateGroupInput struct {
	ShortPath string `json:"short_path" jsonschema:"Name of the new URL group, up to 10 characters from 0-9 A-Z a-z - _, not starting with 0. It becomes the path prefix of its short links"`
}

// RegisterGroupTools adds list_groups and create_group to the server.
func RegisterGroupTools(s *sdk.Server, urls *controllers.UrlsController) {
	sdk.AddTool(s, &sdk.Tool{
		Name:        "list_groups",
		Title:       "List URL groups",
		Description: "List the URL groups you own. A group is a named prefix for short links, for example 1px.li/mygroup/code.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest, _ struct{}) (*sdk.CallToolResult, dtos.UrlGroupListResponse, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, dtos.UrlGroupListResponse{}, err
		}
		groups, err := urls.GetUrlGroupsByCreator(userID)
		if err != nil {
			return nil, dtos.UrlGroupListResponse{}, toolkit.ToolError(err)
		}
		return nil, dtos.CreateUrlGroupListResponse(groups), nil
	})

	sdk.AddTool(s, &sdk.Tool{
		Name:  "create_group",
		Title: "Create a URL group",
		Description: "Create a URL group that you own. Links can then be created inside it with create_url. " +
			"Names must be at least 5 characters on pro accounts (3 on max) and pro accounts can have 1 group, max accounts 10. " +
			"Errors: 422 for an invalid or too short name, 409 when the name is taken, " +
			"402 when the account is read-only, its tier does not include groups (pro or max needed) or its group limit is reached.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest, in CreateGroupInput) (*sdk.CallToolResult, dtos.UrlGroupResponse, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, dtos.UrlGroupResponse{}, err
		}
		if err := toolkit.Check(validators.ValidateCreateUrlGroupRequest(in.ShortPath)); err != nil {
			return nil, dtos.UrlGroupResponse{}, err
		}
		group, err := urls.CreateUrlGroup(in.ShortPath, userID)
		if err != nil {
			return nil, dtos.UrlGroupResponse{}, toolkit.ToolError(err)
		}
		return nil, dtos.CreateUrlGroupResponse(group), nil
	})
}
