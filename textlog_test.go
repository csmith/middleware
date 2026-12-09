package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func withTestClock(t time.Time) TextLogOption {
	return func(config *textLogConfig) {
		config.clock = func() time.Time { return t }
	}
}

func TestTextLog_CommonFormat(t *testing.T) {
	var logOutput string
	sink := func(s string) {
		logOutput = s
	}

	testTime := time.Date(2000, 10, 10, 13, 55, 36, 0, time.FixedZone("PDT", -7*3600))

	handler := TextLog(
		WithTextLogSink(sink),
		withTestClock(testTime),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("test response"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/apache_pb.gif", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Proto = "HTTP/1.0"
	handler.ServeHTTP(httptest.NewRecorder(), req)

	expected := `127.0.0.1 - - [10/Oct/2000:13:55:36 -0700] "GET /apache_pb.gif HTTP/1.0" 200 13`
	assert.Equal(t, expected, logOutput)
}

func TestTextLog_CombinedFormat(t *testing.T) {
	var logOutput string
	sink := func(s string) {
		logOutput = s
	}

	testTime := time.Date(2000, 10, 10, 13, 55, 36, 0, time.FixedZone("PDT", -7*3600))

	handler := TextLog(
		WithTextLogSink(sink),
		WithTextLogFormat(TextLogFormatCombined),
		withTestClock(testTime),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("Hello World!"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/apache_pb.gif", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Proto = "HTTP/1.0"
	req.Header.Set("Referer", "http://www.example.com/start.html")
	req.Header.Set("User-Agent", "Mozilla/4.08 [en] (Win98; I ;Nav)")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	expected := `127.0.0.1 - - [10/Oct/2000:13:55:36 -0700] "GET /apache_pb.gif HTTP/1.0" 200 12 ` +
		`"http://www.example.com/start.html" "Mozilla/4.08 [en] (Win98; I ;Nav)"`
	assert.Equal(t, expected, logOutput)
}

func TestTextLog_EscapingSpecialCharacters(t *testing.T) {
	var logOutput string
	sink := func(s string) {
		logOutput = s
	}

	testTime := time.Date(2000, 10, 10, 13, 55, 36, 0, time.FixedZone("PDT", -7*3600))

	handler := TextLog(
		WithTextLogSink(sink),
		WithTextLogFormat(TextLogFormatCombined),
		withTestClock(testTime),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Proto = "HTTP/1.1"
	req.Header.Set("Referer", "http://evil.com\"\n<script>")
	req.Header.Set("User-Agent", "BadBot\t\r")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	expected := `127.0.0.1 - - [10/Oct/2000:13:55:36 -0700] "GET /test HTTP/1.1" 200 0 ` +
		`"http://evil.com\"\n<script>" "BadBot\t\r"`
	assert.Equal(t, expected, logOutput)
}

func TestEscapeLogValue(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"normal text", "normal text"},
		{`quote"test`, `quote\"test`},
		{`backslash\test`, `backslash\\test`},
		{"newline\ntest", `newline\ntest`},
		{"tab\ttest", `tab\ttest`},
		{"carriage\rreturn", `carriage\rreturn`},
		{"control\x01char", `control\x01char`},
		{"unicode\u00A0char", `unicode\xa0char`},
		{"<script>", "<script>"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := escapeLogValue(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestTextLog_WriteWithoutHeaders(t *testing.T) {
	var logOutput string
	sink := func(s string) {
		logOutput = s
	}

	testTime := time.Date(2000, 10, 10, 13, 55, 36, 0, time.FixedZone("PDT", -7*3600))

	handler := TextLog(
		WithTextLogSink(sink),
		withTestClock(testTime),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only call Write, not WriteHeader - should default to 200
		w.Write([]byte("test content"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Proto = "HTTP/1.1"
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	// Should log with status 200 and content length 12
	expected := `127.0.0.1 - - [10/Oct/2000:13:55:36 -0700] "GET /test HTTP/1.1" 200 12`
	assert.Equal(t, expected, logOutput)
	assert.Equal(t, "test content", rr.Body.String())
}

func TestTextLog_MultipleWrites(t *testing.T) {
	var logOutput string
	sink := func(s string) {
		logOutput = s
	}

	testTime := time.Date(2000, 10, 10, 13, 55, 36, 0, time.FixedZone("PDT", -7*3600))

	handler := TextLog(
		WithTextLogSink(sink),
		withTestClock(testTime),
	)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Multiple writes without explicit WriteHeader
		w.Write([]byte("hello "))
		w.Write([]byte("world"))
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/multiwrite", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	req.Proto = "HTTP/1.1"
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	// Should log with status 200 and total content length 11
	expected := `127.0.0.1 - - [10/Oct/2000:13:55:36 -0700] "GET /multiwrite HTTP/1.1" 200 11`
	assert.Equal(t, expected, logOutput)
	assert.Equal(t, "hello world", rr.Body.String())
}

func TestTextLog_DefaultSink(t *testing.T) {
	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	stdout := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = stdout }()

	handler := TextLog(withTestClock(time.Date(2000, 10, 10, 13, 55, 36, 0, time.UTC)))(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}),
	)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/?a=%25s%25d", nil)
	req.RemoteAddr = "127.0.0.1:8080"
	handler.ServeHTTP(httptest.NewRecorder(), req)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	os.Stdout = stdout
	require.NoError(t, writer.Close())
	output, err := io.ReadAll(reader)
	require.NoError(t, err)

	line := `127.0.0.1 - - [10/Oct/2000:13:55:36 +0000] "GET /?a=%25s%25d HTTP/1.1" 200 0` + "\n"
	assert.Equal(t, line+line, string(output))
}
