package fuel

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/xiaohang92/malaysia-open-data-api/internal/errorx"
	"github.com/zeromicro/go-zero/rest/httpx"
)

func writeFuelResponse(w http.ResponseWriter, r *http.Request, response any, maxAge int) {
	body, err := json.Marshal(response)
	if err != nil {
		httpx.ErrorCtx(r.Context(), w, err)
		return
	}

	// Gzip middleware may change the wire representation of this JSON.
	etag := fmt.Sprintf(`W/"%x"`, sha256.Sum256(body))
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d", maxAge))
	for _, line := range r.Header.Values("If-None-Match") {
		if matchesETag(line, strings.TrimPrefix(etag, "W/")) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func matchesETag(header, etag string) bool {
	if strings.TrimSpace(header) == "*" {
		return true
	}
	for header != "" {
		tag := strings.TrimPrefix(strings.TrimSpace(header), "W/")
		if !strings.HasPrefix(tag, `"`) {
			return false
		}
		end := strings.IndexByte(tag[1:], '"')
		if end < 0 {
			return false
		}
		end += 2
		header = strings.TrimSpace(tag[end:])
		if header != "" && header[0] != ',' {
			return false
		}
		if tag[:end] == etag {
			return true
		}
		header = strings.TrimPrefix(header, ",")
	}
	return false
}

func writeFuelError(w http.ResponseWriter, r *http.Request, err error) {
	var appErr *errorx.Error
	if errors.As(err, &appErr) && appErr.Status() == http.StatusServiceUnavailable {
		w.Header().Set("Retry-After", "1")
	}
	httpx.ErrorCtx(r.Context(), w, err)
}
