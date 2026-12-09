package main

import (
	"net"
	"net/http"
	"testing"
)

// TestRequireOtherPort checks that MCP may not share the REST port, whatever
// the hosts are, and that a malformed address is an error.
func TestRequireOtherPort(t *testing.T) {
	tests := []struct {
		rest, mcp string
		wantErr   bool
	}{
		{":8080", "127.0.0.1:8081", false},
		{":8080", "127.0.0.1:8080", true},
		{"127.0.0.1:8080", "localhost:8080", true},
		{":8080", "127.0.0.1", true},
		{"8080", "127.0.0.1:8081", true},
	}
	for _, tc := range tests {
		if err := requireOtherPort(tc.rest, tc.mcp); (err != nil) != tc.wantErr {
			t.Errorf("requireOtherPort(%q, %q) error = %v, wantErr %v", tc.rest, tc.mcp, err, tc.wantErr)
		}
	}
}

// TestListenAllReleasesPortsOnFailure checks that when the second address is
// busy, listenAll returns an error and frees the first address again, so the
// process never half-starts.
func TestListenAllReleasesPortsOnFailure(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freeAddr := free.Addr().String()
	_ = free.Close() // keep only the address; listenAll must bind it itself

	servers := []*http.Server{{Addr: freeAddr}, {Addr: busy.Addr().String()}}
	if _, err := listenAll(servers); err == nil {
		t.Fatal("listenAll succeeded although the second port is busy")
	}
	again, err := net.Listen("tcp", freeAddr) // fails if listenAll leaked the first listener
	if err != nil {
		t.Fatalf("first address was not released: %v", err)
	}
	_ = again.Close()
}

// TestRequireLoopback checks which -mcp-addr values are accepted. Only a
// loopback address is allowed, because MCP has no authentication yet.
func TestRequireLoopback(t *testing.T) {
	tests := []struct {
		addr    string
		wantErr bool
	}{
		{"127.0.0.1:8081", false},
		{"[::1]:8081", false},
		{"localhost:8081", false},
		{"127.0.0.2:8081", false}, // the whole 127.0.0.0/8 block is loopback
		{":8081", true},           // empty host = every interface
		{"0.0.0.0:8081", true},
		{"[::]:8081", true},
		{"192.168.1.10:8081", true},
		{"example.com:8081", true}, // a name is never resolved
		{"127.0.0.1", true},        // no port
	}
	for _, tc := range tests {
		t.Run(tc.addr, func(t *testing.T) {
			if err := requireLoopback(tc.addr); (err != nil) != tc.wantErr {
				t.Errorf("requireLoopback(%q) error = %v, wantErr %v", tc.addr, err, tc.wantErr)
			}
		})
	}
}
