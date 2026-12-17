package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/grafana/grafana/pkg/setting"
	"github.com/grafana/grafana/pkg/web"
)

// readAllHandler reads the whole request body and echoes its length.
// It records the read error so tests can assert what the handler saw.
func readAllHandler(t *testing.T, readErr *error) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, err := io.ReadAll(req.Body)
		if readErr != nil {
			*readErr = err
		}
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
}

func serveRequestBodyLimit(t *testing.T, cfg *setting.Cfg, req *http.Request, next http.Handler) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	RequestBodyLimit(cfg)(next).ServeHTTP(web.NewResponseWriter(req.Method, rec), req)
	return rec
}

func rejectedCount(t *testing.T, reason string) float64 {
	t.Helper()
	return testutil.ToFloat64(requestBodyRejectedCounter.WithLabelValues(reason))
}

func TestRequestBodyLimit_ContentLength(t *testing.T) {
	cfg := &setting.Cfg{MaxRequestBodyBytes: 10}

	t.Run("body exactly at the limit passes", func(t *testing.T) {
		var readErr error
		req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(strings.Repeat("a", 10)))
		rec := serveRequestBodyLimit(t, cfg, req, readAllHandler(t, &readErr))
		assert.Equal(t, http.StatusOK, rec.Code)
		require.NoError(t, readErr)
	})

	t.Run("body one byte over the limit gets 413 without calling the handler", func(t *testing.T) {
		before := rejectedCount(t, requestBodyRejectedContentLength)
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { called = true })
		req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(strings.Repeat("a", 11)))
		rec := serveRequestBodyLimit(t, cfg, req, next)

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		assert.False(t, called, "next handler must not run")
		assert.Equal(t, before+1, rejectedCount(t, requestBodyRejectedContentLength))

		var body map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "Request body too large", body["message"])
		assert.Contains(t, body, "traceID")
		assert.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	})
}

func TestRequestBodyLimit_Chunked(t *testing.T) {
	cfg := &setting.Cfg{MaxRequestBodyBytes: 10}

	t.Run("chunked body within the limit passes", func(t *testing.T) {
		var readErr error
		req := httptest.NewRequest(http.MethodPost, "/api/thing", io.NopCloser(bytes.NewReader([]byte("short"))))
		req.ContentLength = -1
		rec := serveRequestBodyLimit(t, cfg, req, readAllHandler(t, &readErr))
		assert.Equal(t, http.StatusOK, rec.Code)
		require.NoError(t, readErr)
	})

	t.Run("chunked body over the limit gives a read error and 413, not 500", func(t *testing.T) {
		before := rejectedCount(t, requestBodyRejectedReadLimit)
		var readErr error
		req := httptest.NewRequest(http.MethodPost, "/api/thing", io.NopCloser(strings.NewReader(strings.Repeat("a", 50))))
		req.ContentLength = -1
		rec := serveRequestBodyLimit(t, cfg, req, readAllHandler(t, &readErr))

		require.Error(t, readErr, "handler must see a read error")
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
		assert.Equal(t, before+1, rejectedCount(t, requestBodyRejectedReadLimit))
		assert.Contains(t, rec.Body.String(), "Request body too large")
	})
}

func TestRequestBodyLimit_ExemptMethodsAndPaths(t *testing.T) {
	cfg := &setting.Cfg{
		MaxRequestBodyBytes:       10,
		MaxRequestBodyExemptPaths: []string{"/api/ds", " /api/upload/ ", ""},
	}
	big := strings.Repeat("a", 100)

	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		t.Run(method+" is never limited", func(t *testing.T) {
			req := httptest.NewRequest(method, "/api/thing", strings.NewReader(big))
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { called = true })
			serveRequestBodyLimit(t, cfg, req, next)
			assert.True(t, called)
		})
	}

	exempt := []struct{ name, path string }{
		{"exact prefix", "/api/ds"},
		{"nested under prefix", "/api/ds/query"},
		{"trailing slash prefix", "/api/upload/file"},
	}
	for _, tc := range exempt {
		t.Run("exempt: "+tc.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { called = true })
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(big))
			serveRequestBodyLimit(t, cfg, req, next)
			assert.True(t, called, "exempt path must reach the handler")
		})
	}

	t.Run("prefix match is segment bounded", func(t *testing.T) {
		called := false
		next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { called = true })
		req := httptest.NewRequest(http.MethodPost, "/api/dsx", strings.NewReader(big))
		rec := serveRequestBodyLimit(t, cfg, req, next)
		assert.False(t, called)
		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
	})
}

func TestRequestBodyLimit_ZeroLimitIsNoop(t *testing.T) {
	cfg := &setting.Cfg{MaxRequestBodyBytes: 0}
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { called = true })
	req := httptest.NewRequest(http.MethodPost, "/api/thing", strings.NewReader(strings.Repeat("a", 1000)))
	serveRequestBodyLimit(t, cfg, req, next)
	assert.True(t, called)
}
