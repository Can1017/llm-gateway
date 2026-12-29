package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Always-Swiftie/ArkGateway/gateway/internal/balance"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/billing"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/circuitbreaker"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/config"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/observability"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/openai"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/profiling"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/proxy/sse"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/ratelimit"
	"github.com/Always-Swiftie/ArkGateway/gateway/internal/router"
	"github.com/Always-Swiftie/ArkGateway/gateway/store"
)

func main() {
	addr := envOrDefault("GATEWAY_ADDR", ":8080")
	pprofAddr := envOrDefault("GATEWAY_PPROF_ADDR", "")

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
	gatewayLogger := observability.NewJSONLogger(os.Stdout)
	rateLimiter := ratelimit.NewLimiter(redisStore)
	balancePrecheck := balance.NewPrecheck(redisStore)
	circuitRegistry := circuitbreaker.NewRegistry()
	channelRouter := router.New(redisStore, circuitRegistry)
	configSyncHandler := config.NewSyncHandler(channelRouter.Cache(), log.Default())
	configSubscriber := config.NewSubscriber(redisStore, configSyncHandler, log.Default())
	syncCtx, stopConfigSync := context.WithCancel(context.Background())
	defer stopConfigSync()
	go func() {
		if err := configSubscriber.Run(syncCtx); err != nil && err != context.Canceled {
			log.Printf("config sync subscriber stopped: %v", err)
		}
	}()
	injectStreamUsage := strings.EqualFold(os.Getenv("GATEWAY_INJECT_STREAM_USAGE"), "true")
	var streamIdleTimeout time.Duration
	if raw := strings.TrimSpace(os.Getenv("GATEWAY_STREAM_IDLE_TIMEOUT_MS")); raw != "" {
		if ms, err := strconv.Atoi(raw); err == nil && ms > 0 {
			streamIdleTimeout = time.Duration(ms) * time.Millisecond
		}
	}
	sseProxy := sse.NewProxy(sse.Options{
		Router:            channelRouter,
		Circuits:          circuitRegistry,
		Logger:            gatewayLogger,
		RateLimit:         rateLimiter,
		InjectStreamUsage: injectStreamUsage,
		StreamIdleTimeout: streamIdleTimeout,
	})

	billingCfg := billing.LoadConfigFromEnv()
	billingEmitter, err := billing.NewEmitter(billingCfg, gatewayLogger)
	if err != nil {
		log.Printf("kafka billing producer unavailable, falling back to local log: %v", err)
		billingEmitter = billing.NewEmitterWithProducer(
			billing.NewLogFallbackProducer(gatewayLogger),
			gatewayLogger,
			billingCfg.MaxRetries,
		)
	}
	defer func() {
		if err := billingEmitter.Close(); err != nil {
			log.Printf("billing emitter close: %v", err)
		}
	}()

	mux.HandleFunc("POST /v1/chat/completions", openai.NewHandler(
		gatewayLogger,
		redisStore,
		rateLimiter,
		balancePrecheck,
		channelRouter,
		sseProxy,
		billingEmitter,
	).ChatCompletions)

	pprofCtx, stopPprof := context.WithCancel(context.Background())
	defer stopPprof()
	if pprofAddr != "" {
		go func() {
			if err := profiling.Run(pprofCtx, pprofAddr); err != nil {
				log.Printf("pprof server: %v", err)
			}
		}()
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    1 << 20,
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
	stopConfigSync()
	stopPprof()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("gateway shutdown: %v", err)
	}
	sseProxy.CloseIdleConnections()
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
