package kademlia

import "net"

type Transport interface {
	Listen(addr string) error
	SendTo(addr *net.UDPAddr, data []byte) error
	ReceiveFrom() ([]byte, *net.UDPAddr, error)
	Close() error
	LocalAddr() net.Addr
}
