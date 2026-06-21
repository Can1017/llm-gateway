package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/balance"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/openai"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
	"github.com/Always-Swiftie/ArkGateway/gateway/store"
)

func main() {
	addr := envOrDefault("GATEWAY_ADDR", ":8080")

	redisStore, err := store.NewRedisFromEnv()
	if err != nil {
		log.Fatalf("redis store: %v", err)
	}
	defer func() {
		if err := redisStore.Close(); err != nil {
			log.Printf("redis close: %v", err)
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("GET /ready", readyHandler)
	rateLimiter := ratelimit.NewLimiter(redisStore)
	balancePrecheck := balance.NewPrecheck(redisStore)
	circuitRegistry := circuitbreaker.NewRegistry()
	channelRouter := router.New(redisStore, circuitRegistry)
	sseProxy := sse.NewProxy(sse.Options{
		Router:   channelRouter,
		Circuits: circuitRegistry,
		Logger:   log.Default(),
	})
	mux.HandleFunc("POST /v1/chat/completions", openai.NewHandler(log.Default(), redisStore, rateLimiter, balancePrecheck, channelRouter, sseProxy).ChatCompletions)

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("gateway listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("gateway server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("gateway shutdown: %v", err)
	}
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service": "gateway",
		"status":  "ok",
	})
}

func readyHandler(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service": "gateway",
		"status":  "ready",
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
