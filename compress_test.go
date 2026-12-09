package middleware

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCompress_NoAcceptEncoding(t *testing.T) {
	handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "test content", rr.Body.String())
	assert.Equal(t, "Accept-Encoding", rr.Header().Get("Vary"))
}

func TestCompress_GzipAccepted(t *testing.T) {
	handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	reader, err := gzip.NewReader(rr.Body)
	require.NoError(t, err)
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "test content", string(decompressed))
}

func TestCompress_WildcardAccepted(t *testing.T) {
	handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "*")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	reader, err := gzip.NewReader(rr.Body)
	require.NoError(t, err)
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "test content", string(decompressed))
}

func TestCompress_NoGzipOrWildcard(t *testing.T) {
	handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "deflate, br")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "test content", rr.Body.String())
}

func TestCompress_InvalidGzipLevel(t *testing.T) {
	handler := Compress(WithGzipLevel(15))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "test content", rr.Body.String())
}

func TestCompress_ValidGzipLevel(t *testing.T) {
	handler := Compress(WithGzipLevel(gzip.BestSpeed))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	reader, err := gzip.NewReader(rr.Body)
	require.NoError(t, err)
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "test content", string(decompressed))
}

func TestCompress_WithCompressionCheck_AllowsCompression(t *testing.T) {
	handler := Compress(
		WithCompressionCheck(func(r *http.Request) bool {
			return r.URL.Path == "/compress"
		}),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/compress", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	reader, err := gzip.NewReader(rr.Body)
	require.NoError(t, err)
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "test content", string(decompressed))
	assert.Equal(t, "gzip", rr.Header().Get("Content-Encoding"))
}

func TestCompress_WithCompressionCheck_DeniesCompression(t *testing.T) {
	handler := Compress(
		WithCompressionCheck(func(r *http.Request) bool {
			return r.URL.Path == "/compress"
		}),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/dontcompress", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "test content", rr.Body.String())
	assert.Empty(t, rr.Header().Get("Content-Encoding"))
	assert.Empty(t, rr.Header().Get("Vary"))
}

func TestCompress_WithCompressionCheck_NilCheck(t *testing.T) {
	handler := Compress(WithCompressionCheck(nil))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	reader, err := gzip.NewReader(rr.Body)
	require.NoError(t, err)
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "test content", string(decompressed))
	assert.Equal(t, "gzip", rr.Header().Get("Content-Encoding"))
}

func TestCompress_EmptyResponse(t *testing.T) {
	handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Empty(t, rr.Body.Bytes())
	assert.Empty(t, rr.Header().Get("Content-Encoding"))
}

func TestCompress_AlreadyEncoded(t *testing.T) {
	handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "br")
		w.Write([]byte("brotli bytes"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.Header.Set("Accept-Encoding", "gzip, br")
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, "brotli bytes", rr.Body.String())
	assert.Equal(t, "br", rr.Header().Get("Content-Encoding"))
}

func TestCompress_NoBodyStatuses(t *testing.T) {
	for _, code := range []int{http.StatusNoContent, http.StatusNotModified} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			handler := Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(code)
			}))

			req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			rr := httptest.NewRecorder()

			handler.ServeHTTP(rr, req)

			assert.Equal(t, code, rr.Code)
			assert.Empty(t, rr.Body.Bytes())
			assert.Empty(t, rr.Header().Get("Content-Encoding"))
		})
	}
}

func TestCompress_InformationalStatus(t *testing.T) {
	server := httptest.NewServer(Compress()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Link", "</style.css>; rel=preload")
		w.WriteHeader(http.StatusEarlyHints)
		w.Write([]byte("test content"))
	})))
	defer server.Close()

	var earlyHints []textproto.MIMEHeader
	trace := &httptrace.ClientTrace{
		Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
			earlyHints = append(earlyHints, header)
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
	// Setting Accept-Encoding stops the transport decompressing the body itself.
	req.Header.Set("Accept-Encoding", "gzip")
	res, err := server.Client().Do(req)
	require.NoError(t, err)
	defer res.Body.Close()

	require.Len(t, earlyHints, 1)
	assert.Empty(t, earlyHints[0].Get("Content-Encoding"))
	assert.Equal(t, http.StatusOK, res.StatusCode)
	assert.Equal(t, "gzip", res.Header.Get("Content-Encoding"))
	reader, err := gzip.NewReader(res.Body)
	require.NoError(t, err)
	defer reader.Close()

	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	assert.Equal(t, "test content", string(decompressed))
}

func TestParseEncodings(t *testing.T) {
	tests := []struct {
		name     string
		input    []string
		expected map[string]float64
	}{
		{
			name:     "simple gzip",
			input:    []string{"gzip"},
			expected: map[string]float64{"gzip": 1.0},
		},
		{
			name:     "gzip with weight",
			input:    []string{"gzip;q=0.8"},
			expected: map[string]float64{"gzip": 0.8},
		},
		{
			name:     "multiple encodings single header",
			input:    []string{"gzip;q=0.8, deflate;q=0.9"},
			expected: map[string]float64{"gzip": 0.8, "deflate": 0.9},
		},
		{
			name:     "multiple header values",
			input:    []string{"gzip;q=0.8", "deflate;q=0.9"},
			expected: map[string]float64{"gzip": 0.8, "deflate": 0.9},
		},
		{
			name:     "zero weight",
			input:    []string{"gzip;q=0"},
			expected: map[string]float64{"gzip": 0.0},
		},
		{
			name:     "wildcard",
			input:    []string{"*;q=0.1"},
			expected: map[string]float64{"*": 0.1},
		},
		{
			name:     "case insensitive encoding",
			input:    []string{"GZIP, Deflate"},
			expected: map[string]float64{"gzip": 1.0, "deflate": 1.0},
		},
		{
			name:     "whitespace handling",
			input:    []string{" gzip ; q=0.8 , deflate "},
			expected: map[string]float64{"gzip": 0.8, "deflate": 1.0},
		},
		{
			name:     "invalid q value",
			input:    []string{"gzip;q=invalid"},
			expected: map[string]float64{"gzip": 0.0},
		},
		{
			name:     "max precision q value",
			input:    []string{"gzip;q=0.123"},
			expected: map[string]float64{"gzip": 0.123},
		},
		{
			name:     "complex real world example",
			input:    []string{"gzip, deflate, br;q=0.9, *;q=0.1"},
			expected: map[string]float64{"gzip": 1.0, "deflate": 1.0, "br": 0.9, "*": 0.1},
		},
		{
			name:     "empty input",
			input:    []string{},
			expected: map[string]float64{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseEncodings(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}
