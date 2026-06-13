# Kademlia

A Go implementation of the Kademlia Distributed Hash Table (DHT) protocol — the foundation for peer-to-peer storage networks, content discovery, and decentralised routing.

## Protocol overview

Kademlia organises a network of nodes into a **virtual binary tree** where each node has a random 256-bit identifier. Distance between nodes is measured as the **XOR** of their IDs, which gives the protocol a elegant property: closeness to a key is also closeness to the ID space region that *would* contain it.

### Node identity

Every node is identified by a `NodeID` — the SHA-256 hash of arbitrary data or, more commonly, a cryptographically random 256-bit value. All arithmetic in the protocol uses this fixed-width binary ID.

### XOR distance

The distance between two node IDs is `a XOR b`, interpreted as an integer. XOR is a metric that satisfies:
- symmetry: `d(a,b) = d(b,a)`
- identity: `d(a,a) = 0`
- triangle inequality: `d(a,c) ≤ d(a,b) + d(b,c)`

XOR distance also has the useful property that it is **unidirectional** from any reference point: for any node and any distance, there is exactly one ID at that distance. This makes routing simple and deterministic.

### K-Buckets

Each node maintains a routing table of up to 256 buckets, one for each bit position in the ID (the *common prefix length*, or CPL). Every bucket stores at most K contacts (K=20).

When a node learns about a new contact it places it in the bucket determined by the CPL between the new contact's ID and the node's own ID. If the bucket is not full the contact is inserted. If it is full and the oldest entry has been idle for more than 5 minutes, the oldest is evicted and the new contact takes its place. Otherwise the new contact is silently dropped — a policy that defends against bucket-poisoning attacks and prefers long-lived, responsive peers.

### Routing table

The routing table exposes a single critical operation: `FindClosest(target, n)`. It collects candidates by walking outward from the target's bucket to neighbouring buckets, de-duplicates them, sorts by XOR distance to the target, and returns the n closest. This operation is the building block for every higher-level protocol action.

```
type RoutingTable struct {
    self    NodeID
    buckets [256]*KBucket   // one bucket per CPL
}
```

### Wire protocol

Messages are encoded in a compact binary format:

```
┌────────┬──────────┬──────────────┬──────────────┐
│ type:1 │ msgID:8  │ senderID:32  │ payload ...  │
└────────┴──────────┴──────────────┴──────────────┘
```

Eight message types are defined:

| Type | Code | Payload |
|---|---|---|
| PING | 0 | — |
| PONG | 1 | — |
| FIND_NODE | 2 | target ID |
| FIND_NODE_RESP | 3 | contact list |
| FIND_VALUE | 4 | key ID |
| FIND_VALUE_RESP | 5 | found(1B)+value or not-found(1B)+contacts |
| STORE | 6 | key ID + value length(4B) + value |
| STORED | 7 | — |

Contacts on the wire are encoded as 38 bytes each: 32 for the NodeID, 4 for an IPv4 address, and 2 for a UDP port.

### Protocol operations

**PING / PONG** — Liveness check. A node responds to a PING with a PONG carrying the same message ID.

**FIND_NODE** — Given a target ID, the recipient returns the K closest contacts it knows about. This is the heart of the routing mechanism.

**FIND_VALUE** — Like FIND_NODE, but the recipient first checks its local content store. If the key exists locally the value is returned directly; otherwise the K closest contacts are returned as a fallback.

**STORE** — Instructs the recipient to store a key-value pair locally. The sender is expected to have already verified (via FIND_NODE) that the recipient is among the K closest to the key.

### Iterative lookup

The iterative lookup is Kademlia's core algorithm. To find the K closest nodes to a target ID:

1. Seed a *shortlist* with the K closest contacts from the local routing table.
2. Pick α=3 unqueried contacts from the front of the shortlist (closest first).
3. Send FIND_NODE (or FIND_VALUE) to each in parallel.
4. Each response yields more contacts; add any not yet seen to the shortlist.
5. Contacts that time out (5-second RPC deadline) are removed from the shortlist.
6. Re-sort the shortlist by XOR distance and trim to K entries.
7. If all K closest contacts in the shortlist have been queried, stop. Otherwise go to step 2.

