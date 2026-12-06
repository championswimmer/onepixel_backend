package dtos

import "errors"

type AppError interface {
	ErrorDetails() (int, string)
}

type ErrorResponse struct {
	Status  int    `json:"status" example:"400" jsonschema:"HTTP-style status code of the error"`
	Message string `json:"message" example:"Something went wrong" jsonschema:"Human readable description of the error"`
}

func CreateErrorResponse(status int, message string) ErrorResponse {
	return ErrorResponse{
		Status:  status,
		Message: message,
	}
}

// ErrorResponseFrom converts any error into an ErrorResponse. Errors implementing AppError keep
// their own status and message, anything else becomes a generic 500.
func ErrorResponseFrom(err error) ErrorResponse {
	var appErr AppError
	if errors.As(err, &appErr) {
		return CreateErrorResponse(appErr.ErrorDetails())
	}
	return CreateErrorResponse(500, "something went wrong")
}
