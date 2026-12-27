// Package cache provides site-scoped Redis hashes with request-local reuse.
package cache

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// Open configures the site's cache connection independently of the realtime queue.
func Open(redisURL string) (*redis.Client, error) {
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, errors.New("invalid Redis cache URL")
	}
	options.DialTimeout = 150 * time.Millisecond
	options.ReadTimeout = 150 * time.Millisecond
	options.WriteTimeout = 150 * time.Millisecond
	options.MaxRetries = -1
	options.ContextTimeoutEnabled = true
	return redis.NewClient(options), nil
}

// RedisWrapper binds a shared connection to one site's database namespace.
type RedisWrapper struct {
	client *redis.Client
	prefix string
}

// Bind reads the namespace from the same database the service authorizes against.
func Bind(ctx context.Context, db *sql.DB, client *redis.Client) (*RedisWrapper, error) {
	if db == nil || client == nil {
		return nil, errors.New("Redis cache requires a database and client")
	}
	var database string
	if err := db.QueryRowContext(ctx, "SELECT current_database()").Scan(&database); err != nil {
		return nil, err
	}
	return &RedisWrapper{client: client, prefix: database + "|"}, nil
}

// RunSiteScript runs a caller-owned atomic script with site-prefixed hash names.
func (cache *RedisWrapper) RunSiteScript(ctx context.Context, script *redis.Script, hashes []string, args ...any) (int, error) {
	if cache == nil || cache.client == nil || script == nil || len(hashes) == 0 {
		return 0, errors.New("invalid site cache script")
	}
	keys := make([]string, len(hashes))
	for i, hash := range hashes {
		keys[i] = cache.prefix + hash
	}
	lookup, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	result, err := script.Run(lookup, cache.client, keys, args...).Int()
	if err != nil {
		// Existing cache wrappers treat unavailable Redis as a cache miss.
		return 0, nil
	}
	return result, nil
}

type requestKey struct{}
type hashField struct {
	*RedisWrapper
	name, field string
}

// WithRequestCache gives one request a local copy of the Redis fields it uses.
func WithRequestCache(ctx context.Context) context.Context {
	return context.WithValue(ctx, requestKey{}, &sync.Map{})
}

// HGet checks the request cache before Redis. An unavailable cache is a miss.
func (cache *RedisWrapper) HGet(ctx context.Context, name, field string) string {
	key := hashField{cache, name, field}
	local, _ := ctx.Value(requestKey{}).(*sync.Map)
	if local != nil {
		if value, ok := local.Load(key); ok {
			return value.(string)
		}
	}
	lookup, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	value, err := cache.client.HGet(lookup, cache.prefix+name, field).Result()
	if err != nil {
		return ""
	}
	if local != nil {
		local.Store(key, value)
	}
	return value
}

// HSet stores a hash field locally and attempts to share it with other processes.
func (cache *RedisWrapper) HSet(ctx context.Context, name, field, value string) {
	if local, ok := ctx.Value(requestKey{}).(*sync.Map); ok {
		local.Store(hashField{cache, name, field}, value)
	}
	write, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	_ = cache.client.HSet(write, cache.prefix+name, field, value).Err()
}

// HDel evicts a hash field from the request and shared caches.
func (cache *RedisWrapper) HDel(ctx context.Context, name, field string) {
	if local, ok := ctx.Value(requestKey{}).(*sync.Map); ok {
		local.Delete(hashField{cache, name, field})
	}
	remove, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	_ = cache.client.HDel(remove, cache.prefix+name, field).Err()
}
