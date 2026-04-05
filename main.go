package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/csmith/envflag/v2"
	"github.com/csmith/middleware"
	"github.com/csmith/slogflags"
)

var (
	listenAddr = flag.String("listen", ":8080", "Address to listen on")
	frontend   = flag.String("frontend-url", "http://puzzad-frontend:3000", "Frontend service URL")
	wom        = flag.String("wom-url", "http://puzzad-wom:8090", "Wise Old Man service URL")
)

func main() {
	envflag.Parse()
	_ = slogflags.Logger(slogflags.WithSetDefault(true))

	frontendURL, err := url.Parse(*frontend)
	if err != nil {
		slog.Error("invalid frontend URL", "error", err)
		os.Exit(1)
	}
	womURL, err := url.Parse(*wom)
	if err != nil {
		slog.Error("invalid wom URL", "error", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.Handle("/wom/", httputil.NewSingleHostReverseProxy(womURL))
	mux.Handle("/api/", httputil.NewSingleHostReverseProxy(womURL))
	mux.Handle("/_/", httputil.NewSingleHostReverseProxy(womURL))
	mux.Handle("/", httputil.NewSingleHostReverseProxy(frontendURL))

	handler := middleware.Chain(
		middleware.WithMiddleware(
			middleware.Recover(),
			middleware.Headers(
				middleware.WithHeader("Access-Control-Allow-Origin", "*"),
				middleware.WithHeader("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS"),
				middleware.WithHeader("Access-Control-Allow-Headers", "Accept, Content-Type, Content-Length, Authorization"),
			),
		),
	)(mux)

	srv := &http.Server{Addr: *listenAddr, Handler: handler}

	go func() {
		slog.Info("starting server", "listen", *listenAddr, "frontend", *frontend, "wom", *wom)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	slog.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		slog.Error("shutdown error", "error", err)
	}
	slog.Info("server stopped")
}
