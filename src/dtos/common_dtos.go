package dtos

import commondtos "onepixel_backend/common/dtos"

type AppError = commondtos.AppError

type ErrorResponse = commondtos.ErrorResponse

func CreateErrorResponse(status int, message string) ErrorResponse {
	return commondtos.CreateErrorResponse(status, message)
}

// ErrorResponseFrom converts any error into an ErrorResponse. Errors implementing AppError keep
// their own status and message, anything else becomes a generic 500.
func ErrorResponseFrom(err error) ErrorResponse {
	return commondtos.ErrorResponseFrom(err)
}
