package main

import (
    "net/http"
    "net/http/httptest"
    "testing"
)

func TestHandlers(t *testing.T) {
    handlers := map[string]http.HandlerFunc{
        "/":        rootHandler,
        "/healthz": healthHandler,
        "/readyz":  readyHandler,
    }
    for path, handler := range handlers {
        rec := httptest.NewRecorder()
        handler(rec, httptest.NewRequest(http.MethodGet, path, nil))
        if rec.Code != http.StatusOK {
            t.Errorf("%s: got status %d", path, rec.Code)
        }
        if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
            t.Errorf("%s: got content type %q", path, ct)
        }
    }
}
