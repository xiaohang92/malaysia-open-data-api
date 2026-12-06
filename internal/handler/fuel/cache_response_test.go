package fuel

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFuelConditionalResponse(t *testing.T) {
	first := httptest.NewRecorder()
	writeFuelResponse(first, httptest.NewRequest(http.MethodGet, "/", nil), map[string]int{"price": 1}, 300)
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("initial response: %d, %v", first.Code, first.Header())
	}

	for _, test := range []struct {
		name, tag     string
		price, status int
	}{
		{name: "weak match in list", tag: `"different", ` + etag, price: 1, status: 304},
		{name: "strong equivalent", tag: strings.TrimPrefix(etag, "W/"), price: 1, status: 304},
		{name: "wildcard", tag: "*", price: 1, status: 304},
		{name: "comma inside tag", tag: `"different,*,tag"`, price: 1, status: 200},
		{name: "changed price", tag: etag, price: 2, status: 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("If-None-Match", test.tag)
			out := httptest.NewRecorder()
			writeFuelResponse(out, req, map[string]int{"price": test.price}, 300)
			if out.Code != test.status || out.Header().Get("Cache-Control") != "public, max-age=300" {
				t.Fatalf("response: %d, %v", out.Code, out.Header())
			}
			if test.status == 304 && (out.Body.Len() != 0 || out.Header().Get("ETag") != etag) {
				t.Fatalf("304 response: %q, %v", out.Body.String(), out.Header())
			}
			if test.price == 2 && out.Header().Get("ETag") == etag {
				t.Fatal("price changed without changing ETag")
			}
		})
	}
}
