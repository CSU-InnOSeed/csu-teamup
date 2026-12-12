package platform

import (
	"context"

	"github.com/redis/rueidis"
)

type Redis struct{ Client rueidis.Client }

func OpenRedis(url string) (*Redis, error) {
	options, err := rueidis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client, err := rueidis.NewClient(options)
	if err != nil {
		return nil, err
	}
	return &Redis{Client: client}, nil
}

func (r *Redis) Eval(ctx context.Context, source string, keys, args []string) (int64, error) {
	return rueidis.NewLuaScript(source).Exec(ctx, r.Client, keys, args).AsInt64()
}

func (r *Redis) Get(ctx context.Context, key string) (string, error) {
	result, err := r.Client.Do(ctx, r.Client.B().Get().Key(key).Build()).ToString()
	if rueidis.IsRedisNil(err) {
		return "", nil
	}
	return result, err
}

func (r *Redis) Set(ctx context.Context, key, val string, ttlSeconds int64) error {
	return r.Client.Do(ctx, r.Client.B().Set().Key(key).Value(val).ExSeconds(ttlSeconds).Build()).Error()
}

func (r *Redis) Delete(ctx context.Context, key string) error {
	return r.Client.Do(ctx, r.Client.B().Del().Key(key).Build()).Error()
}

// Take atomically reads and removes a key. It is used for one-time
// credentials such as the chat WebSocket ticket.
func (r *Redis) Take(ctx context.Context, key string) (string, error) {
	result, err := r.Client.Do(ctx, r.Client.B().Getdel().Key(key).Build()).ToString()
	if rueidis.IsRedisNil(err) {
		return "", nil
	}
	return result, err
}

func (r *Redis) Ping(ctx context.Context) error {
	return r.Client.Do(ctx, r.Client.B().Ping().Build()).Error()
}
