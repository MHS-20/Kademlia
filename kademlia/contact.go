package kademlia

import "net"

type Contact struct {
	ID   NodeID
	Addr *net.UDPAddr
}
