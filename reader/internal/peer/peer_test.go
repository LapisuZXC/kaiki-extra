package peer_test

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"testing"

	"github.com/LapisuZXC/kaiki-extra/reader/internal/peer"
)

func TestOwnSockets(t *testing.T) {
	for _, host := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(host, func(t *testing.T) {
			l, err := net.Listen("tcp", host)
			if err != nil {
				t.Skip(err)
			}
			defer func() { _ = l.Close() }()
			c, err := net.Dial("tcp", l.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = c.Close() }()
			client, server := netip.MustParseAddrPort(c.LocalAddr().String()), netip.MustParseAddrPort(l.Addr().String())
			if uid, err := peer.UID(client, server); err != nil || uid != os.Getuid() {
				t.Errorf("client: %d %v", uid, err)
			}
			if uid, err := peer.Listener(server); err != nil || uid != os.Getuid() {
				t.Errorf("listener: %d %v", uid, err)
			}
			if _, err := peer.UID(client, netip.AddrPortFrom(server.Addr(), 1)); !errors.Is(err, peer.ErrUnknown) {
				t.Errorf("a foreign pair: %v", err)
			}
		})
	}
}

func TestAListenerOnEveryAddress(t *testing.T) {
	l, err := net.Listen("tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	port := netip.MustParseAddrPort(l.Addr().String()).Port()
	if uid, err := peer.Listener(netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)); err != nil || uid != os.Getuid() {
		t.Errorf("%d %v", uid, err)
	}
}
