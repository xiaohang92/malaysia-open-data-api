package errorx

import (
	"context"
	"errors"

	"github.com/zeromicro/go-zero/core/logx"
)

type Error struct {
	status  int
	code    int
	message string
	cause   error
}

type Response struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func New(status, code int, message string, cause error) *Error {
	return &Error{status: status, code: code, message: message, cause: cause}
}

func BadRequest(cause error) *Error {
	return New(400, 40001, "invalid request parameters", cause)
}

func InvalidFuelOrSeries() *Error {
	return New(400, 40002, "unknown fuel or series", nil)
}

func FuelDataNotFound() *Error {
	return New(404, 40401, "fuel price data not found", nil)
}

func ServiceUnavailable(cause error) *Error {
	return New(503, 50301, "service temporarily unavailable", cause)
}

func (e *Error) Status() int { return e.status }

func (e *Error) Error() string { return e.message }

func (e *Error) Unwrap() error { return e.cause }

func Handler(ctx context.Context, err error) (int, any) {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr.status, Response{Code: appErr.code, Message: appErr.message}
	}
	logx.WithContext(ctx).Errorw("request failed", logx.Field("error", err))
	return 500, Response{Code: 50001, Message: "internal server error"}
}
