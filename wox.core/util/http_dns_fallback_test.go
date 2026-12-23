package util

import (
	"context"
	"encoding/binary"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestResolveHostWithFallbackDNSAdvancesAfterUDPTimeout(t *testing.T) {
	// First UDP listener acts as a blackhole (accepts packets, never replies), simulating 1.1.1.1:53 i/o timeout.
	blackholeConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blackhole udp: %v", err)
	}
	defer blackholeConn.Close()

	var blackholeQueries atomic.Int32
	go func() {
		buf := make([]byte, 512)
		for {
			_, _, readErr := blackholeConn.ReadFrom(buf)
			if readErr != nil {
				return
			}
			blackholeQueries.Add(1)
		}
	}()

	// Second UDP listener replies to A queries with 127.0.0.1 and AAAA queries with empty NOERROR.
	healthyConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen healthy udp: %v", err)
	}
	defer healthyConn.Close()

	var healthyQueries atomic.Int32
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, readErr := healthyConn.ReadFrom(buf)
			if readErr != nil {
				return
			}
			healthyQueries.Add(1)
			resp := buildMockDNSResponse(buf[:n])
			if len(resp) > 0 {
				_, _ = healthyConn.WriteTo(resp, addr)
			}
		}
	}()

	dnsAddr, ips, err := resolveHostWithFallbackDNS(
		context.Background(),
		"wox.example.test",
		[]string{blackholeConn.LocalAddr().String(), healthyConn.LocalAddr().String()},
		150*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("resolveHostWithFallbackDNS returned error: %v", err)
	}
	if dnsAddr != healthyConn.LocalAddr().String() {
		t.Fatalf("dnsAddr = %q, want %q", dnsAddr, healthyConn.LocalAddr().String())
	}
	if len(ips) == 0 || !ips[0].IP.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("unexpected resolved IPs: %+v", ips)
	}
	if blackholeQueries.Load() == 0 {
		t.Fatal("expected blackhole DNS server to be queried first")
	}
	if healthyQueries.Load() == 0 {
		t.Fatal("expected healthy fallback DNS server to be queried after timeout")
	}
}

func buildMockDNSResponse(query []byte) []byte {
	if len(query) < 12 {
		return nil
	}
	offset := 12
	for offset < len(query) {
		labelLen := int(query[offset])
		offset++
		if labelLen == 0 {
			break
		}
		if offset+labelLen > len(query) {
			return nil
		}
		offset += labelLen
	}
	if offset+4 > len(query) {
		return nil
	}
	qtype := binary.BigEndian.Uint16(query[offset : offset+2])
	questionEnd := offset + 4

	resp := make([]byte, 0, questionEnd+16)
	resp = append(resp, query[0], query[1]) // transaction ID
	resp = append(resp, 0x81, 0x80)         // standard response, recursion available, NOERROR
	resp = append(resp, 0x00, 0x01)         // QDCOUNT = 1
	if qtype == 1 {
		resp = append(resp, 0x00, 0x01) // ANCOUNT = 1
	} else {
		resp = append(resp, 0x00, 0x00) // ANCOUNT = 0 (e.g., AAAA)
	}
	resp = append(resp, 0x00, 0x00, 0x00, 0x00) // NSCOUNT, ARCOUNT = 0
	resp = append(resp, query[12:questionEnd]...)

	if qtype == 1 {
		// Pointer to QNAME at offset 12, TYPE=A, CLASS=IN, TTL=60, RDLENGTH=4, RDATA=127.0.0.1
		resp = append(resp,
			0xc0, 0x0c,
			0x00, 0x01,
			0x00, 0x01,
			0x00, 0x00, 0x00, 0x3c,
			0x00, 0x04,
			127, 0, 0, 1,
		)
	}
	return resp
}

func TestDialWithFallbackDNSConnectsViaHealthyServerAfterTimeout(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	defer listener.Close()

	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			_ = conn.Close()
		}
	}()

	blackholeConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blackhole udp: %v", err)
	}
	defer blackholeConn.Close()

	var blackholeQueries atomic.Int32
	go func() {
		buf := make([]byte, 512)
		for {
			_, _, readErr := blackholeConn.ReadFrom(buf)
			if readErr != nil {
				return
			}
			blackholeQueries.Add(1)
		}
	}()

	healthyConn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen healthy udp: %v", err)
	}
	defer healthyConn.Close()

	var healthyQueries atomic.Int32
	go func() {
		buf := make([]byte, 512)
		for {
			n, addr, readErr := healthyConn.ReadFrom(buf)
			if readErr != nil {
				return
			}
			healthyQueries.Add(1)
			resp := buildMockDNSResponse(buf[:n])
			if len(resp) > 0 {
				_, _ = healthyConn.WriteTo(resp, addr)
			}
		}
	}()

	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener addr: %v", err)
	}

	conn, err := dialWithFallbackDNS(
		context.Background(),
		"tcp",
		net.JoinHostPort("wox.example.test", port),
		[]string{blackholeConn.LocalAddr().String(), healthyConn.LocalAddr().String()},
		150*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("dialWithFallbackDNS returned error: %v", err)
	}
	_ = conn.Close()

	if blackholeQueries.Load() == 0 {
		t.Fatal("expected blackhole DNS server to be queried first")
	}
	if healthyQueries.Load() == 0 {
		t.Fatal("expected healthy fallback DNS server to be queried after timeout")
	}
}
