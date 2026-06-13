package kademlia

import (
	"encoding/binary"
	"errors"
	"net"
	"sort"
	"sync"
	"time"
)

const rpcTimeout = 5 * time.Second

var errNodeClosed = errors.New("node closed")

type Node struct {
	self  Contact
	rt    *RoutingTable
	trans Transport
	store Store

	pendingMu sync.Mutex
	pending   map[uint64]chan *Message
	msgIDSeq  uint64

	closeCh chan struct{}
	wg      sync.WaitGroup
}

func NewNode(self Contact, trans Transport, store Store) *Node {
	return &Node{
		self:    self,
		rt:      NewRoutingTable(self.ID),
		trans:   trans,
		store:   store,
		pending: make(map[uint64]chan *Message),
		closeCh: make(chan struct{}),
	}
}

func (node *Node) Self() Contact {
	return node.self
}

func (node *Node) RoutingTable() *RoutingTable {
	return node.rt
}

func (node *Node) Run() {
	node.wg.Add(1)
	go node.receiveLoop()
}

func (node *Node) Stop() {
	close(node.closeCh)
	node.trans.Close()
	node.wg.Wait()
}

// --- RPC helpers ----------------------------------------------------------- //

func (node *Node) nextMsgID() uint64 {
	node.pendingMu.Lock()
	defer node.pendingMu.Unlock()
	node.msgIDSeq++
	return node.msgIDSeq
}

func (node *Node) send(msg *Message, addr *net.UDPAddr) error {
	data, err := EncodeMessage(msg)
	if err != nil {
		return err
	}
	return node.trans.SendTo(addr, data)
}

func (node *Node) sendRPC(contact Contact, msg *Message) (*Message, error) {
	ch := make(chan *Message, 1)

	node.pendingMu.Lock()
	node.pending[msg.ID] = ch
	node.pendingMu.Unlock()

	defer func() {
		node.pendingMu.Lock()
		delete(node.pending, msg.ID)
		node.pendingMu.Unlock()
	}()

	if err := node.send(msg, contact.Addr); err != nil {
		return nil, err
	}

	select {
	case resp := <-ch:
		return resp, nil
	case <-time.After(rpcTimeout):
		return nil, errors.New("RPC timeout")
	case <-node.closeCh:
		return nil, errNodeClosed
	}
}

// --- Receive loop ---------------------------------------------------------- //

func (node *Node) receiveLoop() {
	defer node.wg.Done()

	for {
		select {
		case <-node.closeCh:
			return
		default:
		}

		data, addr, err := node.trans.ReceiveFrom()
		if err != nil {
			select {
			case <-node.closeCh:
				return
			default:
			}
			continue
		}

		msg, err := DecodeMessage(data)
		if err != nil {
			continue
		}

		if msg.Sender != node.self.ID && !msg.Sender.IsZero() {
			node.rt.Update(Contact{ID: msg.Sender, Addr: addr})
		}

		node.pendingMu.Lock()
		ch, ok := node.pending[msg.ID]
		if ok {
			delete(node.pending, msg.ID)
			node.pendingMu.Unlock()
			select {
			case ch <- msg:
			default:
			}
			continue
		}
		node.pendingMu.Unlock()

		node.handleMessage(msg, addr)
	}
}

// --- Incoming request handlers --------------------------------------------- //

func (node *Node) handleMessage(msg *Message, addr *net.UDPAddr) {
	switch msg.Type {
	case MsgPing:
		node.send(&Message{Type: MsgPong, ID: msg.ID, Sender: node.self.ID}, addr)
	case MsgFindNode:
		node.handleFindNode(msg, addr)
	case MsgFindValue:
		node.handleFindValue(msg, addr)
	case MsgStore:
		node.handleStore(msg, addr)
	}
}

func (node *Node) handleFindNode(msg *Message, addr *net.UDPAddr) {
	target := extractNodeID(msg.Data)
	closest := node.rt.FindClosest(target, K)

	node.send(&Message{
		Type:   MsgFindNodeResp,
		ID:     msg.ID,
		Sender: node.self.ID,
		Data:   encodeContacts(closest),
	}, addr)
}

func (node *Node) handleFindValue(msg *Message, addr *net.UDPAddr) {
	key := extractNodeID(msg.Data)

	if val, ok := node.store.Get(key); ok {
		node.send(&Message{
			Type:   MsgFindValueResp,
			ID:     msg.ID,
			Sender: node.self.ID,
			Data:   encodeFindValueResp(val, nil),
		}, addr)
		return
	}

	closest := node.rt.FindClosest(key, K)
	node.send(&Message{
		Type:   MsgFindValueResp,
		ID:     msg.ID,
		Sender: node.self.ID,
		Data:   encodeFindValueResp(nil, closest),
	}, addr)
}

func (node *Node) handleStore(msg *Message, addr *net.UDPAddr) {
	key, value := extractStoredValue(msg.Data)
	if value == nil {
		return
	}
	node.store.Put(key, value)
	node.send(&Message{Type: MsgStored, ID: msg.ID, Sender: node.self.ID}, addr)
}

