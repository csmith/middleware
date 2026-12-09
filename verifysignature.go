package middleware

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"hash"
	"io"
	"math"
	"net/http"
	"strings"
)

type SignatureAlgorithm string

const (
	SHA1   SignatureAlgorithm = "sha1"
	SHA256 SignatureAlgorithm = "sha256"
	SHA512 SignatureAlgorithm = "sha512"
)

var supportedAlgorithms = map[SignatureAlgorithm]func() hash.Hash{
	SHA1:   sha1.New,
	SHA256: sha256.New,
	SHA512: sha512.New,
}

type verifySignatureConfig struct {
	headerName  string
	algorithm   SignatureAlgorithm
	secret      string
	maxBodySize int64
}

type VerifySignatureOption func(*verifySignatureConfig)

func WithSignatureHeader(headerName string) VerifySignatureOption {
	return func(config *verifySignatureConfig) {
		config.headerName = headerName
	}
}

func WithSignatureAlgorithm(algorithm SignatureAlgorithm) VerifySignatureOption {
	return func(config *verifySignatureConfig) {
		config.algorithm = algorithm
	}
}

func WithSignatureSecret(secret string) VerifySignatureOption {
	return func(config *verifySignatureConfig) {
		config.secret = secret
	}
}

// WithSignatureMaxBodySize sets the largest request body, in bytes, that
// VerifySignature will read. Larger requests receive a 413 response. The
// default is 25 MiB.
func WithSignatureMaxBodySize(size int64) VerifySignatureOption {
	return func(config *verifySignatureConfig) {
		config.maxBodySize = size
	}
}

// VerifySignature returns a middleware that verifies request signatures using
// HMAC. It reads the request body, computes the HMAC using the given algorithm
// and secret, and compares it to the value in the specified header.
//
// The signature header may contain just the hex-encoded hash, or be prefixed
// with the algorithm name followed by an equals sign (e.g. "sha256=abcdef...").
// Both formats are accepted.
//
// Requests with a missing or invalid signature receive a 403 Forbidden response.
//
// VerifySignature panics if the header name or secret is empty, or the
// algorithm is unsupported.
func VerifySignature(opts ...VerifySignatureOption) func(http.Handler) http.Handler {
	config := &verifySignatureConfig{
		algorithm:   SHA256,
		maxBodySize: 25 << 20,
	}
	for _, opt := range opts {
		opt(config)
	}

	if config.headerName == "" {
		panic("middleware: signature header name must be set")
	}
	if config.secret == "" {
		panic("middleware: signature secret must be set")
	}

	hashFunc, ok := supportedAlgorithms[config.algorithm]
	if !ok {
		panic("middleware: unsupported signature algorithm: " + string(config.algorithm))
	}

	algoStr := strings.ToLower(string(config.algorithm))

	// Read one byte past the limit, to tell a body at the limit from one over it.
	readLimit := config.maxBodySize
	if readLimit < math.MaxInt64 {
		readLimit++
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			headerValue := r.Header.Get(config.headerName)
			if headerValue == "" {
				http.Error(w, "Missing signature", http.StatusForbidden)
				return
			}

			body, err := io.ReadAll(io.LimitReader(r.Body, readLimit))
			r.Body.Close()
			if err != nil {
				http.Error(w, "Failed to read request body", http.StatusBadRequest)
				return
			}
			if int64(len(body)) > config.maxBodySize {
				http.Error(w, "Request body too large", http.StatusRequestEntityTooLarge)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))

			mac := hmac.New(hashFunc, []byte(config.secret))
			mac.Write(body)
			expected := hex.EncodeToString(mac.Sum(nil))

			signature := headerValue
			if prefix, sig, found := strings.Cut(headerValue, "="); found {
				if strings.EqualFold(prefix, algoStr) {
					signature = sig
				}
			}

			if !hmac.Equal([]byte(signature), []byte(expected)) {
				http.Error(w, "Invalid signature", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
