package kademlia

import (
	"bytes"
	"net"
	"testing"
)

func TestEncodeDecodeRoundtrip(t *testing.T) {
	original := &Message{
		Type:   MsgFindNode,
		ID:     42,
		Sender: RandomNodeID(),
		Data:   encodeTarget(RandomNodeID()),
	}

	data, err := EncodeMessage(original)
	if err != nil {
		t.Fatalf("EncodeMessage: %v", err)
	}

	decoded, err := DecodeMessage(data)
	if err != nil {
		t.Fatalf("DecodeMessage: %v", err)
	}

	if decoded.Type != original.Type {
		t.Fatalf("Type = %d, want %d", decoded.Type, original.Type)
	}
	if decoded.ID != original.ID {
		t.Fatalf("ID = %d, want %d", decoded.ID, original.ID)
	}
	if decoded.Sender != original.Sender {
		t.Fatal("Sender mismatch")
	}
}

func TestEncodeDecodePing(t *testing.T) {
	msg := &Message{
		Type:   MsgPing,
		ID:     1,
		Sender: RandomNodeID(),
	}

	data, err := EncodeMessage(msg)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := DecodeMessage(data)
	if err != nil {
		t.Fatal(err)
	}

	if decoded.Type != MsgPing {
		t.Fatalf("Type = %d, want %d", decoded.Type, MsgPing)
	}
	if len(decoded.Data) != 0 {
		t.Fatalf("Ping payload should be empty, got %d bytes", len(decoded.Data))
	}
}

func TestDecodeShortMessage(t *testing.T) {
	_, err := DecodeMessage([]byte{0x00})
	if err == nil {
		t.Fatal("expected error for short message")
	}
}

func TestDecodeExactHeaderSize(t *testing.T) {
	data := make([]byte, msgHeaderSize)
	data[0] = byte(MsgPong)
	msg, err := DecodeMessage(data)
	if err != nil {
		t.Fatalf("DecodeMessage: %v", err)
	}
	if msg.Type != MsgPong {
		t.Fatalf("Type = %d, want %d", msg.Type, MsgPong)
	}
}

func TestEncodeContactsRoundtrip(t *testing.T) {
	contacts := []Contact{
		{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 8000},
		},
		{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(10, 0, 0, 2), Port: 8001},
		},
	}

	data := encodeContacts(contacts)
	decoded := decodeContacts(data)

	if len(decoded) != len(contacts) {
		t.Fatalf("got %d contacts, want %d", len(decoded), len(contacts))
	}

	for i := range contacts {
		if decoded[i].ID != contacts[i].ID {
			t.Fatalf("contact %d ID mismatch", i)
		}
		if !decoded[i].Addr.IP.Equal(contacts[i].Addr.IP) {
			t.Fatalf("contact %d IP mismatch", i)
		}
		if decoded[i].Addr.Port != contacts[i].Addr.Port {
			t.Fatalf("contact %d Port = %d, want %d", i, decoded[i].Addr.Port, contacts[i].Addr.Port)
		}
	}
}

func TestEncodeContactsNil(t *testing.T) {
	data := encodeContacts(nil)
	decoded := decodeContacts(data)
	if len(decoded) != 0 {
		t.Fatal("nil contacts should encode to empty list")
	}
}

func TestEncodeContactsEmpty(t *testing.T) {
	data := encodeContacts([]Contact{})
	decoded := decodeContacts(data)
	if len(decoded) != 0 {
		t.Fatal("empty contacts should encode to empty list")
	}
}

func TestEncodeContactsMax(t *testing.T) {
	contacts := make([]Contact, 300)
	for i := range contacts {
		contacts[i] = Contact{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 8000},
		}
	}

	data := encodeContacts(contacts)
	if data[0] != 255 {
		t.Fatalf("count byte = %d, want 255", data[0])
	}
}

func TestEncodeValueRoundtrip(t *testing.T) {
	key := RandomNodeID()
	value := []byte("hello world")

	data := encodeValue(key, value)

	decodedKey, decodedValue := extractStoredValue(data)
	if decodedKey != key {
		t.Fatal("key mismatch")
	}
	if !bytes.Equal(decodedValue, value) {
		t.Fatal("value mismatch")
	}
}

func TestEncodeValueEmpty(t *testing.T) {
	key := RandomNodeID()
	data := encodeValue(key, []byte{})

	decodedKey, decodedValue := extractStoredValue(data)
	if decodedKey != key {
		t.Fatal("key mismatch")
	}
	if len(decodedValue) != 0 {
		t.Fatal("empty value should decode to empty slice")
	}
}

func TestEncodeFindValueRespFound(t *testing.T) {
	value := []byte("found value")
	data := encodeFindValueResp(value, nil)

	decodedValue, decodedNodes := decodeFindValueResp(data)
	if decodedNodes != nil {
		t.Fatal("should not return nodes when value found")
	}
	if !bytes.Equal(decodedValue, value) {
		t.Fatal("value mismatch")
	}
}

func TestEncodeFindValueRespNotFound(t *testing.T) {
	nodes := []Contact{
		{
			ID:   RandomNodeID(),
			Addr: &net.UDPAddr{IP: net.IPv4(10, 0, 0, 1), Port: 8000},
		},
	}
	data := encodeFindValueResp(nil, nodes)

	decodedValue, decodedNodes := decodeFindValueResp(data)
	if decodedValue != nil {
		t.Fatal("should not return value when not found")
	}
	if len(decodedNodes) != len(nodes) {
		t.Fatalf("got %d nodes, want %d", len(decodedNodes), len(nodes))
	}
}

func TestDecodeFindValueRespShort(t *testing.T) {
	val, nodes := decodeFindValueResp(nil)
	if val != nil || nodes != nil {
		t.Fatal("nil data should return nil, nil")
	}

	val, nodes = decodeFindValueResp([]byte{})
	if val != nil || nodes != nil {
		t.Fatal("empty data should return nil, nil")
	}
}

func TestMessageSizes(t *testing.T) {
	ping := &Message{Type: MsgPing, ID: 0, Sender: RandomNodeID()}
	data, _ := EncodeMessage(ping)
	if len(data) != msgHeaderSize {
		t.Fatalf("Ping size = %d, want %d", len(data), msgHeaderSize)
	}

	findNode := &Message{
		Type:   MsgFindNode,
		ID:     0,
		Sender: RandomNodeID(),
		Data:   encodeTarget(RandomNodeID()),
	}
	data, _ = EncodeMessage(findNode)
	if len(data) != msgHeaderSize+idLen {
		t.Fatalf("FindNode size = %d, want %d", len(data), msgHeaderSize+idLen)
	}
}

func BenchmarkEncodeMessage(b *testing.B) {
	msg := &Message{
		Type:   MsgFindNodeResp,
		ID:     12345,
		Sender: RandomNodeID(),
		Data:   encodeTarget(RandomNodeID()),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		EncodeMessage(msg)
	}
}

func BenchmarkDecodeMessage(b *testing.B) {
	msg := &Message{
		Type:   MsgFindNodeResp,
		ID:     12345,
		Sender: RandomNodeID(),
		Data:   encodeTarget(RandomNodeID()),
	}
	data, _ := EncodeMessage(msg)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		DecodeMessage(data)
	}
}
