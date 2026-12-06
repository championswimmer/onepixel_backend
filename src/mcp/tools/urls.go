// Package tools registers the MCP tools. Each tool is a thin adapter: decode the input (done by
// the SDK), run the shared validator, make one controller call and convert the result with a
// shared DTO converter. Business rules live in the controllers.
package tools

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"onepixel_backend/src/controllers"
	"onepixel_backend/src/dtos"
	"onepixel_backend/src/mcp/internal/toolkit"
	"onepixel_backend/src/server/validators"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// ListUrlsInput is the input of list_urls.
type ListUrlsInput struct {
	Group  string `json:"group,omitempty" jsonschema:"Only list links in this URL group. Omit to list links of all groups"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Maximum number of links to return, default 50, at most 200"`
	Offset int    `json:"offset,omitempty" jsonschema:"Number of links to skip, for paging"`
}

// CreateUrlInput is the input of create_url.
type CreateUrlInput struct {
	LongURL   string `json:"long_url" jsonschema:"The destination URL that the short link redirects to"`
	ShortCode string `json:"short_code,omitempty" jsonschema:"The wanted short code, up to 10 characters from 0-9 A-Z a-z - _. Omit to get a random code"`
	Group     string `json:"group,omitempty" jsonschema:"Name of a URL group you own to create the link in. Needs a pro or max account. Omit for the default group"`
}

// UpdateUrlInput is the input of update_url: the link to change and its new destination.
type UpdateUrlInput struct {
	dtos.UrlRef
	dtos.UpdateUrlRequest
}

// clampListLimit applies the default and the maximum page size of list_urls.
func clampListLimit(limit int) int {
	switch {
	case limit <= 0:
		return defaultListLimit
	case limit > maxListLimit:
		return maxListLimit
	}
	return limit
}

// RegisterUrlTools adds list_urls, get_url, create_url and update_url to the server.
func RegisterUrlTools(s *sdk.Server, urls *controllers.UrlsController) {
	sdk.AddTool(s, &sdk.Tool{
		Name:  "list_urls",
		Title: "List short links",
		Description: "List the short links you created, oldest first, with their total count. " +
			"Use limit and offset to page through them and group to only see one URL group. " +
			"Errors: 404 or 403 when the group does not exist or is not yours.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest, in ListUrlsInput) (*sdk.CallToolResult, dtos.UrlListResponse, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, dtos.UrlListResponse{}, err
		}
		if err := toolkit.Check(validators.ValidateOptionalGroup(in.Group)); err != nil {
			return nil, dtos.UrlListResponse{}, err
		}
		limit := clampListLimit(in.Limit)
		offset := max(in.Offset, 0)
		page, err := urls.ListUrls(&userID, controllers.ListUrlsOptions{Group: &in.Group, Limit: limit, Offset: offset})
		if err != nil {
			return nil, dtos.UrlListResponse{}, toolkit.ToolError(err)
		}
		return nil, dtos.CreateUrlListResponse(page.Urls, page.Total, limit, offset), nil
	})

	sdk.AddTool(s, &sdk.Tool{
		Name:  "get_url",
		Title: "Get a short link with statistics",
		Description: "Get one of your short links with its redirect statistics: total hits, hits in the last 24 hours, 7 days and 30 days, " +
			"the last visit time and the top countries and referers. Identify the link by short_code and, if it is in a group, group. " +
			"Errors: 404 when the link or group does not exist, 403 when it is not yours.",
		Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: ptr(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest, in dtos.UrlRef) (*sdk.CallToolResult, dtos.UrlDetailsResponse, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, dtos.UrlDetailsResponse{}, err
		}
		if err := toolkit.Check(validators.ValidateUrlRef(&in)); err != nil {
			return nil, dtos.UrlDetailsResponse{}, err
		}
		details, err := urls.GetOwnedUrlDetails(userID, in.Group, in.ShortCode)
		if err != nil {
			return nil, dtos.UrlDetailsResponse{}, toolkit.ToolError(err)
		}
		return nil, dtos.CreateUrlDetailsResponse(details.Url, details.Stats), nil
	})

	sdk.AddTool(s, &sdk.Tool{
		Name:  "create_url",
		Title: "Create a short link",
		Description: "Create a short link to long_url. Without short_code a random 6 character code is generated; with it you choose the code. " +
			"Give group to create the link inside one of your URL groups (pro or max accounts only). " +
			"Errors: 422 for invalid input, 409 when the short code is taken, 403 when the code is not allowed or the group is not yours, " +
			"404 when the group does not exist, 402 when the account is read-only, its tier lacks groups or a link limit is reached, 429 when links are created too fast.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: ptr(false), OpenWorldHint: ptr(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest, in CreateUrlInput) (*sdk.CallToolResult, dtos.UrlResponse, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, dtos.UrlResponse{}, err
		}
		params := controllers.CreateUrlParams{LongURL: in.LongURL, ShortCode: in.ShortCode, Group: in.Group}
		if err := toolkit.Check(validators.ValidateCreateUrlParams(params)); err != nil {
			return nil, dtos.UrlResponse{}, err
		}
		url, err := urls.CreateUrl(userID, params)
		if err != nil {
			return nil, dtos.UrlResponse{}, toolkit.ToolError(err)
		}
		return nil, dtos.CreateUrlResponse(url), nil
	})

	sdk.AddTool(s, &sdk.Tool{
		Name:  "update_url",
		Title: "Change where a short link redirects",
		Description: "Change the destination (long_url) of one of your short links. This overwrites the previous destination. " +
			"The short code and the group cannot be changed. Identify the link by short_code and, if it is in a group, group. " +
			"Browsers may cache redirects, so returning visitors might keep going to the old destination for a while. " +
			"Errors: 422 for invalid input, 404 when the link or group does not exist, 403 when it is not yours, 402 when the account is read-only.",
		Annotations: &sdk.ToolAnnotations{DestructiveHint: ptr(true), IdempotentHint: true, OpenWorldHint: ptr(false)},
	}, func(ctx context.Context, req *sdk.CallToolRequest, in UpdateUrlInput) (*sdk.CallToolResult, dtos.UrlResponse, error) {
		userID, err := toolkit.UserID(req.Extra)
		if err != nil {
			return nil, dtos.UrlResponse{}, err
		}
		if err := toolkit.Check(validators.ValidateUrlRef(&in.UrlRef)); err != nil {
			return nil, dtos.UrlResponse{}, err
		}
		if err := toolkit.Check(validators.ValidateUpdateUrlRequest(&in.UpdateUrlRequest)); err != nil {
			return nil, dtos.UrlResponse{}, err
		}
		url, err := urls.UpdateUrl(userID, in.Group, in.ShortCode, in.LongUrl)
		if err != nil {
			return nil, dtos.UrlResponse{}, toolkit.ToolError(err)
		}
		return nil, dtos.CreateUrlResponse(url), nil
	})
}

func ptr[T any](v T) *T { return &v }
