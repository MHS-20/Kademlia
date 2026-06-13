package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strings"

	"github.com/sentinel/kademlia/kademlia"
)

func main() {
	listenAddr := flag.String("addr", ":9000", "listen address")
	bootstrapAddr := flag.String("bootstrap", "", "bootstrap node address (host:port)")
	flag.Parse()

	self := kademlia.Contact{
		ID:   kademlia.RandomNodeID(),
		Addr: resolveAddr(*listenAddr),
	}

	trans := kademlia.NewUDPTransport()
	if err := trans.Listen(*listenAddr); err != nil {
		log.Fatalf("listen: %v", err)
	}

	store := kademlia.NewMemoryStore()
	node := kademlia.NewNode(self, trans, store)
	node.Run()

	fmt.Printf("Node ID: %s\n", self.ID)
	fmt.Printf("Listening on %s\n", *listenAddr)

	if *bootstrapAddr != "" {
		bootstrapContact := kademlia.Contact{
			ID:   kademlia.NodeID{}, // unknown, will learn from response
			Addr: resolveUDPAddr(*bootstrapAddr),
		}
		fmt.Printf("Bootstrapping with %s ...\n", *bootstrapAddr)
		if err := node.Bootstrap(bootstrapContact); err != nil {
			log.Printf("bootstrap: %v", err)
		} else {
			fmt.Printf("Bootstrapped. Routing table has %d entries.\n", node.RoutingTable().Size())
		}
	}

	cli(node)
}

func resolveAddr(addr string) *net.UDPAddr {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host = "0.0.0.0"
		port = addr
	}
	if host == "" {
		host = "0.0.0.0"
	}
	return &net.UDPAddr{IP: net.ParseIP(host), Port: parseInt(port)}
}

func resolveUDPAddr(addr string) *net.UDPAddr {
	u, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		log.Fatalf("resolve %s: %v", addr, err)
	}
	return u
}

func parseInt(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

func cli(node *kademlia.Node) {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("\nCommands: store <key> <value>, get <key>, lookup <target>, info, exit")
	for {
		fmt.Print("> ")
		if !scanner.Scan() {
			break
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}

		switch parts[0] {
		case "store":
			if len(parts) < 3 {
				fmt.Println("usage: store <key> <value>")
				continue
			}
			key := kademlia.NewNodeID([]byte(parts[1]))
			value := []byte(strings.Join(parts[2:], " "))
			if err := node.Store(key, value); err != nil {
				fmt.Printf("store error: %v\n", err)
			} else {
				fmt.Printf("stored key=%s\n", key)
			}

		case "get":
			if len(parts) < 2 {
				fmt.Println("usage: get <key>")
				continue
			}
			key := kademlia.NewNodeID([]byte(parts[1]))
			val, closest, err := node.FindValue(key)
			if err != nil {
				fmt.Printf("find error: %v\n", err)
			} else if val != nil {
				fmt.Printf("value: %s\n", string(val))
			} else {
				fmt.Printf("not found, closest nodes:\n")
				for _, c := range closest {
					fmt.Printf("  %s  %s\n", c.ID, c.Addr)
				}
			}

		case "lookup":
			if len(parts) < 2 {
				fmt.Println("usage: lookup <target-hex>")
				continue
			}
			target, err := kademlia.NodeIDFromString(parts[1])
			if err != nil {
				target = kademlia.NewNodeID([]byte(parts[1]))
			}
			closest, err := node.Lookup(target)
			if err != nil {
				fmt.Printf("lookup error: %v\n", err)
			} else {
				fmt.Printf("closest %d nodes to %s:\n", len(closest), target)
				for _, c := range closest {
					fmt.Printf("  %s  %s\n", c.ID, c.Addr)
				}
			}

		case "info":
			fmt.Printf("Node ID: %s\n", node.Self().ID)
			fmt.Printf("Addr: %s\n", node.Self().Addr)
			fmt.Printf("Routing table size: %d\n", node.RoutingTable().Size())

		case "exit", "quit":
			fmt.Println("stopping...")
			node.Stop()
			return

		default:
			fmt.Println("commands: store <key> <value>, get <key>, lookup <target>, info, exit")
		}
	}
}
