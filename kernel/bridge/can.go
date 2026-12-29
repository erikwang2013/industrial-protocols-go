// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

//go:build linux

package bridge

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
	"unsafe"

	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// CAN_RAW protocol constant not exported by syscall.
const canRaw = 1 // syscall.CAN_RAW

// CANFrameSize is the size of Linux struct can_frame:
// can_id(4) + can_dlc(1) + pad(3) + data[8].
const CANFrameSize = 16

const (
	canEffFlag = 0x80000000
	canIDMask  = 0x1FFFFFFF
)

// CANFrame represents a single CAN bus frame.
type CANFrame struct {
	ID   uint32
	Data []byte
	Ext  bool
}

// MarshalCANFrame encodes f as a 16-byte SocketCAN struct can_frame.
func MarshalCANFrame(f CANFrame) ([]byte, error) {
	if len(f.Data) > 8 {
		return nil, fmt.Errorf("can: payload length %d exceeds 8 bytes", len(f.Data))
	}
	buf := make([]byte, CANFrameSize)
	id := f.ID & canIDMask
	if f.Ext {
		id |= canEffFlag
	}
	binary.LittleEndian.PutUint32(buf[0:4], id)
	buf[4] = byte(len(f.Data))
	copy(buf[8:16], f.Data)
	return buf, nil
}

// UnmarshalCANFrame parses a SocketCAN struct can_frame into a CANFrame.
func UnmarshalCANFrame(data []byte) (CANFrame, error) {
	if len(data) < CANFrameSize {
		return CANFrame{}, fmt.Errorf("can: frame too short (%d bytes)", len(data))
	}
	raw := binary.LittleEndian.Uint32(data[0:4])
	dlc := int(data[4])
	if dlc > 8 {
		dlc = 8
	}
	payload := make([]byte, dlc)
	copy(payload, data[8:8+dlc])
	return CANFrame{ID: raw & canIDMask, Data: payload, Ext: raw&canEffFlag != 0}, nil
}

// CANBridge is a Bridge implementation for Linux SocketCAN interfaces.
type CANBridge struct {
	mu      sync.Mutex
	iface   string
	fd      int
	running bool
	closed  bool
}

// NewCANBridge creates a new CANBridge for the given SocketCAN interface (e.g. "vcan0", "can0").
func NewCANBridge(iface string) *CANBridge {
	return &CANBridge{iface: iface, fd: -1}
}

// Start opens a CAN_RAW socket and binds it to the named interface.
func (b *CANBridge) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fd >= 0 {
		return errors.New("can: bridge already started")
	}
	ifi, err := net.InterfaceByName(b.iface)
	if err != nil {
		return fmt.Errorf("can: interface %s: %w", b.iface, err)
	}
	fd, err := syscall.Socket(syscall.AF_CAN, syscall.SOCK_RAW, canRaw)
	if err != nil {
		return fmt.Errorf("can: socket: %w", err)
	}
	// struct sockaddr_can { sa_family_t can_family; int can_ifindex; ... }
	var addr struct {
		Family  uint16
		Pad     uint16
		Ifindex int32
		Addr    [8]byte
	}
	addr.Family = syscall.AF_CAN
	addr.Ifindex = int32(ifi.Index)
	if _, _, errno := syscall.Syscall(syscall.SYS_BIND, uintptr(fd), uintptr(unsafe.Pointer(&addr)), unsafe.Sizeof(addr)); errno != 0 {
		syscall.Close(fd)
		return fmt.Errorf("can: bind %s: %w", b.iface, errno)
	}
	b.fd = fd
	b.closed = false
	b.running = true
	return nil
}

// Stop closes the socket and marks the bridge as stopped. Safe to call twice.
func (b *CANBridge) Stop() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = false
	b.closed = true
	if b.fd >= 0 {
		fd := b.fd
		b.fd = -1
		return syscall.Close(fd)
	}
	return nil
}

// Transport returns a transport.Transport backed by the CAN socket.
func (b *CANBridge) Transport() transport.Transport {
	return &canTransport{b: b}
}

func (b *CANBridge) currentFD() (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.fd < 0 || b.closed {
		return -1, net.ErrClosed
	}
	return b.fd, nil
}

type canTransport struct {
	b *CANBridge
}

func (t *canTransport) Read(p []byte) (int, error) {
	fd, err := t.b.currentFD()
	if err != nil {
		return 0, err
	}
	return syscall.Read(fd, p)
}

func (t *canTransport) Write(p []byte) (int, error) {
	fd, err := t.b.currentFD()
	if err != nil {
		return 0, err
	}
	return syscall.Write(fd, p)
}

func (t *canTransport) Close() error {
	return t.b.Stop()
}

func (t *canTransport) Addr() string { return t.b.iface }

func (t *canTransport) Alive() bool {
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	return t.b.fd >= 0 && !t.b.closed
}
