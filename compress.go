package middleware

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

type compressConfig struct {
	gzipLevel        int
	compressionCheck func(*http.Request) bool
}

type CompressOption func(*compressConfig)

// WithGzipLevel sets the compression level for gzip encoding
func WithGzipLevel(level int) CompressOption {
	return func(config *compressConfig) {
		config.gzipLevel = level
	}
}

// WithCompressionCheck sets a function to determine if a request should be compressed.
// The function should return true if compression should be applied, false otherwise.
// Compression is still subject to the client sending the appropriate Accent-Encoding header.
func WithCompressionCheck(check func(*http.Request) bool) CompressOption {
	return func(config *compressConfig) {
		config.compressionCheck = check
	}
}

// Compress is a middleware that automatically compresses the response body
// if the client will accept it. It supports gzip encoding.
//
// If an invalid gzip level is set with WithGzipLevel, requests will be silently
// served with no compression.
func Compress(opts ...CompressOption) func(http.Handler) http.Handler {
	config := &compressConfig{
		gzipLevel: gzip.DefaultCompression,
	}
	for _, opt := range opts {
		opt(config)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Check if compression should be applied
			if config.compressionCheck != nil && !config.compressionCheck(r) {
				next.ServeHTTP(w, r)
				return
			}

			encs := parseEncodings(r.Header.Values("Accept-Encoding"))
			wrapper := &gzipWrapper{
				ResponseWriter: w,
				acceptsGzip:    encs["gzip"] > 0 || encs["*"] > 0,
				level:          config.gzipLevel,
			}
			defer wrapper.close()
			next.ServeHTTP(wrapper, r)
		})
	}
}

func parseEncodings(encoding []string) map[string]float64 {
	codings := make(map[string]float64)
	for i := range encoding {
		parts := strings.Split(encoding[i], ",")
		for p := range parts {
			coding, params, _ := strings.Cut(strings.TrimSpace(parts[p]), ";")
			coding = strings.ToLower(strings.TrimSpace(coding))
			params = strings.TrimSpace(params)
			value := 1.0
			if strings.HasPrefix(params, "q=") {
				value, _ = strconv.ParseFloat(strings.TrimPrefix(params, "q="), 64)
			}
			codings[coding] = value
		}
	}
	return codings
}

type gzipWrapper struct {
	http.ResponseWriter
	acceptsGzip bool
	level       int
	w           *gzip.Writer
	headers     bool
}

func (g *gzipWrapper) WriteHeader(code int) {
	if code < http.StatusOK {
		g.ResponseWriter.WriteHeader(code)
		return
	}

	g.headers = true
	header := g.ResponseWriter.Header()
	header.Add("Vary", "Accept-Encoding")
	if g.acceptsGzip &&
		code != http.StatusNoContent &&
		code != http.StatusNotModified &&
		header.Get("Content-Encoding") == "" {
		// An invalid level leaves w nil, so the response is served uncompressed.
		g.w, _ = gzip.NewWriterLevel(g.ResponseWriter, g.level)
		if g.w != nil {
			header.Set("Content-Encoding", "gzip")
			header.Del("Content-Length")
		}
	}
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipWrapper) Write(b []byte) (int, error) {
	if !g.headers {
		g.WriteHeader(http.StatusOK)
	}
	if g.w != nil {
		return g.w.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

func (g *gzipWrapper) Flush() {
	if !g.headers {
		g.WriteHeader(http.StatusOK)
	}
	if g.w != nil {
		_ = g.w.Flush()
	}
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (g *gzipWrapper) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

func (g *gzipWrapper) close() {
	if g.w != nil {
		_ = g.w.Close()
	}
}
