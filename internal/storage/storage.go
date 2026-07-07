package storage

import "time"

// Storer is the strategy interface for rate limiter persistence.
// Swap implementations (Redis, in-memory, etc.) without changing limiter logic.
type Storer interface {
	IsBlocked(key string) (bool, error)
	Increment(key string, expiry time.Duration) (int64, error)
	Block(key string, duration time.Duration) error
}
