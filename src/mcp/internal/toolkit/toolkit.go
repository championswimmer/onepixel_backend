// Package toolkit holds the small helpers every MCP tool and resource shares: turning errors
// into tool errors and finding the authenticated user. It contains no business logic.
package toolkit

import (
	"fmt"
	"strconv"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"onepixel_backend/src/dtos"
	"onepixel_backend/src/server/validators"
	"onepixel_backend/src/utils/applogger"
)

// Error is the error a tool handler returns. The SDK turns it into a tool result with
// isError set, whose text is "<status>: <message>" (for example "402: URL groups require a pro or max account").
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("%d: %s", e.Status, e.Message) }

// ErrorDetails makes Error a dtos.AppError.
func (e *Error) ErrorDetails() (int, string) { return e.Status, e.Message }

// ToolError converts any controller or validator error into a tool error, with the same status
// and message the HTTP API answers with (dtos.ErrorResponseFrom).
func ToolError(err error) error {
	resp := dtos.ErrorResponseFrom(err)
	if resp.Status == 500 {
		applogger.Error("mcp: ", err)
	}
	return &Error{Status: resp.Status, Message: resp.Message}
}

// Check turns a validator result into a tool error, or nil when the input is valid. Taking the
// concrete type here is what avoids the typed-nil trap of assigning a nil *ValidationError to an error.
func Check(verr *validators.ValidationError) error {
	if verr != nil {
		return ToolError(verr)
	}
	return nil
}

// UserID is the id of the user a request was authenticated as, from its verified bearer token.
func UserID(extra *sdk.RequestExtra) (uint64, error) {
	if extra == nil || extra.TokenInfo == nil {
		return 0, &Error{Status: 401, Message: "authentication required"}
	}
	id, err := strconv.ParseUint(extra.TokenInfo.UserID, 10, 64)
	if err != nil {
		return 0, &Error{Status: 401, Message: "authentication required"}
	}
	return id, nil
}
