package kademlia

import (
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

var portCounter int32
var portMu sync.Mutex

func nextPort(base int) int {
	portMu.Lock()
	defer portMu.Unlock()
	portCounter++
	return base + int(portCounter)
}

func testNode(t *testing.T, port int, bootstrapAddr string) *Node {
	t.Helper()

	self := Contact{
		ID:   RandomNodeID(),
		Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port},
	}

	trans := NewUDPTransport()
	if err := trans.Listen(fmt.Sprintf("127.0.0.1:%d", port)); err != nil {
		t.Fatalf("listen on %d: %v", port, err)
	}

	store := NewMemoryStore()
	node := NewNode(self, trans, store)
	node.Run()

	t.Cleanup(func() {
		node.Stop()
	})

	if bootstrapAddr != "" {
		addr, _ := net.ResolveUDPAddr("udp", bootstrapAddr)
		bootstrap := Contact{
			Addr: addr,
		}
		if err := node.Bootstrap(bootstrap); err != nil {
			t.Fatalf("bootstrap from %s: %v", bootstrapAddr, err)
		}
	}

	return node
}

func waitForRoutingTable(t *testing.T, node *Node, minSize int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if node.RoutingTable().Size() >= minSize {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	size := node.RoutingTable().Size()
	if size < minSize {
		t.Fatalf("routing table size = %d, want >= %d after timeout", size, minSize)
	}
}

func TestBootstrapTwoNodes(t *testing.T) {
	base := 9100
	seed := testNode(t, nextPort(base), "")
	joiner := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))

	waitForRoutingTable(t, joiner, 1, 5*time.Second)
}

func TestBootstrapThreeNodes(t *testing.T) {
	base := 9200
	seed := testNode(t, nextPort(base), "")
	nodeB := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	nodeC := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", nodeB.Self().Addr.Port))

	waitForRoutingTable(t, nodeC, 2, 5*time.Second)
}

func TestStoreAndFindValue(t *testing.T) {
	base := 9300

	seed := testNode(t, nextPort(base), "")

	joiner := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	waitForRoutingTable(t, joiner, 1, 5*time.Second)

	key := NewNodeID([]byte("integration-test-key"))
	value := []byte("integration-test-value")

	if err := seed.Store(key, value); err != nil {
		t.Fatalf("Store: %v", err)
	}

	time.Sleep(200 * time.Millisecond)

	val, _, err := joiner.FindValue(key)
	if err != nil {
		t.Fatalf("FindValue: %v", err)
	}
	if val == nil {
		t.Fatal("value not found via joiner")
	}
	if string(val) != string(value) {
		t.Fatalf("value = %q, want %q", string(val), string(value))
	}
}

func TestFindValueLocally(t *testing.T) {
	base := 9400
	node := testNode(t, nextPort(base), "")

	key := NewNodeID([]byte("local-key"))
	value := []byte("local-value")

	if err := node.Store(key, value); err != nil {
		t.Fatalf("Store: %v", err)
	}

	val, closest, err := node.FindValue(key)
	if err != nil {
		t.Fatalf("FindValue: %v", err)
	}
	if val == nil {
		t.Fatal("should find value locally")
	}
	if string(val) != string(value) {
		t.Fatalf("value = %q, want %q", string(val), string(value))
	}
	if closest != nil {
		t.Fatal("closest should be nil for local hit")
	}
}

func TestFindValueNotFound(t *testing.T) {
	base := 9500
	seed := testNode(t, nextPort(base), "")
	joiner := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	waitForRoutingTable(t, joiner, 1, 5*time.Second)

	key := NewNodeID([]byte("nonexistent-key"))
	val, closest, err := joiner.FindValue(key)
	if err != nil {
		t.Fatalf("FindValue: %v", err)
	}
	if val != nil {
		t.Fatal("should not find nonexistent value")
	}
	if len(closest) == 0 {
		t.Fatal("should return closest nodes even when value not found")
	}
}

