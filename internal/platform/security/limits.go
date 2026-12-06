package security

import (
	"context"
	"crypto/rand"
	"strconv"
	"time"

	"csu-teamup/internal/shared"
)

type Limiter struct {
	Redis  ScriptRunner
	Cipher Cipher
}
type ScriptRunner interface {
	Eval(context.Context, string, []string, []string) (int64, error)
}

const slidingWindow = `
local t = redis.call('TIME')
local now = tonumber(t[1])*1000 + math.floor(tonumber(t[2])/1000)
local window = tonumber(ARGV[1])
redis.call('ZREMRANGEBYSCORE', KEYS[1], 0, now-window)
if redis.call('ZCARD',KEYS[1]) >= tonumber(ARGV[2]) then
 local item = redis.call('ZRANGE',KEYS[1],0,0,'WITHSCORES')
 return math.ceil((tonumber(item[2])+window-now)/1000)
end
redis.call('ZADD',KEYS[1],now,ARGV[3])
redis.call('PEXPIRE',KEYS[1],window)
return 0
`

func (s Limiter) Limit(ctx context.Context, key string, window time.Duration, limit int) error {
	delay, err := s.Redis.Eval(ctx, slidingWindow, []string{"teamup:limit:" + s.Cipher.Digest(key)}, []string{shared.Number(window.Milliseconds()), strconv.Itoa(limit), rand.Text()})
	if err != nil {
		return shared.ErrUnavailable
	}
	if delay > 0 {
		return &shared.Error{Status: 429, Code: "rate_limited", Retry: delay}
	}
	return nil
}
