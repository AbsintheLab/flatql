package request

import (
	"container/list"
	"sync"
)

// cache is a bounded LRU of validated documents keyed by sha256 of their bytes.
type cache struct {
	mu    sync.Mutex
	size  int
	items map[[32]byte]*list.Element
	order *list.List // front: most recently used
}

type cacheEntry struct {
	key [32]byte
	doc *document
}

func newCache(size int) *cache {
	return &cache{size: size, items: make(map[[32]byte]*list.Element, size), order: list.New()}
}

func (c *cache) get(key [32]byte) *document {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[key]
	if !ok {
		return nil
	}
	c.order.MoveToFront(e)
	return e.Value.(*cacheEntry).doc
}

// put keeps an existing entry: two goroutines may validate the same document at once,
// and both results are equal.
func (c *cache) put(key [32]byte, d *document) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.items[key]; ok {
		return
	}
	c.items[key] = c.order.PushFront(&cacheEntry{key: key, doc: d})
	if c.order.Len() > c.size {
		oldest := c.order.Back()
		c.order.Remove(oldest)
		delete(c.items, oldest.Value.(*cacheEntry).key)
	}
}
