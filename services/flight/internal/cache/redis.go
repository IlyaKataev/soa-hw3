package cache

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

type Client struct {
	rdb       redis.UniversalClient
	flightTTL time.Duration
	searchTTL time.Duration
}

func New(mode, addr, sentinelAddrs, masterName string, flightTTL, searchTTL time.Duration) *Client {
	var rdb redis.UniversalClient
	if mode == "sentinel" {
		addrs := strings.Split(sentinelAddrs, ",")
		rdb = redis.NewFailoverClient(&redis.FailoverOptions{
			MasterName:    masterName,
			SentinelAddrs: addrs,
		})
	} else {
		rdb = redis.NewClient(&redis.Options{Addr: addr})
	}
	return &Client{rdb: rdb, flightTTL: flightTTL, searchTTL: searchTTL}
}

func (c *Client) Close() error {
	return c.rdb.Close()
}

// ── Flight cache ──────────────────────────────────────────────────────────────

func flightKey(id string) string { return "flight:" + id }

func (c *Client) GetFlight(ctx context.Context, id string) ([]byte, bool) {
	val, err := c.rdb.Get(ctx, flightKey(id)).Bytes()
	if err != nil {
		log.Printf("CACHE MISS flight:%s", id)
		return nil, false
	}
	log.Printf("CACHE HIT  flight:%s", id)
	return val, true
}

func (c *Client) SetFlight(ctx context.Context, id string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	c.rdb.Set(ctx, flightKey(id), b, c.flightTTL)
	log.Printf("CACHE SET  flight:%s ttl=%s", id, c.flightTTL)
}

func (c *Client) DeleteFlight(ctx context.Context, id string) {
	c.rdb.Del(ctx, flightKey(id))
}

// ── Search cache ──────────────────────────────────────────────────────────────

func searchKey(origin, destination, date string) string {
	return fmt.Sprintf("search:%s:%s:%s", origin, destination, date)
}

func (c *Client) GetSearch(ctx context.Context, origin, destination, date string) ([]byte, bool) {
	key := searchKey(origin, destination, date)
	val, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		log.Printf("CACHE MISS %s", key)
		return nil, false
	}
	log.Printf("CACHE HIT  %s", key)
	return val, true
}

func (c *Client) SetSearch(ctx context.Context, origin, destination, date string, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		return
	}
	key := searchKey(origin, destination, date)
	c.rdb.Set(ctx, key, b, c.searchTTL)
	log.Printf("CACHE SET  %s ttl=%s", key, c.searchTTL)
}

// InvalidateSearch deletes all search:* keys (used after mutations).
func (c *Client) InvalidateSearch(ctx context.Context) {
	var cursor uint64
	for {
		keys, next, err := c.rdb.Scan(ctx, cursor, "search:*", 100).Result()
		if err != nil {
			break
		}
		if len(keys) > 0 {
			c.rdb.Del(ctx, keys...)
		}
		cursor = next
		if cursor == 0 {
			break
		}
	}
}
