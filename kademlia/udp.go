package kademlia

import (
	"net"
	"sync"
	"time"
)

const udpReadTimeout = 30 * time.Second

type UDPTransport struct {
	mu     sync.Mutex
	conn   *net.UDPConn
	buf    []byte
	closed bool
}

func NewUDPTransport() *UDPTransport {
	return &UDPTransport{
		buf: make([]byte, msglenMax),
	}
}

func (t *UDPTransport) Listen(addr string) error {
	udpAddr, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return err
	}
	conn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return err
	}
	t.mu.Lock()
	t.conn = conn
	t.mu.Unlock()
	return nil
}

func (t *UDPTransport) SendTo(addr *net.UDPAddr, data []byte) error {
	t.mu.Lock()
	conn := t.conn
	closed := t.closed
	t.mu.Unlock()

	if closed {
		return net.ErrClosed
	}
	_, err := conn.WriteTo(data, addr)
	return err
}

func (t *UDPTransport) ReceiveFrom() ([]byte, *net.UDPAddr, error) {
	t.mu.Lock()
	conn := t.conn
	closed := t.closed
	t.mu.Unlock()

	if closed {
		return nil, nil, net.ErrClosed
	}

	conn.SetReadDeadline(time.Now().Add(udpReadTimeout))
	n, addr, err := conn.ReadFromUDP(t.buf)
	if err != nil {
		return nil, nil, err
	}
	data := make([]byte, n)
	copy(data, t.buf[:n])
	return data, addr, nil
}

func (t *UDPTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	if t.conn != nil {
		return t.conn.Close()
	}
	return nil
}

func (t *UDPTransport) LocalAddr() net.Addr {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.conn == nil {
		return nil
	}
	return t.conn.LocalAddr()
}
