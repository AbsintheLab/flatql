package request

import (
	"container/list"
	"crypto/sha256"
	"sync"
)

// cache is a bounded LRU of validated documents. The key is the document's bytes, which
// the map compares in full, so a crafted collision cannot swap another client's plan. A
// long document is keyed by its sha256 instead, which bounds the memory of the keys.
type cache struct {
	mu    sync.Mutex
	size  int
	items map[string]*list.Element
	order *list.List // front: most recently used
}

type cacheEntry struct {
	key string
	doc *document
}

const maxKey = 4 << 10

func digest(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}

func newCache(size int) *cache {
	return &cache{size: size, items: make(map[string]*list.Element, size), order: list.New()}
}

func (c *cache) get(b []byte) *document {
	if len(b) > maxKey {
		b = digest(b)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.items[string(b)]
	if !ok {
		return nil
	}
	c.order.MoveToFront(e)
	return e.Value.(*cacheEntry).doc
}

// put keeps an existing entry: two goroutines may validate the same document at once,
// and both results are equal.
func (c *cache) put(b []byte, d *document) {
	if len(b) > maxKey {
		b = digest(b)
	}
	key := string(b)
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
