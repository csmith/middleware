package middleware

import (
	"bufio"
	"io"
	"log"
	"net"
	"net/http"
)

type RecoverPanicLogger func(r *http.Request, err any)

type recoverConfig struct {
	logger RecoverPanicLogger
}

type RecoverOption func(*recoverConfig)

// WithPanicLogger configures the logger that Recover will use to log the
// details of the panic.
func WithPanicLogger(logger RecoverPanicLogger) RecoverOption {
	return func(config *recoverConfig) {
		config.logger = logger
	}
}

// Recover is a middleware that will recover from downstream panics, log the
// error, and send a 500 response to the client.
//
// If the response has already started, the status can't be changed, so the
// panic is logged and then the response is aborted with http.ErrAbortHandler.
// Panics with http.ErrAbortHandler are passed through without being logged.
func Recover(opts ...RecoverOption) func(http.Handler) http.Handler {
	config := &recoverConfig{logger: defaultPanicLogger}
	for _, opt := range opts {
		opt(config)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wrapped := &recoverWrapper{ResponseWriter: w}
			defer func() {
				err := recover()
				if err == nil {
					return
				}
				if err == http.ErrAbortHandler {
					panic(err)
				}

				config.logger(r, err)
				if wrapped.committed {
					panic(http.ErrAbortHandler)
				}
				http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			}()

			next.ServeHTTP(wrapped, r)
		})
	}
}

func defaultPanicLogger(r *http.Request, err any) {
	log.Printf("panic recovered: %v", err)
}

type recoverWrapper struct {
	http.ResponseWriter
	committed bool
}

func (rw *recoverWrapper) WriteHeader(code int) {
	if code >= http.StatusOK || code == http.StatusSwitchingProtocols {
		rw.committed = true
	}
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *recoverWrapper) Write(b []byte) (int, error) {
	rw.committed = true
	return rw.ResponseWriter.Write(b)
}

func (rw *recoverWrapper) Flush() {
	rw.committed = true
	if flusher, ok := rw.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

func (rw *recoverWrapper) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := rw.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	rw.committed = true
	return hijacker.Hijack()
}

func (rw *recoverWrapper) ReadFrom(src io.Reader) (int64, error) {
	rw.committed = true
	return io.Copy(rw.ResponseWriter, src)
}

func (rw *recoverWrapper) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}
