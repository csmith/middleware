# Changelog

## 1.5.0 - 2026-12-09

### Security hardening

- Fix RedirectTrailingSlashes redirecting to other hosts for paths
  starting with `//`
- CrossOriginProtection now checks the `Origin` header when `Sec-Fetch-Site`
  is absent
- VerifySignature now panics if the header name or secret is empty, and
  rejects bodies over 25 MiB (configurable with `WithSignatureMaxBodySize`)

### Other changes

- Response wrappers now support `http.ResponseController` (e.g. for hijacking
  connections)
- Recover now aborts responses that had already started, and passes
  `http.ErrAbortHandler` through
- CacheControl no longer sets a max-age on error or redirect responses

### Bug fixes

- Fix Compress corrupting empty and already-encoded responses, and not
  flushing compressed data
- Response wrappers now apply their headers when flushed before writing
- Headers, TextLog and ErrorHandler no longer treat informational (1xx)
  responses as the final status
- ErrorHandler now always clears `Content-Encoding` and `Content-Length`
  before calling a custom handler
- TextLog's default output is now one line per request, and requests with no
  response body are logged as 200 rather than 0

## 1.4.0 - 2026-11-15

 - Added ObserveRequests middleware, to make it easier to do
   custom logging etc.

## 1.3.0 - 2026-08-02 

 - Added HSTS middleware to set Strict-Transport-Security headers
   (thanks @Greboid)

## 1.2.0 - 2026-04-25

 - Added middleware to verify payload signatures (e.g. GitHub webhooks)

## 1.1.0 - 2025-12-29

 - Added middleware to strip trailing slashes (thanks @Greboid)
 - Added middleware to strip and redirect trailing slashes (thanks @Greboid)

## 1.0.0 - 2025-09-20

_Initial release_
