package main

import (
	"fmt"
	"log"
	"net/http"

	"github.com/renamrgb/go-expert-rate-limiter/internal/config"
	"github.com/renamrgb/go-expert-rate-limiter/internal/limiter"
	"github.com/renamrgb/go-expert-rate-limiter/internal/middleware"
	"github.com/renamrgb/go-expert-rate-limiter/internal/storage"
)

func main() {
	cfg := config.Load()

	redisStorage, err := storage.NewRedisStorage(cfg.RedisHost, cfg.RedisPort, cfg.RedisPassword)
	if err != nil {
		log.Fatalf("Redis connection failed: %v", err)
	}

	l := limiter.New(redisStorage, cfg.BlockDurationSeconds)
	rl := middleware.NewRateLimiter(l, cfg.MaxRequestsPerSecondIP, cfg.MaxRequestsPerSecondToken)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "OK")
	})

	log.Printf("Server listening on :8080 (IP limit: %d req/s, Token limit: %d req/s, Block: %ds)",
		cfg.MaxRequestsPerSecondIP, cfg.MaxRequestsPerSecondToken, cfg.BlockDurationSeconds)

	if err := http.ListenAndServe(":8080", rl.Middleware(mux)); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
