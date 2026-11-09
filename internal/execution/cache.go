package execution

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

const traceVersion = "v2"

const cacheTTL = 7 * 24 * time.Hour // TODO VALIDAR SSO

// guarda o trace gzipado por request
type Cache struct {
	rdb *redis.Client
}

func NewCache(addr string) *Cache {
	if addr == "" {
		return nil
	}

	timeout := 200 * time.Millisecond
	return &Cache{rdb: redis.NewClient(&redis.Options{
		Addr:         addr,
		DialTimeout:  timeout,
		ReadTimeout:  timeout,
		WriteTimeout: timeout,
		MaxRetries:   -1,
	})}
}

func Key(r Request) string {
	body, _ := json.Marshal(r)
	sum := sha256.Sum256(body)

	return "trace:" + traceVersion + ":" + hex.EncodeToString(sum[:])
}

// dvolve nil em miss ou erro
func (c *Cache) Get(ctx context.Context, key string) []byte {
	if c == nil {
		return nil
	}

	gz, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil && err != redis.Nil {
		log.Printf("cache get: %v", err)
	}

	return gz
}

func (c *Cache) Set(ctx context.Context, key string, gz []byte) {
	if c == nil {
		return
	}

	if err := c.rdb.Set(ctx, key, gz, cacheTTL).Err(); err != nil {
		log.Printf("cache set: %v", err)
	}
}

func Cacheable(trace []byte) bool {
	return bytes.HasSuffix(trace, []byte(`"cacheable":true}`))
}
