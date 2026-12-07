package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/salmanmorshed/intstrcodec"

	"github.com/salmanmorshed/simplelinkshortener/internal/cfg"
	"github.com/salmanmorshed/simplelinkshortener/internal/db"
)

func SetupRouter(rootCtx context.Context, conf *cfg.Config, store db.Store, codec *intstrcodec.Codec) func() error {
	handler := Handler{conf, store, codec}

	apiCommon := chainMiddleware(RateLimiterMiddleware(rootCtx, conf), LoggingMiddleware())
	if conf.Server.UseCORS {
		apiCommon = chainMiddleware(apiCommon, CORSMiddleware(conf.Server.CORSOrigins))
	}
	authedOnly := chainMiddleware(apiCommon, TokenAuthMiddleware(store), BasicAuthMiddleware(store))
	adminOnly := chainMiddleware(authedOnly, AdminFilterMiddleware())

	mux := http.NewServeMux()
	cache := setupLinkCache(rootCtx, conf, store)

	mux.HandleFunc("GET /{$}", handler.OpenHomePage())
	mux.HandleFunc("GET /{id}", handler.OpenShortLink(cache))

	mux.HandleFunc("GET /api", apiCommon(handler.APIVersion()))
	mux.HandleFunc("POST /api/login", apiCommon(handler.Login()))
	mux.HandleFunc("POST /api/logout", authedOnly(handler.Logout()))

	mux.HandleFunc("GET /api/links", authedOnly(handler.LinkList()))
	mux.HandleFunc("POST /api/links", authedOnly(handler.LinkCreate()))
	mux.HandleFunc("GET /api/links/{id}", authedOnly(handler.LinkDetails()))
	mux.HandleFunc("DELETE /api/links/{id}", authedOnly(handler.LinkDelete(cache)))

	mux.HandleFunc("GET /api/users", adminOnly(handler.UserList()))
	mux.HandleFunc("POST /api/users", adminOnly(handler.UserCreate()))
	mux.HandleFunc("GET /api/users/{username}", adminOnly(handler.UserDetailsOrEdit()))
	mux.HandleFunc("PATCH /api/users/{username}", adminOnly(handler.UserDetailsOrEdit()))
	mux.HandleFunc("DELETE /api/users/{username}", adminOnly(handler.UserDelete()))

	return func() error {
		address := fmt.Sprintf("%s:%d", conf.Server.Host, conf.Server.Port)

		srv := &http.Server{
			Addr:              address,
			MaxHeaderBytes:    8 << 10,
			Handler:           http.MaxBytesHandler(mux, 4<<10),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       60 * time.Second,
		}

		slog.Info("serving", "addr", address, "tls", conf.Server.UseTLS)
		defer slog.Info("stopped")
		if conf.Server.UseTLS {
			return srv.ListenAndServeTLS(conf.Server.TLSCertificate, conf.Server.TLSPrivateKey)
		}
		return srv.ListenAndServe()
	}
}

func setupLinkCache(ctx context.Context, conf *cfg.Config, store db.Store) *linkCache {
	if !conf.Server.UseCache {
		return nil
	}
	return newLinkCache(
		ctx,
		cacheConfig{
			Capacity:   conf.Server.CacheCapacity,
			TTL:        time.Duration(conf.Server.CacheTTL) * time.Second,
			FlushCycle: time.Duration(conf.Server.CacheFlushCycle) * time.Second,
			FlushFunc:  store.IncrementVisits,
		})
}
