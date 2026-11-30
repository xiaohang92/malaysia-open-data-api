package fuelprice

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
)

func TestFetcherSendsConditionalHeadersAndReadsBody(t *testing.T) {
	fetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 0)
	fetcher.userAgent = "test-agent"
	fetcher.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if got := r.Header.Get("User-Agent"); got != "test-agent" {
			t.Errorf("User-Agent = %q, want test-agent", got)
		}
		if got := r.Header.Get("If-None-Match"); got != `"v1"` {
			t.Errorf("If-None-Match = %q, want v1", got)
		}
		return response(r, http.StatusOK, `"v2"`, "series_type,date,ron95,ron97,diesel\n"), nil
	})
	got, err := fetcher.Fetch(context.Background(), `"v1"`)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Body) != "series_type,date,ron95,ron97,diesel\n" || got.ETag != `"v2"` || got.StatusCode != http.StatusOK || got.NotModified {
		t.Errorf("Fetch() = %+v", got)
	}
}

func TestFetcherHandlesNotModified(t *testing.T) {
	fetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 0)
	fetcher.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return response(r, http.StatusNotModified, "", ""), nil
	})
	got, err := fetcher.Fetch(context.Background(), `"v1"`)
	if err != nil {
		t.Fatal(err)
	}
	if !got.NotModified || got.StatusCode != http.StatusNotModified || len(got.Body) != 0 {
		t.Errorf("Fetch() = %+v, want empty 304 result", got)
	}
}

func TestFetcherRetries429ButNot404(t *testing.T) {
	var retryAttempts atomic.Int32
	retryFetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 1)
	retryFetcher.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if retryAttempts.Add(1) == 1 {
			return response(r, http.StatusTooManyRequests, "", ""), nil
		}
		return response(r, http.StatusOK, "", "ok"), nil
	})
	got, err := retryFetcher.Fetch(context.Background(), "")
	if err != nil || string(got.Body) != "ok" || retryAttempts.Load() != 2 {
		t.Fatalf("Fetch() = %+v, %v; attempts = %d", got, err, retryAttempts.Load())
	}

	var notFoundAttempts atomic.Int32
	notFoundFetcher := newTestFetcher("https://example.invalid/fuelprice.csv", 3)
	notFoundFetcher.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		notFoundAttempts.Add(1)
		return response(r, http.StatusNotFound, "", ""), nil
	})
	_, err = notFoundFetcher.Fetch(context.Background(), "")
	if err == nil || notFoundAttempts.Load() != 1 {
		t.Fatalf("Fetch() err = %v, attempts = %d; want error and one request", err, notFoundAttempts.Load())
	}
}

func newTestFetcher(url string, retries int) *Fetcher {
	return NewFetcher(config.FuelpriceConfig{URL: url, TimeoutSeconds: 5, MaxRetries: retries})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(req *http.Request, status int, etag, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     http.Header{"Etag": []string{etag}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}
}
