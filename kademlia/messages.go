package kademlia

import (
	"encoding/binary"
	"errors"
	"net"
)

type MessageType uint8

const (
	MsgPing         MessageType = 0
	MsgPong         MessageType = 1
	MsgFindNode     MessageType = 2
	MsgFindNodeResp MessageType = 3
	MsgFindValue    MessageType = 4
	MsgFindValueResp MessageType = 5
	MsgStore        MessageType = 6
	MsgStored       MessageType = 7
	MsgError        MessageType = 255
)

var (
	errShortMsg = errors.New("message too short")
)

const (
	msgHeaderSize  = 1 + 8 + idLen
	idLen          = 32
	contactEncSize = idLen + 4 + 2
	msglenMax      = 8192
)

type Message struct {
	Type   MessageType
	ID     uint64
	Sender NodeID
	Data   []byte
}

func EncodeMessage(msg *Message) ([]byte, error) {
	buf := make([]byte, 0, msgHeaderSize+len(msg.Data))
	buf = append(buf, byte(msg.Type))
	buf = binary.BigEndian.AppendUint64(buf, msg.ID)
	buf = append(buf, msg.Sender[:]...)
	buf = append(buf, msg.Data...)
	return buf, nil
}

func DecodeMessage(raw []byte) (*Message, error) {
	if len(raw) < msgHeaderSize {
		return nil, errShortMsg
	}
	if len(raw) > msglenMax {
		raw = raw[:msglenMax]
	}
	msg := &Message{
		Type: MessageType(raw[0]),
		ID:   binary.BigEndian.Uint64(raw[1:9]),
	}
	copy(msg.Sender[:], raw[9:9+idLen])
	msg.Data = make([]byte, len(raw)-msgHeaderSize)
	copy(msg.Data, raw[msgHeaderSize:])
	return msg, nil
}

func encodeTarget(target NodeID) []byte {
	b := make([]byte, idLen)
	copy(b, target[:])
	return b
}

func encodeContacts(contacts []Contact) []byte {
	n := len(contacts)
	if n > 255 {
		n = 255
	}
	b := make([]byte, 0, 1+n*contactEncSize)
	b = append(b, byte(n))
	for i := 0; i < n; i++ {
		c := contacts[i]
		b = append(b, c.ID[:]...)
		ip := c.Addr.IP.To4()
		if ip == nil {
			ip = net.IPv4zero[:4]
		}
		b = append(b, ip...)
		b = binary.BigEndian.AppendUint16(b, uint16(c.Addr.Port))
	}
	return b
}

func decodeContacts(data []byte) []Contact {
	if len(data) < 1 {
		return nil
	}
	n := int(data[0])
	data = data[1:]
	out := make([]Contact, 0, n)
	for i := 0; i < n && len(data) >= contactEncSize; i++ {
		c := Contact{
			Addr: &net.UDPAddr{},
		}
		copy(c.ID[:], data[:idLen])
		ip := make(net.IP, 4)
		copy(ip, data[idLen:idLen+4])
		c.Addr.IP = ip
		c.Addr.Port = int(binary.BigEndian.Uint16(data[idLen+4 : idLen+6]))
		out = append(out, c)
		data = data[contactEncSize:]
	}
	return out
}

func encodeValue(key NodeID, value []byte) []byte {
	b := make([]byte, 0, idLen+4+len(value))
	b = append(b, key[:]...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(value)))
	b = append(b, value...)
	return b
}

const FindValueRespFound = 1
const FindValueRespNotFound = 0

func encodeFindValueResp(value []byte, nodes []Contact) []byte {
	if value != nil {
		b := make([]byte, 0, 1+4+len(value))
		b = append(b, FindValueRespFound)
		b = binary.BigEndian.AppendUint32(b, uint32(len(value)))
		b = append(b, value...)
		return b
	}
	b := make([]byte, 0, 1+1+len(nodes)*contactEncSize)
	b = append(b, FindValueRespNotFound)
	b = append(b, encodeContacts(nodes)...)
	return b
}

func decodeFindValueResp(data []byte) (value []byte, nodes []Contact) {
	if len(data) < 1 {
		return nil, nil
	}
	if data[0] == FindValueRespFound {
		if len(data) < 5 {
			return nil, nil
		}
		vl := binary.BigEndian.Uint32(data[1:5])
		if int(vl) > len(data)-5 {
			return nil, nil
		}
		v := make([]byte, vl)
		copy(v, data[5:5+vl])
		return v, nil
	}
	return nil, decodeContacts(data[1:])
}
