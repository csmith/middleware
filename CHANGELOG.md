# Changelog

## Unreleased

### Bug fixes

- CrossOriginProtection now checks the `Origin` header when `Sec-Fetch-Site`
  is absent
- Fix RedirectTrailingSlashes redirecting to other hosts for paths
  starting with `//`
- ErrorHandler now always clears `Content-Encoding` and `Content-Length`
  before calling a custom handler
- CacheControl no longer sets a max-age on error or redirect responses
- TextLog's default output is now one line per request, and requests with no
  response body are logged as 200 rather than 0
- Recover now aborts responses that had already started, and passes
  `http.ErrAbortHandler` through
- Response wrappers now apply their headers when flushed before writing,
  and support `http.ResponseController` (e.g. for hijacking connections)
- Compress now flushes compressed data when the response is flushed
- Compress no longer corrupts empty responses or re-encodes responses that
  already have a Content-Encoding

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
