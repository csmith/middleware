package middleware

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func wrappingMiddlewares() map[string]func(http.Handler) http.Handler {
	return map[string]func(http.Handler) http.Handler{
		"Compress":     Compress(),
		"Headers":      Headers(WithHeader("X-Test", "yes")),
		"CacheControl": CacheControl(),
		"ErrorHandler": ErrorHandler(),
		"TextLog":      TextLog(WithTextLogSink(func(string) {})),
	}
}

func TestWrappers_FlushBeforeWrite(t *testing.T) {
	var logged string
	tests := []struct {
		name       string
		middleware func(http.Handler) http.Handler
		check      func(t *testing.T, res *http.Response, body []byte)
	}{
		{
			name:       "Compress",
			middleware: Compress(),
			check: func(t *testing.T, res *http.Response, body []byte) {
				assert.Equal(t, "gzip", res.Header.Get("Content-Encoding"))
				reader, err := gzip.NewReader(bytes.NewReader(body))
				require.NoError(t, err)
				decompressed, err := io.ReadAll(reader)
				require.NoError(t, err)
				assert.Equal(t, "content", string(decompressed))
			},
		},
		{
			name:       "Headers",
			middleware: Headers(WithHeader("X-Test", "yes")),
			check: func(t *testing.T, res *http.Response, body []byte) {
				assert.Equal(t, "yes", res.Header.Get("X-Test"))
			},
		},
		{
			name:       "CacheControl",
			middleware: CacheControl(),
			check: func(t *testing.T, res *http.Response, body []byte) {
				assert.Equal(t, "max-age=3600", res.Header.Get("Cache-Control"))
			},
		},
		{
			name:       "ErrorHandler",
			middleware: ErrorHandler(WithErrorHandler(http.StatusNotFound, http.NotFoundHandler())),
			check: func(t *testing.T, res *http.Response, body []byte) {
				assert.Equal(t, http.StatusOK, res.StatusCode)
				assert.Equal(t, "content", string(body))
			},
		},
		{
			name:       "TextLog",
			middleware: TextLog(WithTextLogSink(func(s string) { logged = s })),
			check: func(t *testing.T, res *http.Response, body []byte) {
				assert.Contains(t, logged, `" 200 7`)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := tt.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain")
				w.(http.Flusher).Flush()
				w.Write([]byte("content"))
			}))

			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			res := rr.Result()
			body, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			tt.check(t, res, body)
		})
	}
}

func TestCompress_FlushSendsBufferedData(t *testing.T) {
	received := make(chan struct{})
	server := httptest.NewServer(Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("event"))
		w.(http.Flusher).Flush()
		// Hold the response open until the client has decoded the flushed data,
		// so the data can't have arrived because the handler finished.
		<-received
	})))
	defer server.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := server.Client().Do(req)
	require.NoError(t, err)
	defer res.Body.Close()

	reader, err := gzip.NewReader(res.Body)
	require.NoError(t, err)
	buf := make([]byte, len("event"))
	_, err = io.ReadFull(reader, buf)
	close(received)
	require.NoError(t, err)
	assert.Equal(t, "event", string(buf))
}

func TestWrappers_ResponseController(t *testing.T) {
	for name, middleware := range wrappingMiddlewares() {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rc := http.NewResponseController(w)
				if !assert.NoError(t, rc.SetWriteDeadline(time.Now().Add(time.Minute))) {
					return
				}

				conn, buf, err := rc.Hijack()
				if !assert.NoError(t, err) {
					return
				}
				defer conn.Close()
				buf.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 8\r\nConnection: close\r\n\r\nhijacked")
				buf.Flush()
			})))
			defer server.Close()

			req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
			require.NoError(t, err)
			res, err := server.Client().Do(req)
			require.NoError(t, err)
			defer res.Body.Close()

			body, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			assert.Equal(t, "hijacked", string(body))
		})
	}
}

func TestWrappers_InformationalStatus(t *testing.T) {
	logged := make(chan string, 1)
	tests := []struct {
		name       string
		middleware func(http.Handler) http.Handler
		check      func(t *testing.T, earlyHints textproto.MIMEHeader, res *http.Response, body []byte)
	}{
		{
			name:       "Headers",
			middleware: Headers(WithHeader("X-Test", "yes")),
			check: func(t *testing.T, earlyHints textproto.MIMEHeader, res *http.Response, body []byte) {
				assert.Empty(t, earlyHints.Values("X-Test"))
				assert.Equal(t, []string{"yes"}, res.Header.Values("X-Test"))
			},
		},
		{
			name:       "TextLog",
			middleware: TextLog(WithTextLogSink(func(s string) { logged <- s })),
			check: func(t *testing.T, earlyHints textproto.MIMEHeader, res *http.Response, body []byte) {
				assert.Contains(t, <-logged, `" 200 7`)
			},
		},
		{
			name: "ErrorHandler",
			middleware: ErrorHandler(
				WithErrorHandler(http.StatusOK, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Write([]byte("replaced"))
				})),
			),
			check: func(t *testing.T, earlyHints textproto.MIMEHeader, res *http.Response, body []byte) {
				assert.Equal(t, "replaced", string(body))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(tt.middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusEarlyHints)
				w.Write([]byte("content"))
			})))
			defer server.Close()

			var earlyHints textproto.MIMEHeader
			trace := &httptrace.ClientTrace{
				Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
					earlyHints = header
					return nil
				},
			}
			req, err := http.NewRequestWithContext(
				httptrace.WithClientTrace(context.Background(), trace),
				http.MethodGet,
				server.URL,
				nil,
			)
			require.NoError(t, err)
			res, err := server.Client().Do(req)
			require.NoError(t, err)
			defer res.Body.Close()

			body, err := io.ReadAll(res.Body)
			require.NoError(t, err)
			require.NotNil(t, earlyHints)
			assert.Equal(t, http.StatusOK, res.StatusCode)
			tt.check(t, earlyHints, res, body)
		})
	}
}
