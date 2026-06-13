package kademlia

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

type NodeID [IDBytes]byte

func RandomNodeID() NodeID {
	var id NodeID
	_, err := rand.Read(id[:])
	if err != nil {
		panic(fmt.Sprintf("rand.Read: %v", err))
	}
	return id
}

func NewNodeID(data []byte) NodeID {
	return sha256.Sum256(data)
}

func NodeIDFromString(s string) (NodeID, error) {
	b, err := hex.DecodeString(s)
	if err != nil {
		return NodeID{}, err
	}
	if len(b) != IDBytes {
		return NodeID{}, fmt.Errorf("node ID hex must be %d bytes, got %d", IDBytes, len(b))
	}
	var id NodeID
	copy(id[:], b)
	return id, nil
}

func (id NodeID) String() string {
	return hex.EncodeToString(id[:])
}

func (id NodeID) Bytes() []byte {
	return id[:]
}

func (id NodeID) Xor(other NodeID) NodeID {
	var out NodeID
	for i := range out {
		out[i] = id[i] ^ other[i]
	}
	return out
}

func (id NodeID) Cpl(other NodeID) int {
	xor := id.Xor(other)
	for i, b := range xor {
		if b != 0 {
			return i*8 + leadingZeros(b)
		}
	}
	return IDBits
}

func leadingZeros(b byte) int {
	for i := 7; i >= 0; i-- {
		if b&(1<<uint(i)) != 0 {
			return 7 - i
		}
	}
	return 8
}

func (id NodeID) Less(other NodeID) bool {
	for i := range id {
		if id[i] != other[i] {
			return id[i] < other[i]
		}
	}
	return false
}

func (id NodeID) IsZero() bool {
	for _, b := range id {
		if b != 0 {
			return false
		}
	}
	return true
}

func (id NodeID) MarshalText() ([]byte, error) {
	return []byte(hex.EncodeToString(id[:])), nil
}

func (id *NodeID) UnmarshalText(text []byte) error {
	b, err := hex.DecodeString(string(text))
	if err != nil {
		return err
	}
	if len(b) != IDBytes {
		return errors.New("invalid NodeID length")
	}
	copy(id[:], b)
	return nil
}
