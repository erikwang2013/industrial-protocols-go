// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package kernel

// CRC16Modbus computes the CRC-16/MODBUS checksum (poly 0xA001, init 0xFFFF).
func CRC16Modbus(data []byte) uint16 {
	var crc uint16 = 0xFFFF
	for _, b := range data {
		crc ^= uint16(b)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}
