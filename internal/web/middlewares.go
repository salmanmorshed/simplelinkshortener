package web

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/salmanmorshed/simplelinkshortener/internal/db"
	"github.com/salmanmorshed/simplelinkshortener/internal/utils"
)

type Middleware func(http.HandlerFunc) http.HandlerFunc

func chainMiddleware(mws ...Middleware) Middleware {
	return func(h http.HandlerFunc) http.HandlerFunc {
		for _, mw := range slices.Backward(mws) {
			h = mw(h)
		}
		return h
	}
}

func CORSMiddleware(allowedOrigins []string) Middleware {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			w.Header().Set("Vary", "Origin")
			if origin != "" && slices.Contains(allowedOrigins, origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Content-Length")
				w.Header().Set("Access-Control-Expose-Headers", "WWW-Authenticate, Content-Type, Content-Length")

				if r.Method == "OPTIONS" {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}

			next(w, r)
		}
	}
}

type ctxAuthState struct {
	User   *db.User
	Scheme string
}

type ctxAuthStateKey struct{}

func TokenAuthMiddleware(store db.Store) Middleware {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")
			if !strings.HasPrefix(header, "Bearer ") {
				next(w, r)
				return
			}
			token := strings.TrimPrefix(header, "Bearer ")
			if token == "" {
				w.Header().Set("WWW-Authenticate", `Bearer realm="Restricted"`)
				writeJSON(w, http.StatusUnauthorized, JD{"error": "invalid authentication credentials"})
				return
			}
			user, err := store.RetrieveUserByToken(r.Context(), token)
			if err != nil {
				w.Header().Set("WWW-Authenticate", `Bearer realm="Restricted"`)
				writeJSON(w, http.StatusUnauthorized, JD{"error": "invalid authentication credentials"})
				return
			}
			state := &ctxAuthState{User: user, Scheme: "bearer"}
			ctx := context.WithValue(r.Context(), ctxAuthStateKey{}, state)
			next(w, r.WithContext(ctx))
		}
	}
}

func BasicAuthMiddleware(store db.Store) Middleware {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			username, password, hasAuth := r.BasicAuth()
			if !hasAuth {
				next(w, r)
				return
			}

			user, err := store.RetrieveUser(r.Context(), username)
			if err != nil || !utils.VerifyPasswordHash(user.PasswordHash, password) {
				w.Header().Set("WWW-Authenticate", `Basic realm="Restricted"`)
				writeJSON(w, http.StatusUnauthorized, JD{"error": "incorrect username and/or password"})
				return
			}

			state := &ctxAuthState{User: user, Scheme: "basic"}
			ctx := context.WithValue(r.Context(), ctxAuthStateKey{}, state)
			next(w, r.WithContext(ctx))
		}
	}
}

func AdminFilterMiddleware() Middleware {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			state, ok := r.Context().Value(ctxAuthStateKey{}).(*ctxAuthState)
			if !ok || state == nil || state.User == nil || !state.User.IsAdmin {
				writeJSON(w, http.StatusForbidden, JD{"error": "user is not admin"})
				return
			}

			next(w, r)
		}
	}
}

type wrappedResponseWriter struct {
	http.ResponseWriter
	status int
}

func (r *wrappedResponseWriter) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func LoggingMiddleware() Middleware {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			rec := &wrappedResponseWriter{ResponseWriter: w, status: http.StatusOK} // default OK
			start := time.Now()
			next(rec, r)
			slog.Info("request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.status,
				"from", r.RemoteAddr,
				"delay", time.Since(start),
			)
		}
	}
}
