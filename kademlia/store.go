package kademlia

import "sync"

type Store interface {
	Put(key NodeID, value []byte)
	Get(key NodeID) ([]byte, bool)
	Remove(key NodeID)
	Keys() []NodeID
}

type MemoryStore struct {
	mu   sync.RWMutex
	data map[NodeID][]byte
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{data: make(map[NodeID][]byte)}
}

func (s *MemoryStore) Put(key NodeID, value []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	val := make([]byte, len(value))
	copy(val, value)
	s.data[key] = val
}

func (s *MemoryStore) Get(key NodeID) ([]byte, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	val, ok := s.data[key]
	if !ok {
		return nil, false
	}
	out := make([]byte, len(val))
	copy(out, val)
	return out, true
}

func (s *MemoryStore) Remove(key NodeID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.data, key)
}

func (s *MemoryStore) Keys() []NodeID {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]NodeID, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	return keys
}
