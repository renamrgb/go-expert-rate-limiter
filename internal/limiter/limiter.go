package limiter

import (
	"time"

	"github.com/renamrgb/go-expert-rate-limiter/internal/storage"
)

// Limiter contains the rate limiting business logic, decoupled from HTTP and storage.
type Limiter struct {
	storage       storage.Storer
	blockDuration time.Duration
}

func New(store storage.Storer, blockDurationSeconds int) *Limiter {
	return &Limiter{
		storage:       store,
		blockDuration: time.Duration(blockDurationSeconds) * time.Second,
	}
}

// IsAllowed checks whether a request identified by key is within the given limit.
// Returns false when the client is already blocked or when this request exceeds the limit.
// Exceeding the limit triggers a block for the configured duration.
func (l *Limiter) IsAllowed(key string, limit int) (bool, error) {
	blocked, err := l.storage.IsBlocked(key)
	if err != nil {
		return false, err
	}
	if blocked {
		return false, nil
	}

	count, err := l.storage.Increment(key, time.Second)
	if err != nil {
		return false, err
	}

	if int(count) > limit {
		if err := l.storage.Block(key, l.blockDuration); err != nil {
			return false, err
		}
		return false, nil
	}

	return true, nil
}
