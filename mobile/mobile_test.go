package mobile

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

// Construct an IPv4/UDP question for box.test. No device, VPN permission,
// remote DNS or upstream node is needed to exercise both directions.
func query(destination []byte) []byte {
	p := []byte{
		0x45, 0, 0, 0, 0, 1, 0, 0, 64, 17, 0, 0, 10, 63, 0, 1, 10, 63, 0, 2,
		0x98, 0x76, 0, 53, 0, 0, 0, 0,
		0x23, 0x42, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0,
		3, 'b', 'o', 'x', 4, 't', 'e', 's', 't', 0, 0, 1, 0, 1,
	}
	copy(p[16:20], destination)
	binary.BigEndian.PutUint16(p[2:], uint16(len(p)))
	binary.BigEndian.PutUint16(p[24:], uint16(len(p)-20))
	sum := uint32(0)
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(p[i:]))
	}
	for sum > 65535 {
		sum = sum>>16 + sum&65535
	}
	binary.BigEndian.PutUint16(p[10:], ^uint16(sum))
	return p
}

func TestPacketFlow(t *testing.T) {
	// Each repetition owns a new temporary app directory.
	defer func() { Stop(); instance = nil }()
	if err := ConfigureSecure(t.TempDir(), make([]byte, 32), false); err != nil {
		t.Fatal(err)
	}
	resp := Call(`{"action":"save","profile":{"name":"packets","port":7890,"yaml":"hosts: {box.test: 192.0.2.7}\nrules: [\"MATCH,DIRECT\"]"}}`)
	if strings.Contains(resp, "error") {
		t.Fatal(resp)
	}
	for i := 0; i < 2; i++ {
		dst := []byte{10, 63, 0, 2}
		if i == 1 {
			// A non-virtual address on port 53 must be intercepted locally. The
			// internal hosts entry answers without contacting any DNS provider.
			dst = []byte{192, 0, 2, 53}
			response := Call(`{"action":"save","profile":{"name":"protected","port":7890,"policy":{"strictDNS":true,"dns":["https://127.0.0.1/dns-query"]},"yaml":"hosts: {box.test: 192.0.2.7}\nrules: [\"MATCH,REJECT\"]"}}`)
			if !strings.Contains(response, `"strictDNS":true`) {
				t.Fatal(response)
			}
		}
		if err := StartPackets(); err != nil {
			t.Fatal(err)
		}
		defer Stop()
		NetworkChanged()
		NetworkChanged()
		done := make(chan []byte, 1)
		go func() { done <- Output() }()
		Input(query(dst))
		select {
		case p := <-done:
			if len(p) < 44 || !bytes.Equal(p[12:20], append(dst, 10, 63, 0, 1)) || !bytes.Contains(p, []byte{192, 0, 2, 7}) {
				t.Fatalf("invalid DNS reply %x", p)
			}
		case <-time.After(4 * time.Second):
			t.Fatal("no DNS response")
		}
		Stop()
	}
}
