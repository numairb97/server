package linkb

import (
	"sync"
	"time"
)

type dedupeEntry struct {
	messageID string
	expiresAt time.Time
}

type DedupeCache struct {
	mu      sync.RWMutex
	entries map[string]dedupeEntry
}

func NewDedupeCache() *DedupeCache {
	cache := &DedupeCache{
		entries: make(map[string]dedupeEntry),
	}
	go cache.cleanupLoop()
	return cache
}

func (c *DedupeCache) makeKey(topic, dedupeKey string) string {
	return topic + ":" + dedupeKey
}

func (c *DedupeCache) CheckDuplicate(topic, dedupeKey string) (string, bool) {
	if dedupeKey == "" {
		return "", false
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	key := c.makeKey(topic, dedupeKey)
	entry, exists := c.entries[key]

	if !exists {
		return "", false
	}

	if time.Now().After(entry.expiresAt) {
		return "", false
	}

	return entry.messageID, true
}

func (c *DedupeCache) Store(topic, dedupeKey, messageID string, ttlSeconds int) {
	if dedupeKey == "" {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	key := c.makeKey(topic, dedupeKey)
	c.entries[key] = dedupeEntry{
		messageID: messageID,
		expiresAt: time.Now().Add(time.Duration(ttlSeconds) * time.Second),
	}
}

func (c *DedupeCache) cleanup() {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := time.Now()
	for key, entry := range c.entries {
		if now.After(entry.expiresAt) {
			delete(c.entries, key)
		}
	}
}

func (c *DedupeCache) cleanupLoop() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		c.cleanup()
	}
}
