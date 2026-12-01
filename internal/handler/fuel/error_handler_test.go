package fuel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func TestParseErrorsUseBadRequestContract(t *testing.T) {
	httpx.SetErrorHandlerCtx(errorx.Handler)
	t.Cleanup(func() { httpx.SetErrorHandlerCtx(nil) })

	for _, test := range []struct {
		handler func(*svc.ServiceContext) http.HandlerFunc
		path    string
		code    int
	}{
		{handler: FuelLatestHandler, path: "/v1/fuel/latest?series=invalid", code: 40002},
		{handler: FuelHistoryHandler, path: "/v1/fuel/history?fuel=ron95&page_size=bad", code: 40001},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest("GET", test.path, nil)
		test.handler(&svc.ServiceContext{})(recorder, request)
		var resp errorx.Response
		if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
		}
		wantMessage := "invalid request parameters"
		if test.code == 40002 {
			wantMessage = "unknown fuel or series"
		}
		if recorder.Code != 400 || resp.Code != test.code || resp.Message != wantMessage {
			t.Errorf("response = %d, %+v", recorder.Code, resp)
		}
	}
}
