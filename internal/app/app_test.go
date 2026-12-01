package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthzHandler(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	rec := httptest.NewRecorder()

	healthzHandler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	const wantBody = `{"status":"ok"}`
	if rec.Body.String() != wantBody {
		t.Fatalf("body = %q, want %q", rec.Body.String(), wantBody)
	}

	const wantContentType = "application/json"
	got := rec.Header().Get("Content-Type")
	if got != wantContentType {
		t.Fatalf("Content-Type = %q, want %q", got, wantContentType)
	}
}
