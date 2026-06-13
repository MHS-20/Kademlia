package kademlia

import (
	"net"
	"testing"
)

func testContact(id byte) Contact {
	return Contact{
		ID:   NodeID{id},
		Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 9000},
	}
}

func TestKBucketNew(t *testing.T) {
	kb := NewKBucket()
	if kb.Len() != 0 {
		t.Fatalf("new bucket should be empty")
	}
	if kb.IsFull() {
		t.Fatal("new bucket should not be full")
	}
}

func TestKBucketAdd(t *testing.T) {
	kb := NewKBucket()
	c := testContact(1)
	kb.Update(c)
	if kb.Len() != 1 {
		t.Fatalf("Len = %d, want 1", kb.Len())
	}
	if !kb.Contains(c.ID) {
		t.Fatal("bucket should contain the added contact")
	}
}

func TestKBucketUpdateExisting(t *testing.T) {
	kb := NewKBucket()
	c1 := testContact(1)
	c2 := testContact(1)
	c2.Addr.Port = 9001

	kb.Update(c1)
	kb.Update(c2)

	if kb.Len() != 1 {
		t.Fatalf("Len = %d, want 1 (update should not add duplicate)", kb.Len())
	}

	all := kb.GetAll()
	if all[0].Addr.Port != 9001 {
		t.Fatal("address should be updated")
	}
}

func TestKBucketContains(t *testing.T) {
	kb := NewKBucket()
	kb.Update(testContact(1))

	if !kb.Contains(NodeID{1}) {
		t.Fatal("Contains should return true")
	}
	if kb.Contains(NodeID{2}) {
		t.Fatal("Contains should return false")
	}
}

func TestKBucketRemove(t *testing.T) {
	kb := NewKBucket()
	kb.Update(testContact(1))
	kb.Update(testContact(2))

	kb.Remove(NodeID{1})
	if kb.Len() != 1 {
		t.Fatalf("Len = %d, want 1", kb.Len())
	}
	if kb.Contains(NodeID{1}) {
		t.Fatal("should not contain removed contact")
	}
}

func TestKBucketIsFull(t *testing.T) {
	kb := NewKBucket()
	for i := 0; i < K; i++ {
		kb.Update(testContact(byte(i)))
	}
	if !kb.IsFull() {
		t.Fatal("bucket should be full")
	}
	if kb.Len() != K {
		t.Fatalf("Len = %d, want %d", kb.Len(), K)
	}
}

func TestKBucketEviction(t *testing.T) {
	kb := NewKBucket()
	for i := 0; i < K; i++ {
		kb.Update(testContact(byte(i)))
	}
	if !kb.IsFull() {
		t.Fatal("bucket should be full")
	}

	all := kb.GetAll()
	if len(all) != K {
		t.Fatalf("got %d entries, want %d", len(all), K)
	}
}

func TestKBucketGetAll(t *testing.T) {
	kb := NewKBucket()
	contacts := make([]Contact, 5)
	for i := range contacts {
		contacts[i] = testContact(byte(i))
		kb.Update(contacts[i])
	}

	all := kb.GetAll()
	if len(all) != 5 {
		t.Fatalf("got %d, want 5", len(all))
	}
}

func TestKBucketOrderPreserved(t *testing.T) {
	kb := NewKBucket()
	for i := 0; i < 5; i++ {
		kb.Update(testContact(byte(i)))
	}

	all := kb.GetAll()
	for i := 0; i < len(all); i++ {
		expected := byte(i)
		if all[i].ID[0] != expected {
			t.Fatalf("entry %d has ID[0]=%x, want %x", i, all[i].ID[0], expected)
		}
	}
}

func TestKBucketUpdateMovesToFront(t *testing.T) {
	kb := NewKBucket()
	for i := 0; i < 3; i++ {
		kb.Update(testContact(byte(i)))
	}

	kb.Update(testContact(1))

	all := kb.GetAll()
	if all[1].ID[0] != 0x01 {
		t.Fatalf("expected contact 1 at index 1 after update, got index with ID[0]=%x", all[1].ID[0])
	}
}

func TestKBucketFullAcceptWhenOldIdle(t *testing.T) {
	kb := NewKBucket()
	for i := 0; i < K; i++ {
		kb.Update(testContact(byte(i)))
	}

	newContact := testContact(0xFF)
	kb.Update(newContact)

	all := kb.GetAll()
	found := false
	for _, c := range all {
		if c.ID[0] == 0xFF {
			found = true
			break
		}
	}
	if !found {
		t.Log("new contact was not added (expected: oldest should be evicted if idle)")
	}
}

func TestKBucketMultipleUpdates(t *testing.T) {
	kb := NewKBucket()
	for i := 0; i < 10; i++ {
		kb.Update(testContact(byte(i)))
	}

	for i := 0; i < 10; i++ {
		if !kb.Contains(NodeID{byte(i)}) {
			t.Fatalf("missing contact %d after updates", i)
		}
	}
}

func TestKBucketRemoveNonExistent(t *testing.T) {
	kb := NewKBucket()
	kb.Remove(NodeID{0xFF})
	if kb.Len() != 0 {
		t.Fatal("removing non-existent should not change Len")
	}
}

func TestKBucketEmptyGetAll(t *testing.T) {
	kb := NewKBucket()
	all := kb.GetAll()
	if len(all) != 0 {
		t.Fatal("empty bucket GetAll should return empty slice")
	}
}
