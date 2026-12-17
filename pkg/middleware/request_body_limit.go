package middleware

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"

	"github.com/grafana/grafana/pkg/infra/tracing"
	"github.com/grafana/grafana/pkg/setting"
	"github.com/grafana/grafana/pkg/web"
)

const (
	requestBodyRejectedContentLength = "content_length"
	requestBodyRejectedReadLimit     = "read_limit"
)

var requestBodyRejectedCounter = promauto.NewCounterVec(prometheus.CounterOpts{
	Name:      "http_request_body_rejected_total",
	Help:      "Number of requests rejected with 413 because the request body exceeded max_request_body_bytes",
	Namespace: "grafana",
}, []string{"reason"})

// RequestBodyLimit rejects request bodies larger than cfg.MaxRequestBodyBytes with
// 413 Request Entity Too Large. Requests with a Content-Length above the limit are
// rejected before the next handler runs. Requests without a trusted Content-Length
// (chunked) get a body that fails once the limit is passed; the response is then 413
// unless the handler has already committed a response.
//
// GET, HEAD and OPTIONS requests, and requests whose path starts with one of
// cfg.MaxRequestBodyExemptPaths (matched on whole path segments), are never limited.
// The middleware is a no-op when the limit is 0.
func RequestBodyLimit(cfg *setting.Cfg) web.Middleware {
	limit := cfg.MaxRequestBodyBytes
	exempt := normalizeExemptPaths(cfg.MaxRequestBodyExemptPaths)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if limit <= 0 || isRequestBodyLimitExempt(req, exempt) {
				next.ServeHTTP(w, req)
				return
			}

			if req.ContentLength > limit {
				requestBodyRejectedCounter.WithLabelValues(requestBodyRejectedContentLength).Inc()
				writeRequestBodyTooLarge(w, req)
				return
			}

			// A known Content-Length within the limit is enforced by the server.
			if req.ContentLength >= 0 {
				next.ServeHTTP(w, req)
				return
			}

			// Unknown length (chunked): enforce the limit while the body is read.
			rw, ok := w.(web.ResponseWriter)
			if !ok {
				next.ServeHTTP(w, req)
				return
			}
			state := &requestBodyLimitState{}
			req.Body = &limitedRequestBody{
				ReadCloser: http.MaxBytesReader(w, req.Body, limit),
				state:      state,
			}
			bw := &requestBodyLimitWriter{ResponseWriter: rw, state: state}

			next.ServeHTTP(bw, req)

			if state.exceeded && !rw.Written() {
				writeRequestBodyTooLarge(rw, req)
			}
		})
	}
}

type requestBodyLimitState struct {
	exceeded bool
}

// limitedRequestBody records when the wrapped body reports that the limit was passed.
type limitedRequestBody struct {
	io.ReadCloser
	state *requestBodyLimitState
}

func (b *limitedRequestBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	var maxErr *http.MaxBytesError
	if err != nil && errors.As(err, &maxErr) && !b.state.exceeded {
		b.state.exceeded = true
		requestBodyRejectedCounter.WithLabelValues(requestBodyRejectedReadLimit).Inc()
	}
	return n, err
}

// requestBodyLimitWriter drops the handler's output once the body limit was passed,
// so that the 413 written by RequestBodyLimit is the only response.
type requestBodyLimitWriter struct {
	web.ResponseWriter
	state *requestBodyLimitState
}

func (w *requestBodyLimitWriter) WriteHeader(code int) {
	if w.state.exceeded {
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *requestBodyLimitWriter) Write(p []byte) (int, error) {
	if w.state.exceeded {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

func (w *requestBodyLimitWriter) Flush() {
	if w.state.exceeded {
		return
	}
	w.ResponseWriter.Flush()
}

func writeRequestBodyTooLarge(w http.ResponseWriter, req *http.Request) {
	body, err := json.Marshal(map[string]any{
		"message": "Request body too large",
		"traceID": tracing.TraceIDFromContext(req.Context(), false),
	})
	if err != nil {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusRequestEntityTooLarge)
	_, _ = w.Write(body)
}

func normalizeExemptPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		p = strings.TrimRight(strings.TrimSpace(p), "/")
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func isRequestBodyLimitExempt(req *http.Request, exempt []string) bool {
	switch req.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}

	for _, prefix := range exempt {
		if req.URL.Path == prefix || strings.HasPrefix(req.URL.Path, prefix+"/") {
			return true
		}
	}
	return false
}
