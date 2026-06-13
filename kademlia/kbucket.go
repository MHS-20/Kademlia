package kademlia

import (
	"sync"
	"time"
)

type BucketEntry struct {
	Contact  Contact
	LastSeen time.Time
}

type KBucket struct {
	mu      sync.RWMutex
	entries []*BucketEntry
}

func NewKBucket() *KBucket {
	return &KBucket{}
}

func (kb *KBucket) Len() int {
	kb.mu.RLock()
	defer kb.mu.RUnlock()
	return len(kb.entries)
}

func (kb *KBucket) IsFull() bool {
	kb.mu.RLock()
	defer kb.mu.RUnlock()
	return len(kb.entries) >= K
}

func (kb *KBucket) Update(c Contact) {
	kb.mu.Lock()
	defer kb.mu.Unlock()

	now := time.Now()

	for _, e := range kb.entries {
		if e.Contact.ID == c.ID {
			e.LastSeen = now
			e.Contact.Addr = c.Addr
			return
		}
	}

	if len(kb.entries) < K {
		kb.entries = append(kb.entries, &BucketEntry{Contact: c, LastSeen: now})
		return
	}

	oldest := 0
	for i := 1; i < len(kb.entries); i++ {
		if kb.entries[i].LastSeen.Before(kb.entries[oldest].LastSeen) {
			oldest = i
		}
	}

	if time.Since(kb.entries[oldest].LastSeen) > evictAfter {
		kb.entries[oldest] = &BucketEntry{Contact: c, LastSeen: now}
	}
}

func (kb *KBucket) GetAll() []Contact {
	kb.mu.RLock()
	defer kb.mu.RUnlock()

	out := make([]Contact, len(kb.entries))
	for i, e := range kb.entries {
		out[i] = e.Contact
	}
	return out
}

func (kb *KBucket) Remove(id NodeID) {
	kb.mu.Lock()
	defer kb.mu.Unlock()

	for i, e := range kb.entries {
		if e.Contact.ID == id {
			kb.entries = append(kb.entries[:i], kb.entries[i+1:]...)
			return
		}
	}
}

func (kb *KBucket) Contains(id NodeID) bool {
	kb.mu.RLock()
	defer kb.mu.RUnlock()

	for _, e := range kb.entries {
		if e.Contact.ID == id {
			return true
		}
	}
	return false
}

const evictAfter = 5 * time.Minute
