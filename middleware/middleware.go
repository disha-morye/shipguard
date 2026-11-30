package middleware

import "net/http"

func ValidateTeamToken(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        token := r.Header.Get("X-Team-Token")
        if token == "" {
            http.Error(w, "missing token", http.StatusUnauthorized)
            return
        }
        if token != "abc123" {
            http.Error(w, "invalid token", http.StatusUnauthorized)
            return
        }
        next.ServeHTTP(w, r)
    })
}

