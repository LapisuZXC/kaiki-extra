// Package peer tells which user holds the other end of a loopback connection.
// A port on localhost is open to every user of the machine; the kernel's socket
// table says who is asking, so no password has to be put into the address.
package peer

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

// ErrUnknown says the kernel lists no such socket.
var ErrUnknown = errors.New("no such socket")

const listening = "0A"

// UID returns the user whose socket runs from client to server.
func UID(client, server netip.AddrPort) (int, error) {
	from, to := entry(client), entry(server)
	return find(client.Addr(), func(f []string) bool { return f[1] == from && f[2] == to })
}

// Listener returns the user who listens at this address, or at all of its family.
func Listener(at netip.AddrPort) (int, error) {
	every := netip.IPv4Unspecified()
	if at.Addr().Is6() {
		every = netip.IPv6Unspecified()
	}
	one, all := entry(at), entry(netip.AddrPortFrom(every, at.Port()))
	return find(at.Addr(), func(f []string) bool { return (f[1] == one || f[1] == all) && f[3] == listening })
}

func find(family netip.Addr, match func([]string) bool) (int, error) {
	name := "/proc/net/tcp"
	if family.Is6() {
		name = "/proc/net/tcp6"
	}
	f, err := os.Open(name) //nolint:gosec // one of two fixed names
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	s := bufio.NewScanner(f)
	for s.Scan() {
		if w := strings.Fields(s.Text()); len(w) > 7 && match(w) {
			return strconv.Atoi(w[7])
		}
	}
	if err := s.Err(); err != nil {
		return 0, err
	}
	return 0, ErrUnknown
}

// entry writes an address as the kernel does: 32 bit words in the machine's order.
func entry(a netip.AddrPort) string {
	b := a.Addr().AsSlice()
	for i := 0; i+4 <= len(b); i += 4 {
		binary.NativeEndian.PutUint32(b[i:], binary.BigEndian.Uint32(b[i:]))
	}
	return fmt.Sprintf("%s:%04X", strings.ToUpper(hex.EncodeToString(b)), a.Port())
}
