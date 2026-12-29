// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package pci

import (
	"fmt"
	"os"
	"regexp"

	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

var bdfPattern = regexp.MustCompile(`^[0-9a-fA-F]{4}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7]$`)

// PCIDriver opens a PCI device config space via sysfs and wraps it
// as a transport.Transport for use with the PCI protocol codec.
//
// The busAddr is the BDF (bus:device.function) identifier, e.g. "0000:00:1f.3".
// The driver opens /sys/bus/pci/devices/<busAddr>/config in read-write mode.
type PCIDriver struct {
	dev     *os.File
	busAddr string
}

// NewPCIDriver opens the sysfs config space for the given PCI BDF address.
// Requires root privileges or appropriate capabilities (CAP_SYS_ADMIN).
func NewPCIDriver(busAddr string) (*PCIDriver, error) {
	if !bdfPattern.MatchString(busAddr) {
		return nil, fmt.Errorf("pci: invalid BDF address %q", busAddr)
	}
	path := fmt.Sprintf("/sys/bus/pci/devices/%s/config", busAddr)
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("pci: open %s: %w", path, err)
	}
	return &PCIDriver{dev: f, busAddr: busAddr}, nil
}

// Transport returns a SerialTransport backed by the PCI config space file.
func (d *PCIDriver) Transport() transport.Transport {
	tr, _ := transport.NewSerial(d.dev, d.busAddr)
	return tr
}

// Close closes the PCI config space file.
func (d *PCIDriver) Close() error { return d.dev.Close() }
