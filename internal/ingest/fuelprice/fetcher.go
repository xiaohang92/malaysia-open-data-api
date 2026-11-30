package fuelprice

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/xiaohang92/malaysia-open-data-api/internal/config"
)

type FetchResult struct {
	Body        []byte
	ETag        string
	StatusCode  int
	NotModified bool
}

type Fetcher struct {
	client     *http.Client
	url        string
	userAgent  string
	maxRetries int
}

type FetchError struct {
	StatusCode int
	Err        error
}

func (e *FetchError) Error() string { return e.Err.Error() }

func (e *FetchError) Unwrap() error { return e.Err }

func NewFetcher(cfg config.FuelpriceConfig) *Fetcher {
	return &Fetcher{
		client:     &http.Client{Timeout: time.Duration(cfg.TimeoutSeconds) * time.Second},
		url:        cfg.URL,
		userAgent:  cfg.UserAgent,
		maxRetries: cfg.MaxRetries,
	}
}

func (f *Fetcher) Fetch(ctx context.Context, etag string) (*FetchResult, error) {
	if f.maxRetries < 0 {
		return nil, fmt.Errorf("max retries cannot be negative")
	}
	var lastErr error
	for attempt := 0; attempt <= f.maxRetries; attempt++ {
		if attempt > 0 {
			exponent := attempt - 1
			if exponent > 6 {
				exponent = 6
			}
			delay := time.Second * time.Duration(1<<exponent)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		result, retry, err := f.fetchOnce(ctx, etag)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if !retry || attempt == f.maxRetries {
			break
		}
	}
	return nil, lastErr
}

func (f *Fetcher) fetchOnce(ctx context.Context, etag string) (*FetchResult, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.url, nil)
	if err != nil {
		return nil, false, fmt.Errorf("create fuel price request: %w", err)
	}
	req.Header.Set("User-Agent", f.userAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("fetch fuel price CSV: %w", err)
	}
	defer resp.Body.Close()
	result := &FetchResult{ETag: resp.Header.Get("ETag"), StatusCode: resp.StatusCode}
	if resp.StatusCode == http.StatusNotModified {
		result.NotModified = true
		return result, false, nil
	}
	if resp.StatusCode != http.StatusOK {
		err := &FetchError{StatusCode: resp.StatusCode, Err: fmt.Errorf("fuel price endpoint returned HTTP %s", resp.Status)}
		return nil, resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500, err
	}
	result.Body, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, fmt.Errorf("read fuel price CSV response: %w", err)
	}
	return result, false, nil
}
