package web

import (
	"container/list"
	"context"
	"log/slog"
	"sync"
	"time"
)

var CacheWG sync.WaitGroup

type cacheFlushFunc func(ctx context.Context, hits map[int64]int64) error

type cacheConfig struct {
	Capacity   int
	TTL        time.Duration
	FlushCycle time.Duration
	FlushFunc  cacheFlushFunc
}

type cacheEntry struct {
	key     string
	url     string
	dbId    int64
	expires time.Time
}

type linkCache struct {
	cfg cacheConfig

	entries map[string]*list.Element
	lru     *list.List
	visits  map[int64]int64

	mu sync.Mutex
}

func newLinkCache(ctx context.Context, cfg cacheConfig) *linkCache {
	if cfg.Capacity <= 0 {
		cfg.Capacity = 100
	}
	if cfg.TTL <= 0 {
		cfg.TTL = time.Hour
	}
	if cfg.FlushCycle <= 0 {
		cfg.FlushCycle = time.Minute
	}

	c := &linkCache{
		cfg:     cfg,
		entries: make(map[string]*list.Element),
		lru:     list.New(),
		visits:  make(map[int64]int64),
	}

	CacheWG.Add(1)
	go c.flushLoop(ctx)
	return c
}

func (c *linkCache) Get(key string) (url string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	el, ok := c.entries[key]
	if !ok {
		return "", false
	}
	e := el.Value.(*cacheEntry)
	if !e.expires.IsZero() && time.Now().After(e.expires) {
		c.removeLocked(el)
		return "", false
	}
	c.lru.MoveToFront(el)
	c.visits[e.dbId]++
	return e.url, true
}

func (c *linkCache) Set(key string, linkID int64, url string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if el, ok := c.entries[key]; ok {
		c.removeLocked(el)
	}
	e := &cacheEntry{key: key, dbId: linkID, url: url}
	if c.cfg.TTL > 0 {
		e.expires = time.Now().Add(c.cfg.TTL)
	}

	c.entries[key] = c.lru.PushFront(e)
	for c.lru.Len() > c.cfg.Capacity {
		c.removeLocked(c.lru.Back())
	}

	c.visits[linkID]++
}

func (c *linkCache) Remove(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.entries[key]; ok {
		c.removeLocked(el)
	}
}

func (c *linkCache) removeLocked(el *list.Element) {
	delete(c.entries, el.Value.(*cacheEntry).key)
	c.lru.Remove(el)
}

func (c *linkCache) flushLoop(ctx context.Context) {
	defer CacheWG.Done()

	t := time.NewTicker(c.cfg.FlushCycle)
	defer t.Stop()

	for {
		select {
		case <-t.C:
			c.flush()
		case <-ctx.Done():
			c.flush()
			return
		}
	}
}

func (c *linkCache) flush() {
	c.mu.Lock()
	if len(c.visits) == 0 {
		c.mu.Unlock()
		return
	}
	batch := c.visits
	c.visits = make(map[int64]int64)
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.cfg.FlushFunc(ctx, batch); err != nil {
		slog.Error("cache flush failed", "err", err, "links", len(batch))
	}
}
