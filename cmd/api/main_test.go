package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	router := newRouter("test-api")
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", rec.Code, http.StatusOK)
	}

	body := rec.Body.String()
	for _, expected := range []string{
		`"status":"online"`,
		`"node":"test-api"`,
		`"role":"verification-only"`,
	} {
		if !contains(body, expected) {
			t.Fatalf("health response missing %s: %s", expected, body)
		}
	}
}

func TestAPIRejectsBlockProductionRoutes(t *testing.T) {
	router := newRouter("test-api")

	routes := []string{
		"/api/v1/consensus/propose",
		"/api/v1/consensus/receive-block",
		"/api/v1/consensus/receive-vote",
		"/api/v1/block/mine",
	}

	for _, path := range routes {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Errorf("%s returned %d; expected 404", path, rec.Code)
		}
	}
}

func contains(value, fragment string) bool {
	return len(value) >= len(fragment) &&
		stringContains(value, fragment)
}

func stringContains(value, fragment string) bool {
	for i := 0; i+len(fragment) <= len(value); i++ {
		if value[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}
