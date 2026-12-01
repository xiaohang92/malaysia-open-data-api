package errorx

import (
	"context"
	"errors"
	"testing"
)

func TestHandlerMapsBusinessAndInternalErrors(t *testing.T) {
	for _, test := range []struct {
		err     error
		status  int
		code    int
		message string
	}{
		{err: BadRequest(errors.New("parser details")), status: 400, code: 40001, message: "invalid request parameters"},
		{err: InvalidFuelOrSeries(), status: 400, code: 40002, message: "unknown fuel or series"},
		{err: FuelDataNotFound(), status: 404, code: 40401, message: "fuel price data not found"},
		{err: errors.New("SQL password or query details"), status: 500, code: 50001, message: "internal server error"},
	} {
		status, body := Handler(context.Background(), test.err)
		resp, ok := body.(Response)
		if !ok || status != test.status || resp.Code != test.code || resp.Message != test.message {
			t.Errorf("Handler(%v) = %d, %#v", test.err, status, body)
		}
	}
}

func TestBadRequestUnwrapsCause(t *testing.T) {
	cause := errors.New("invalid page")
	if !errors.Is(BadRequest(cause), cause) {
		t.Fatal("BadRequest does not preserve its cause")
	}
}
