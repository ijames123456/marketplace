package main

import "testing"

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
