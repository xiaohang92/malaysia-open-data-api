package fuel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/xiaohang92/malaysia-open-data-api/internal/svc"
)

func TestFuelCodesWithoutDatabase(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/v1/fuel/codes", nil)
	FuelCodesHandler(&svc.ServiceContext{})(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", recorder.Code, recorder.Body.String())
	}
	var resp struct {
		Meta map[string]string `json:"meta"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Meta) != 2 || resp.Meta["source"] == "" || resp.Meta["license"] != "CC BY 4.0" {
		t.Errorf("meta = %+v, want only source and license", resp.Meta)
	}
}