The algorithm terminates in O(log N) rounds in a network of N nodes. When used for value lookups (FIND_VALUE), the first node that holds the value short-circuits the process and returns immediately.

### Network join (bootstrapping)

A new node joins the network in two steps:

1. Insert the bootstrap contact (a known peer) into the routing table.
2. Perform an iterative lookup of the node's own ID — this populates the routing table with the closest nodes in the network.

After bootstrapping the node's routing table is populated enough to participate in lookups, stores, and retrievals.

## CLI usage

Build and run the daemon:

```bash
go build -o kademliad ./cmd/kademliad
```

Start a seed node:

```bash
./kademliad -addr :9000
```

Join a second node via the seed:

```bash
./kademliad -addr :9001 -bootstrap localhost:9000
```

### REPL commands

Once running, a prompt accepts these commands:

| Command | Purpose |
|---|---|
| `store <key> <value>` | Store a value under a key |
| `get <key>` | Retrieve a value by key |
| `lookup <hex-id>` | Find the K closest nodes to a target ID |
| `info` | Print the local node ID, address, and routing table size |
| `exit` | Stop the node |

`key` is any string; it is hashed with SHA-256 to produce the 256-bit Kademlia key used for routing and storage.

```
> store hello world
stored key=2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824
> get hello
value: world
```

## SDK usage

The library lives at `github.com/sentinel/kademlia`. Import it as:

```go
import "github.com/sentinel/kademlia"
```

### Creating a node

```go
id := kademlia.RandomNodeID()

self := kademlia.Contact{
    ID:   id,
    Addr: &net.UDPAddr{IP: net.IPv4zero, Port: 9000},
}

trans := kademlia.NewUDPTransport()
if err := trans.Listen(":9000"); err != nil {
    log.Fatal(err)
}

store := kademlia.NewMemoryStore()
node := kademlia.NewNode(self, trans, store)
node.Run()
defer node.Stop()
```

### Bootstrapping

```go
bootstrap := kademlia.Contact{
    Addr: &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 9000},
}
if err := node.Bootstrap(bootstrap); err != nil {
    log.Printf("bootstrap: %v", err)
}
```

### Storing values

```go
key := kademlia.NewNodeID([]byte("my-key"))
value := []byte("hello world")

if err := node.Store(key, value); err != nil {
    log.Fatal(err)
}
```

`Store` stores the value locally, performs an iterative lookup to find the K closest nodes to the key, and replicates the value to each of them (best-effort).

### Retrieving values

```go
key := kademlia.NewNodeID([]byte("my-key"))

val, closest, err := node.FindValue(key)
if err != nil {
    log.Fatal(err)
}
if val != nil {
    fmt.Printf("Found: %s\n", val)
} else {
    fmt.Println("Not found, closest nodes:")
    for _, c := range closest {
        fmt.Printf("  %s  %s\n", c.ID, c.Addr)
    }
}
```

`FindValue` checks the local store first. If absent, it performs an iterative FIND_VALUE lookup across the network. If a remote node has the value, it is cached locally and returned. If no node has it, the K closest contacts are returned so the caller can decide what to do next.

### Pluggable storage

The `Store` interface lets you replace the in-memory store with any backend:

```go
type Store interface {
    Put(key NodeID, value []byte)
    Get(key NodeID) ([]byte, bool)
    Remove(key NodeID)
    Keys() []NodeID
}
```

### Direct lookups

```go
target, _ := kademlia.NodeIDFromString("a1b2c3d4...")
closest, err := node.Lookup(target)
```

This is the raw iterative FIND_NODE lookup — useful if you need to discover peers near a region of the ID space without performing a store or retrieval.

## Key parameters

| Parameter | Value | Notes |
|---|---|---|
| K | 20 | Bucket size and lookup replication factor |
| α | 3 | Parallelism — concurrent RPCs per lookup round |
| ID size | 256 bits | SHA-256 |
| RPC timeout | 5 s | Per-request deadline |
| UDP read timeout | 30 s | Socket-level read deadline |
| Eviction window | 5 min | Bucket entry considered stale after this idle period |
| Contact encoding | 38 B | 32 ID + 4 IP + 2 port (IPv4 only) |