// --- Wire helpers ---------------------------------------------------------- //

func extractNodeID(data []byte) NodeID {
	var id NodeID
	if len(data) >= idLen {
		copy(id[:], data[:idLen])
	}
	return id
}

func extractStoredValue(data []byte) (NodeID, []byte) {
	if len(data) < idLen+4 {
		return NodeID{}, nil
	}
	var key NodeID
	copy(key[:], data[:idLen])
	vl := binary.BigEndian.Uint32(data[idLen : idLen+4])
	if int(vl) > len(data)-idLen-4 {
		return NodeID{}, nil
	}
	val := make([]byte, vl)
	copy(val, data[idLen+4:idLen+4+vl])
	return key, val
}

// --- Iterative lookup ------------------------------------------------------ //

func (node *Node) lookup(target NodeID, findValue bool) ([]Contact, []byte, error) {
	shortlist := node.rt.FindClosest(target, K)
	queried := make(map[NodeID]bool)

	filtered := shortlist[:0]
	for _, c := range shortlist {
		if c.ID != node.self.ID {
			filtered = append(filtered, c)
		}
	}
	shortlist = filtered

	for {
		var batch []Contact
		for _, c := range shortlist {
			if len(batch) >= α {
				break
			}
			if !queried[c.ID] {
				batch = append(batch, c)
				queried[c.ID] = true
			}
		}
		if len(batch) == 0 {
			break
		}

		type lookupResult struct {
			contact Contact
			nodes   []Contact
			value   []byte
			err     error
		}
		ch := make(chan lookupResult, len(batch))

		for _, c := range batch {
			go func(c Contact) {
				msgType := MsgFindNode
				if findValue {
					msgType = MsgFindValue
				}

				resp, err := node.sendRPC(c, &Message{
					Type:   msgType,
					ID:     node.nextMsgID(),
					Sender: node.self.ID,
					Data:   encodeTarget(target),
				})
				if err != nil {
					ch <- lookupResult{contact: c, err: err}
					return
				}

				if findValue && resp.Type == MsgFindValueResp {
					val, nodes := decodeFindValueResp(resp.Data)
					if val != nil {
						ch <- lookupResult{value: val}
						return
					}
					ch <- lookupResult{contact: c, nodes: nodes}
					return
				}

				if resp.Type == MsgFindNodeResp {
					ch <- lookupResult{contact: c, nodes: decodeContacts(resp.Data)}
					return
				}

				ch <- lookupResult{contact: c, err: errors.New("unexpected response type")}
			}(c)
		}

		for i := 0; i < len(batch); i++ {
			r := <-ch
			if r.err != nil {
				for j := len(shortlist) - 1; j >= 0; j-- {
					if shortlist[j].ID == r.contact.ID {
						shortlist = append(shortlist[:j], shortlist[j+1:]...)
						break
					}
				}
				continue
			}
			if r.value != nil {
				return nil, r.value, nil
			}
			for _, n := range r.nodes {
				if n.ID != node.self.ID {
					node.rt.Update(n)
					if !queried[n.ID] {
						shortlist = append(shortlist, n)
					}
				}
			}
		}

		sort.Slice(shortlist, func(i, j int) bool {
			di := target.Xor(shortlist[i].ID)
			dj := target.Xor(shortlist[j].ID)
			return di.Less(dj)
		})
		if len(shortlist) > K {
			shortlist = shortlist[:K]
		}

		allContacted := true
		limit := len(shortlist)
		if limit > K {
			limit = K
		}
		for i := 0; i < limit; i++ {
			if !queried[shortlist[i].ID] {
				allContacted = false
				break
			}
		}
		if allContacted {
			break
		}
	}

	return shortlist, nil, nil
}

// --- Public API ------------------------------------------------------------ //

func (node *Node) Lookup(target NodeID) ([]Contact, error) {
	closest, _, err := node.lookup(target, false)
	return closest, err
}

func (node *Node) Store(key NodeID, value []byte) error {
	node.store.Put(key, value)

	closest, err := node.Lookup(key)
	if err != nil {
		return err
	}

	for _, c := range closest {
		node.sendRPC(c, &Message{
			Type:   MsgStore,
			ID:     node.nextMsgID(),
			Sender: node.self.ID,
			Data:   encodeValue(key, value),
		})
	}
	return nil
}

func (node *Node) FindValue(key NodeID) ([]byte, []Contact, error) {
	if val, ok := node.store.Get(key); ok {
		return val, nil, nil
	}

	closest, val, err := node.lookup(key, true)
	if err != nil {
		return nil, nil, err
	}
	if val != nil {
		node.store.Put(key, val)
		return val, nil, nil
	}
	return nil, closest, nil
}

func (node *Node) Bootstrap(bootstrap Contact) error {
	node.rt.Update(bootstrap)
	_, err := node.Lookup(node.self.ID)
	return err
}