func TestLookupReturnsKClosest(t *testing.T) {
	base := 9600

	var nodes []*Node
	for i := 0; i < 5; i++ {
		port := nextPort(base)
		var bootstrapAddr string
		if i > 0 {
			bootstrapAddr = fmt.Sprintf("127.0.0.1:%d", nodes[0].Self().Addr.Port)
		}
		n := testNode(t, port, bootstrapAddr)
		nodes = append(nodes, n)
		if i > 0 {
			waitForRoutingTable(t, n, 1, 5*time.Second)
		}
	}

	target := RandomNodeID()

	closest, err := nodes[0].Lookup(target)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(closest) == 0 {
		t.Fatal("Lookup returned no contacts")
	}

	for i := 1; i < len(closest); i++ {
		di := target.Xor(closest[i-1].ID)
		dj := target.Xor(closest[i].ID)
		if dj.Less(di) {
			t.Fatal("Lookup returned contacts in wrong order")
		}
	}
}

func TestReplication(t *testing.T) {
	base := 9700

	seed := testNode(t, nextPort(base), "")
	nodeB := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	waitForRoutingTable(t, nodeB, 1, 5*time.Second)

	key := NewNodeID([]byte("replication-key"))
	value := []byte("replication-value")

	if err := seed.Store(key, value); err != nil {
		t.Fatalf("Store: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	val, _, err := nodeB.FindValue(key)
	if err != nil {
		t.Fatalf("FindValue on nodeB: %v", err)
	}
	if val == nil {
		t.Fatal("replicated value not found on nodeB")
	}
	if string(val) != string(value) {
		t.Fatalf("replicated value = %q, want %q", string(val), string(value))
	}
}

func TestPingPong(t *testing.T) {
	base := 9800
	nodeA := testNode(t, nextPort(base), "")
	nodeB := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", nodeA.Self().Addr.Port))

	waitForRoutingTable(t, nodeA, 1, 5*time.Second)
	waitForRoutingTable(t, nodeB, 1, 5*time.Second)

	if !nodeA.RoutingTable().Contains(nodeB.Self().ID) {
		t.Fatal("nodeA should have nodeB in routing table after bootstrap")
	}
	if !nodeB.RoutingTable().Contains(nodeA.Self().ID) {
		t.Fatal("nodeB should have nodeA in routing table after bootstrap")
	}
}

func TestBidirectionalStoreLookup(t *testing.T) {
	base := 9900

	seed := testNode(t, nextPort(base), "")
	nodeB := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	waitForRoutingTable(t, nodeB, 1, 5*time.Second)

	keyA := NewNodeID([]byte("key-from-seed"))
	valA := []byte("val-from-seed")

	if err := seed.Store(keyA, valA); err != nil {
		t.Fatalf("seed.Store: %v", err)
	}

	keyB := NewNodeID([]byte("key-from-joiner"))
	valB := []byte("val-from-joiner")
	if err := nodeB.Store(keyB, valB); err != nil {
		t.Fatalf("nodeB.Store: %v", err)
	}

	time.Sleep(300 * time.Millisecond)

	gotA, _, _ := nodeB.FindValue(keyA)
	if gotA == nil || string(gotA) != string(valA) {
		t.Fatal("nodeB could not find seed's value")
	}

	gotB, _, _ := seed.FindValue(keyB)
	if gotB == nil || string(gotB) != string(valB) {
		t.Fatal("seed could not find nodeB's value")
	}
}

func TestMultipleKeysAndValues(t *testing.T) {
	base := 10000
	seed := testNode(t, nextPort(base), "")
	joiner := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	waitForRoutingTable(t, joiner, 1, 5*time.Second)

	pairs := map[string]string{
		"alpha": "first",
		"beta":  "second",
		"gamma": "third",
	}

	for k, v := range pairs {
		if err := seed.Store(NewNodeID([]byte(k)), []byte(v)); err != nil {
			t.Fatalf("Store %s: %v", k, err)
		}
	}

	time.Sleep(300 * time.Millisecond)

	for k, v := range pairs {
		got, _, err := joiner.FindValue(NewNodeID([]byte(k)))
		if err != nil {
			t.Fatalf("FindValue %s: %v", k, err)
		}
		if got == nil || string(got) != v {
			t.Fatalf("key %s: got %q, want %q", k, string(got), v)
		}
	}
}

func TestBootstrapFromEmptyRoutingTable(t *testing.T) {
	base := 10100
	seed := testNode(t, nextPort(base), "")

	self := Contact{
		ID:   RandomNodeID(),
		Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: nextPort(base)},
	}
	trans := NewUDPTransport()
	if err := trans.Listen(fmt.Sprintf("127.0.0.1:%d", self.Addr.Port)); err != nil {
		t.Fatalf("listen: %v", err)
	}
	store := NewMemoryStore()
	node := NewNode(self, trans, store)
	node.Run()
	t.Cleanup(node.Stop)

	bootstrapAddr := fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port)
	bootstrapAddrResolved, _ := net.ResolveUDPAddr("udp", bootstrapAddr)
	bootstrap := Contact{
		Addr: bootstrapAddrResolved,
	}

	if err := node.Bootstrap(bootstrap); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	if node.RoutingTable().Size() < 1 {
		t.Fatal("should have at least one contact after bootstrap")
	}
}

