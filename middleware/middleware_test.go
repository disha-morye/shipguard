package middleware

import (
    "net/http"
    "net/http/httptest"
    "testing"
)

func TestValidateTeamToken(t *testing.T) {
    req := httptest.NewRequest("GET", "/", nil)
    req.Header.Set("X-Team-Token", "abc123")
    rr := httptest.NewRecorder()
    ValidateTeamToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(200)
    })).ServeHTTP(rr, req)

    if rr.Code != http.StatusOK {
        t.Errorf("Expected 200, got %d", rr.Code)
    }

    req = httptest.NewRequest("GET", "/", nil)
    req.Header.Set("X-Team-Token", "invalid")
    rr = httptest.NewRecorder()
    ValidateTeamToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(200)
    })).ServeHTTP(rr, req)

    if rr.Code != http.StatusUnauthorized {
        t.Errorf("Expected 401, got %d", rr.Code)
    }

    req = httptest.NewRequest("GET", "/", nil)
    rr = httptest.NewRecorder()
    ValidateTeamToken(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        w.WriteHeader(200)
    })).ServeHTTP(rr, req)

    if rr.Code != http.StatusUnauthorized {
        t.Errorf("Expected 401 for missing token, got %d", rr.Code)
    }
}

