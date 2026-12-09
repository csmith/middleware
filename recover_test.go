package middleware

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecover_NormalExecution(t *testing.T) {
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	})

	handler := Recover()(nextHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusOK, rr.Code)
	assert.Equal(t, "success", rr.Body.String())
}

func TestRecover_Panic(t *testing.T) {
	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("something went wrong")
	})

	handler := Recover()(nextHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Equal(t, "Internal Server Error\n", rr.Body.String())
}

func TestRecover_CustomLogger(t *testing.T) {
	var loggedRequest *http.Request
	var loggedError any

	customLogger := func(r *http.Request, err any) {
		loggedRequest = r
		loggedError = err
	}

	nextHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("custom error")
	})

	handler := Recover(WithPanicLogger(customLogger))(nextHandler)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	handler.ServeHTTP(rr, req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Equal(t, "Internal Server Error\n", rr.Body.String())
	assert.Equal(t, req, loggedRequest)
	assert.Equal(t, "custom error", loggedError)
}

func TestRecover_ErrAbortHandler(t *testing.T) {
	logged := false
	handler := Recover(WithPanicLogger(func(r *http.Request, err any) {
		logged = true
	}))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(http.ErrAbortHandler)
	}))

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/test", nil)
	rr := httptest.NewRecorder()

	assert.PanicsWithValue(t, http.ErrAbortHandler, func() {
		handler.ServeHTTP(rr, req)
	})
	assert.False(t, logged)
}

func TestRecover_PanicAfterWrite(t *testing.T) {
	logged := make(chan any, 1)
	server := httptest.NewServer(Recover(WithPanicLogger(func(r *http.Request, err any) {
		logged <- err
	}))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("partial-body;"))
		w.(http.Flusher).Flush()
		panic("boom")
	})))
	defer server.Close()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, server.URL, nil)
	require.NoError(t, err)
	res, err := server.Client().Do(req)
	require.NoError(t, err)
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	require.Error(t, err)
	assert.Equal(t, "partial-body;", string(body))
	assert.Equal(t, "boom", <-logged)
}

func TestRecover_Hijacker(t *testing.T) {
	server := httptest.NewServer(Recover()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !assert.True(t, ok) {
			return
		}

		conn, buf, err := hijacker.Hijack()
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
}