func TestNodeStopAndRestart(t *testing.T) {
	base := 10200
	seed := testNode(t, nextPort(base), "")

	self := Contact{
		ID:   RandomNodeID(),
		Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: nextPort(base)},
	}

	trans := NewUDPTransport()
	if err := trans.Listen(fmt.Sprintf("127.0.0.1:%d", self.Addr.Port)); err != nil {
		t.Fatalf("listen: %v", err)
	}
	store := NewMemoryStore()
	node := NewNode(self, trans, store)
	node.Run()

	bootstrapAddr := fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port)
	bootstrapAddrResolved, _ := net.ResolveUDPAddr("udp", bootstrapAddr)
	bootstrap := Contact{Addr: bootstrapAddrResolved}
	if err := node.Bootstrap(bootstrap); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	node.Stop()

	store2 := NewMemoryStore()
	trans2 := NewUDPTransport()
	if err := trans2.Listen(fmt.Sprintf("127.0.0.1:%d", self.Addr.Port+100)); err != nil {
		t.Fatalf("listen: %v", err)
	}
	self2 := Contact{ID: self.ID, Addr: &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: self.Addr.Port + 100}}
	node2 := NewNode(self2, trans2, store2)
	node2.Run()
	t.Cleanup(node2.Stop)

	if err := node2.Bootstrap(bootstrap); err != nil {
		t.Fatalf("second Bootstrap: %v", err)
	}
	if node2.RoutingTable().Size() < 1 {
		t.Fatal("restarted node should discover peers")
	}
}

func TestPingRespondsImmediately(t *testing.T) {
	base := 10300
	nodeA := testNode(t, nextPort(base), "")
	nodeB := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", nodeA.Self().Addr.Port))
	waitForRoutingTable(t, nodeA, 1, 3*time.Second)
	waitForRoutingTable(t, nodeB, 1, 3*time.Second)

	if !nodeA.RoutingTable().Contains(nodeB.Self().ID) {
		t.Fatal("nodeA should have nodeB after bootstrap ping/pong")
	}
}

func TestFindValueCachesLocally(t *testing.T) {
	base := 10400
	seed := testNode(t, nextPort(base), "")
	joiner := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
	waitForRoutingTable(t, joiner, 1, 5*time.Second)

	key := NewNodeID([]byte("cache-test-key"))
	value := []byte("cache-test-value")

	if err := seed.Store(key, value); err != nil {
		t.Fatalf("Store: %v", err)
	}

	time.Sleep(200 * time.Millisecond)

	val, _, err := joiner.FindValue(key)
	if err != nil {
		t.Fatalf("first FindValue: %v", err)
	}
	if val == nil {
		t.Fatal("value should be found")
	}

	joiner.store.Remove(key)

	val, _, err = joiner.FindValue(key)
	if err != nil {
		t.Fatalf("second FindValue: %v", err)
	}
	if val == nil {
		t.Fatal("value should be fetched again from the network after cache miss")
	}
}

func TestManyNodesLookup(t *testing.T) {
	base := 10500

	seed := testNode(t, nextPort(base), "")

	numNodes := 10
	var nodes []*Node
	nodes = append(nodes, seed)

	for i := 1; i < numNodes; i++ {
		n := testNode(t, nextPort(base), fmt.Sprintf("127.0.0.1:%d", seed.Self().Addr.Port))
		nodes = append(nodes, n)
	}

	waitForRoutingTable(t, seed, numNodes-1, 10*time.Second)

	// The last joiner (bootstrapped last) should have discovered all
	// other nodes from the seed's response.
	waitForRoutingTable(t, nodes[len(nodes)-1], numNodes-1, 10*time.Second)

	target := RandomNodeID()
	closest, err := seed.Lookup(target)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(closest) == 0 {
		t.Fatal("Lookup should return contacts")
	}
}
