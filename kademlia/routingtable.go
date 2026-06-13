package kademlia

import (
	"sort"
	"sync"
)

type RoutingTable struct {
	mu      sync.RWMutex
	self    NodeID
	buckets [IDBits]*KBucket
}

func NewRoutingTable(self NodeID) *RoutingTable {
	rt := &RoutingTable{self: self}
	for i := range rt.buckets {
		rt.buckets[i] = NewKBucket()
	}
	return rt
}

func (rt *RoutingTable) Update(c Contact) {
	cpl := rt.self.Cpl(c.ID)
	if cpl >= IDBits {
		return
	}
	rt.buckets[cpl].Update(c)
}

func (rt *RoutingTable) selfBucket(cpl int) *KBucket {
	return rt.buckets[cpl]
}

func (rt *RoutingTable) FindClosest(target NodeID, n int) []Contact {
	if n > K {
		n = K
	}

	seen := make(map[NodeID]bool)
	result := make([]Contact, 0, n)

	cpl := rt.self.Cpl(target)

	rt.mu.RLock()

	walkOrder := make([]int, 0, IDBits+1)
	walkOrder = append(walkOrder, cpl)
	for off := 1; off <= IDBits; off++ {
		if cpl-off >= 0 {
			walkOrder = append(walkOrder, cpl-off)
		}
		if cpl+off < IDBits {
			walkOrder = append(walkOrder, cpl+off)
		}
	}

	for _, idx := range walkOrder {
		if idx < 0 || idx >= IDBits {
			continue
		}
		for _, c := range rt.buckets[idx].GetAll() {
			if !seen[c.ID] {
				seen[c.ID] = true
				result = append(result, c)
			}
		}
	}

	rt.mu.RUnlock()

	sort.Slice(result, func(i, j int) bool {
		di := target.Xor(result[i].ID)
		dj := target.Xor(result[j].ID)
		return di.Less(dj)
	})

	if len(result) > n {
		result = result[:n]
	}

	return result
}

func (rt *RoutingTable) Remove(id NodeID) {
	cpl := rt.self.Cpl(id)
	rt.buckets[cpl].Remove(id)
}

func (rt *RoutingTable) Contains(id NodeID) bool {
	cpl := rt.self.Cpl(id)
	return rt.buckets[cpl].Contains(id)
}

func (rt *RoutingTable) Size() int {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	total := 0
	for _, b := range rt.buckets {
		total += b.Len()
	}
	return total
}
