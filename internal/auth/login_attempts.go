package auth

import (
	"context"

	"emerald/internal/cache"

	"github.com/redis/go-redis/v9"
)

const loginAttemptLua = `
local count_hash = KEYS[1]
local time_hash = KEYS[2]
local failed = ARGV[1] == '1'
local limit = tonumber(ARGV[2])
local window = tonumber(ARGV[3])
local now = redis.call('TIME')
local second = tonumber(now[1]) + tonumber(now[2]) / 1000000
local blocked = false
for index = 4, #ARGV do
  local field = ARGV[index]
  local first = tonumber(redis.call('HGET', time_hash, field))
  local count = tonumber(redis.call('HGET', count_hash, field)) or 0
  if limit > 0 and first and second - first < window and count > limit then blocked = true end
end
if blocked then return 1 end
for index = 4, #ARGV do
  local field = ARGV[index]
  if failed then
    local first = tonumber(redis.call('HGET', time_hash, field))
    local count = tonumber(redis.call('HGET', count_hash, field)) or 0
    if not first or second - first >= window then first = string.format('%.6f', second); count = 0 end
    redis.call('HSET', time_hash, field, first)
    redis.call('HSET', count_hash, field, count + 1)
  else
    redis.call('HDEL', time_hash, field)
    redis.call('HDEL', count_hash, field)
  end
end
return 0
`

var clearLoginAttempts = redis.NewScript(`return redis.call('DEL', KEYS[1], KEYS[2])`)
var loginAttemptScript = redis.NewScript(loginAttemptLua)

const (
	loginFailedCountHash = "login_failed_count"
	loginFailedTimeHash  = "login_failed_time"
	loginDefaultWindow   = 300
)

// LoginAttemptTracker keeps Frappe-compatible failure counters in the bound site's Redis namespace.
type LoginAttemptTracker struct {
	cache *cache.RedisWrapper
}

// NewLoginAttemptTracker binds attempt state to the same database namespace as the login manager.
func NewLoginAttemptTracker(cache *cache.RedisWrapper) *LoginAttemptTracker {
	if cache == nil {
		return nil
	}
	return &LoginAttemptTracker{cache: cache}
}

// Clear removes only the bound site's login counters and timestamps.
func (tracker *LoginAttemptTracker) Clear(ctx context.Context) {
	_, _ = tracker.cache.RunSiteScript(ctx, clearLoginAttempts, []string{loginFailedCountHash, loginFailedTimeHash})
}

// apply checks both prior counts before changing either. Nonpositive limits
// disable blocking while retaining failure counting and successful resets.
// The disabled-limit fallback keeps those counters in the default 300-second window.
func (tracker *LoginAttemptTracker) apply(ctx context.Context, address, account string, failed bool, settings loginAttemptSettings) (bool, error) {
	if tracker == nil || tracker.cache == nil {
		return false, nil
	}
	fields := []string{address}
	if account != "" {
		fields = append(fields, account)
	}
	window := settings.delay
	if settings.limit <= 0 {
		window = loginDefaultWindow
	}
	args := []any{0, settings.limit, window}
	if failed {
		args[0] = 1
	}
	for _, field := range fields {
		if field != "" {
			args = append(args, field)
		}
	}
	if len(args) == 3 {
		return false, nil
	}
	result, err := tracker.cache.RunSiteScript(ctx, loginAttemptScript, []string{loginFailedCountHash, loginFailedTimeHash}, args...)
	return result == 1, err
}
