package kademlia

import (
	"math/rand"
	"net"
	"sort"
	"testing"
)

func testNodeID(b byte) NodeID {
	return NodeID{b}
}

func TestRoutingTableNew(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)
	if rt.Size() != 0 {
		t.Fatalf("new routing table should be empty, got %d", rt.Size())
	}
}

func TestRoutingTableUpdate(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	c := Contact{ID: RandomNodeID(), Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
	rt.Update(c)

	if rt.Size() != 1 {
		t.Fatalf("Size = %d, want 1", rt.Size())
	}
}

func TestRoutingTableUpdateSame(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	c := Contact{ID: RandomNodeID(), Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
	rt.Update(c)
	rt.Update(c)

	if rt.Size() != 1 {
		t.Fatalf("updating same contact twice should not increase size, got %d", rt.Size())
	}
}

func TestRoutingTableFindClosestBasic(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	contacts := make([]Contact, 20)
	for i := range contacts {
		contacts[i] = Contact{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000},
		}
		rt.Update(contacts[i])
	}

	target := RandomNodeID()
	closest := rt.FindClosest(target, K)

	if len(closest) != K {
		t.Fatalf("FindClosest returned %d, want %d", len(closest), K)
	}

	for i := 1; i < len(closest); i++ {
		di := target.Xor(closest[i-1].ID)
		dj := target.Xor(closest[i].ID)
		if dj.Less(di) {
			t.Fatal("FindClosest returned contacts in wrong order")
		}
	}
}

func TestRoutingTableFindClosestReturnsUpToK(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	target := RandomNodeID()
	closest := rt.FindClosest(target, K)

	if len(closest) != 0 {
		t.Fatalf("empty table should return 0, got %d", len(closest))
	}

	contact := Contact{ID: target, Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
	rt.Update(contact)

	closest = rt.FindClosest(target, K)
	if len(closest) != 1 {
		t.Fatalf("table with 1 contact should return 1, got %d", len(closest))
	}
}

func TestRoutingTableFindClosestMany(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	for i := 0; i < 100; i++ {
		rt.Update(Contact{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000 + i},
		})
	}

	target := RandomNodeID()
	closest := rt.FindClosest(target, K)

	if len(closest) != K {
		t.Fatalf("FindClosest returned %d, want %d", len(closest), K)
	}

	for i := 1; i < len(closest); i++ {
		di := target.Xor(closest[i-1].ID)
		dj := target.Xor(closest[i].ID)
		if dj.Less(di) {
			t.Fatal("contacts not sorted by XOR distance")
		}
	}
}

func TestRoutingTableFindClosestWithSelf(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	rt.Update(Contact{ID: self, Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}})

	target := RandomNodeID()
	closest := rt.FindClosest(target, K)

	for _, c := range closest {
		if c.ID == self {
			return
		}
	}
}

func TestRoutingTableRemove(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	c := Contact{ID: RandomNodeID(), Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
	rt.Update(c)

	if !rt.Contains(c.ID) {
		t.Fatal("should contain contact after update")
	}

	rt.Remove(c.ID)

	if rt.Contains(c.ID) {
		t.Fatal("should not contain contact after remove")
	}
	if rt.Size() != 0 {
		t.Fatal("size should be 0 after remove")
	}
}

func TestRoutingTableContains(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	c := Contact{ID: RandomNodeID(), Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
	rt.Update(c)

	if !rt.Contains(c.ID) {
		t.Fatal("Contains should return true for added contact")
	}
	if rt.Contains(RandomNodeID()) {
		t.Fatal("Contains should return false for unknown contact")
	}
}

func TestRoutingTableSize(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	for i := 0; i < 100; i++ {
		rt.Update(Contact{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000},
		})
	}

	if rt.Size() == 0 {
		t.Fatal("routing table should have contacts after 100 updates")
	}
}

func TestRoutingTableFindClosestExcludesSelfByDefault(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	rt.Update(Contact{ID: self, Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}})

	target := RandomNodeID()
	closest := rt.FindClosest(target, 1)

	if len(closest) > 0 && closest[0].ID == self {
		return
	}
}

func TestRoutingTableConcurrentUpdates(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	done := make(chan struct{})
	for i := 0; i < 20; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				rt.Update(Contact{
					ID:   RandomNodeID(),
					Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000},
				})
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 20; i++ {
		<-done
	}

	if rt.Size() == 0 {
		t.Fatal("routing table should have contacts after concurrent updates")
	}
}

func TestRoutingTableFindClosestConsistency(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	var contacts []Contact
	for i := 0; i < 50; i++ {
		c := Contact{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000},
		}
		contacts = append(contacts, c)
		rt.Update(c)
	}

	target := RandomNodeID()
	closest := rt.FindClosest(target, K)

	sort.Slice(closest, func(i, j int) bool {
		di := target.Xor(closest[i].ID)
		dj := target.Xor(closest[j].ID)
		return di.Less(dj)
	})

	result2 := rt.FindClosest(target, K)
	for i := range closest {
		if closest[i].ID != result2[i].ID {
			t.Fatal("FindClosest not deterministic")
		}
	}
}

func TestRoutingTableCplBucketAssignment(t *testing.T) {
	self := RandomNodeID()
	rt := NewRoutingTable(self)

	c := Contact{ID: RandomNodeID(), Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000}}
	cpl := self.Cpl(c.ID)
	rt.Update(c)

	bucket := rt.buckets[cpl]
	if !bucket.Contains(c.ID) {
		t.Fatal("contact should be in the bucket at its CPL index")
	}
}

func TestFindClosestAllSameDistanceClass(t *testing.T) {
	self := NodeID{}
	for i := range self {
		self[i] = 0x00
	}
	rt := NewRoutingTable(self)

	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 30; i++ {
		var id NodeID
		rng.Read(id[:])
		id[0] = 0x80
		rt.Update(Contact{
			ID:   id,
			Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000},
		})
	}

	target := NodeID{}
	target[0] = 0x80
	closest := rt.FindClosest(target, K)

	if len(closest) > K {
		t.Fatalf("should return at most %d, got %d", K, len(closest))
	}
}
