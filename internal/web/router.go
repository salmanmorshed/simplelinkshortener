package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/salmanmorshed/intstrcodec"

	"github.com/salmanmorshed/simplelinkshortener/internal/cfg"
	"github.com/salmanmorshed/simplelinkshortener/internal/db"
)

func SetupRouter(rootCtx context.Context, conf *cfg.Config, store db.Store, codec *intstrcodec.Codec) func() error {
	handler := Handler{conf, store, codec}

	apiCommon := chainMiddleware(CORSMiddleware(conf.Server.CORSOrigins))
	authedOnly := chainMiddleware(apiCommon, BasicAuthMiddleware(store))
	adminOnly := chainMiddleware(authedOnly, AdminFilterMiddleware())

	mux := http.NewServeMux()
	cache := setupLinkCache(rootCtx, conf, store)

	mux.HandleFunc("GET /{$}", handler.OpenHomePage())
	mux.HandleFunc("GET /{id}", handler.OpenShortLink(cache))

	mux.HandleFunc("GET /api", apiCommon(handler.APIVersion()))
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
		fmt.Println("Serving server at:", address)

		srv := &http.Server{
			Addr:              address,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       60 * time.Second,
			MaxHeaderBytes:    8 << 10,
		}

		if !conf.Server.UseTLS {
			return srv.ListenAndServe()
		}
		return srv.ListenAndServeTLS(conf.Server.TLSCertificate, conf.Server.TLSPrivateKey)
	}
}

func setupLinkCache(ctx context.Context, conf *cfg.Config, store db.Store) *linkCache {
	if !conf.Server.UseCache {
		return nil
	}
	return newLinkCache(
		ctx,
		cacheConfig{
			Capacity: conf.Server.CacheCapacity,
			FlushFunc: func(flushCtx context.Context, hits map[uint]uint) {
				for key, val := range hits {
					store.IncrementVisits(flushCtx, key, val) // TODO: optimize SQL for batch
				}
			},
		})
}
