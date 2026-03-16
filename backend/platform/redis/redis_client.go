package redis

import (
	goredis "github.com/redis/go-redis/v9"
)

// NewClient returns a configured Redis client.
func NewClient(addr string) *goredis.Client {
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	return goredis.NewClient(&goredis.Options{
		Addr: addr,
	})
}

