package kademlia

import (
	"encoding/hex"
	"testing"
)

func TestNodeIDLen(t *testing.T) {
	id := RandomNodeID()
	if len(id) != IDBytes {
		t.Fatalf("RandomNodeID length = %d, want %d", len(id), IDBytes)
	}
}

func TestRandomNodeIDUnique(t *testing.T) {
	a := RandomNodeID()
	b := RandomNodeID()
	if a == b {
		t.Fatal("two random IDs should not be equal")
	}
}

func TestNewNodeID(t *testing.T) {
	data := []byte("hello")
	id := NewNodeID(data)
	id2 := NewNodeID(data)
	if id != id2 {
		t.Fatal("NewNodeID must be deterministic")
	}
}

func TestNodeIDFromString(t *testing.T) {
	id := RandomNodeID()
	s := id.String()
	parsed, err := NodeIDFromString(s)
	if err != nil {
		t.Fatalf("NodeIDFromString(%q): %v", s, err)
	}
	if parsed != id {
		t.Fatal("roundtrip failed")
	}
}

func TestNodeIDFromStringErrors(t *testing.T) {
	_, err := NodeIDFromString("zz")
	if err == nil {
		t.Fatal("expected hex decode error")
	}

	_, err = NodeIDFromString("abcd")
	if err == nil {
		t.Fatal("expected length error")
	}
}

func TestXor(t *testing.T) {
	a := RandomNodeID()
	b := RandomNodeID()
	x := a.Xor(b)

	if x == (NodeID{}) {
		t.Fatal("XOR of two random IDs should not be zero")
	}

	if a.Xor(b) != b.Xor(a) {
		t.Fatal("XOR not symmetric")
	}

	if a.Xor(a) != (NodeID{}) {
		t.Fatal("XOR with self must be zero")
	}

	if a.Xor(b).Xor(b) != a {
		t.Fatal("XOR not involutive: a XOR b XOR b != a")
	}
}

func TestIsZero(t *testing.T) {
	if (NodeID{}).IsZero() != true {
		t.Fatal("zero ID must be IsZero")
	}
	if RandomNodeID().IsZero() != false {
		t.Fatal("random ID must not be IsZero")
	}
}

func TestLess(t *testing.T) {
	tests := []struct {
		a, b NodeID
		want bool
	}{
		{NodeID{0}, NodeID{1}, true},
		{NodeID{1}, NodeID{0}, false},
		{NodeID{0, 0, 0, 0, 1}, NodeID{0, 0, 0, 0, 2}, true},
		{NodeID{0, 0, 0, 0, 2}, NodeID{0, 0, 0, 0, 1}, false},
		{NodeID{0, 1}, NodeID{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, false},
	}
	for _, tt := range tests {
		got := tt.a.Less(tt.b)
		if got != tt.want {
			t.Errorf("%x.Less(%x) = %v, want %v", tt.a[:4], tt.b[:4], got, tt.want)
		}
	}
}

func TestCplSame(t *testing.T) {
	id := RandomNodeID()
	cpl := id.Cpl(id)
	if cpl != IDBits {
		t.Fatalf("CPL of same ID = %d, want %d", cpl, IDBits)
	}
}

func TestCplFirstBit(t *testing.T) {
	a := NodeID{0x80}
	b := NodeID{0x00}
	cpl := a.Cpl(b)
	if cpl != 0 {
		t.Fatalf("CPL(0x80, 0x00) = %d, want 0", cpl)
	}
}

func TestCplSevenLeadingZeros(t *testing.T) {
	a := NodeID{0x01}
	b := NodeID{0x00}
	cpl := a.Cpl(b)
	if cpl != 7 {
		t.Fatalf("CPL(0x01, 0x00) = %d, want 7", cpl)
	}
}

func TestCplExactByte(t *testing.T) {
	a := NodeID{}
	a[0] = 0xFF
	b := NodeID{}
	cpl := a.Cpl(b)
	if cpl != 0 {
		t.Fatalf("CPL(0xFF, 0x00) = %d, want 0", cpl)
	}
}

func TestCplMultiByte(t *testing.T) {
	a := NodeID{}
	a[0] = 0xFF
	a[1] = 0x00
	b := NodeID{}
	b[0] = 0xFF
	b[1] = 0x80
	cpl := a.Cpl(b)
	if cpl != 8 {
		t.Fatalf("CPL should be 8, got %d", cpl)
	}
}

func TestMarshalText(t *testing.T) {
	id := RandomNodeID()
	b, err := id.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != id.String() {
		t.Fatal("MarshalText mismatch")
	}

	var parsed NodeID
	if err := parsed.UnmarshalText(b); err != nil {
		t.Fatal(err)
	}
	if parsed != id {
		t.Fatal("UnmarshalText roundtrip failed")
	}
}

func TestHexEncodingLength(t *testing.T) {
	id := RandomNodeID()
	s := id.String()
	decoded, _ := hex.DecodeString(s)
	if len(decoded) != IDBytes {
		t.Fatalf("hex decoded length = %d, want %d", len(decoded), IDBytes)
	}
}

func TestXorDistanceOrdering(t *testing.T) {
	ref := RandomNodeID()

	var ids []NodeID
	for i := 0; i < 10; i++ {
		ids = append(ids, RandomNodeID())
	}

	for i := 0; i < len(ids)-1; i++ {
		di := ref.Xor(ids[i])
		dj := ref.Xor(ids[i+1])
		if di.Less(dj) && dj.Less(di) {
			t.Fatal("contradictory Less results")
		}
	}
}
