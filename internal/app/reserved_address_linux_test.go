// SPDX-License-Identifier: Apache-2.0

package app

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"syscall"
	"testing"
)

// reservedAddress returns a loopback address nothing listens on, its port handed to no other program until t ends.
func reservedAddress(t *testing.T) string {
	t.Helper()
	socket, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("opening a socket: %v", err)
	}
	t.Cleanup(func() { _ = syscall.Close(socket) })
	if err := errors.Join(
		syscall.SetsockoptInt(socket, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1),
		syscall.Bind(socket, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}),
	); err != nil {
		t.Fatalf("reserving a port: %v", err)
	}
	boundAddress, err := syscall.Getsockname(socket)
	if err != nil {
		t.Fatalf("reading the reserved port: %v", err)
	}
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(boundAddress.(*syscall.SockaddrInet4).Port))
}

// exclusiveBindError returns the error of binding address on a socket that shares its port with no other.
func exclusiveBindError(t *testing.T, address string) error {
	t.Helper()
	socket, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("opening a socket: %v", err)
	}
	defer func() { _ = syscall.Close(socket) }()
	addrPort := netip.MustParseAddrPort(address)
	return syscall.Bind(socket, &syscall.SockaddrInet4{Port: int(addrPort.Port()), Addr: addrPort.Addr().As4()})
}

func TestReservedAddressStaysFreeForAListenerThatNamesIt(t *testing.T) {
	t.Parallel()

	address := reservedAddress(t)

	if err := exclusiveBindError(t, address); !errors.Is(err, syscall.EADDRINUSE) {
		t.Errorf("binding %s = %v, want its port reserved so no other program is handed it", address, err)
	}
	if err := nothingOn(address); err != nil {
		t.Error(err)
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("listening on the reserved address: %v", err)
	}
	_ = listener.Close()
}
