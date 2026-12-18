package discovery

import (
	"encoding/binary"
	"net"

	"portdock/internal/model"
)

const (
	tcp4RowSize = 24
	tcp6RowSize = 56
)

// swapPort 把 Win32 表里的端口字段（低 16 位为网络字节序）转成本机端口号。
func swapPort(v uint32) uint16 {
	return uint16(v&0xff)<<8 | uint16((v>>8)&0xff)
}

// parseTCP4Table 解析 MIB_TCPTABLE_OWNER_PID（TCP_TABLE_OWNER_PID_LISTENER）。
func parseTCP4Table(buf []byte) []model.Listener {
	if len(buf) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(buf[:4]))
	if max := (len(buf) - 4) / tcp4RowSize; n > max {
		n = max
	}
	out := make([]model.Listener, 0, n)
	for i := 0; i < n; i++ {
		off := 4 + i*tcp4RowSize
		row := buf[off : off+tcp4RowSize]
		port := swapPort(binary.LittleEndian.Uint32(row[8:12]))
		if port == 0 {
			continue
		}
		// dwLocalAddr 按网络序存放，内存里即 4 个网络序字节。
		addr := net.IPv4(row[4], row[5], row[6], row[7]).String()
		pid := binary.LittleEndian.Uint32(row[20:24])
		out = append(out, model.Listener{Proto: "tcp", Addr: addr, Port: port, PID: pid})
	}
	return out
}

// parseTCP6Table 解析 MIB_TCP6TABLE_OWNER_PID（TCP_TABLE_OWNER_PID_LISTENER）。
func parseTCP6Table(buf []byte) []model.Listener {
	if len(buf) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(buf[:4]))
	if max := (len(buf) - 4) / tcp6RowSize; n > max {
		n = max
	}
	out := make([]model.Listener, 0, n)
	for i := 0; i < n; i++ {
		off := 4 + i*tcp6RowSize
		row := buf[off : off+tcp6RowSize]
		port := swapPort(binary.LittleEndian.Uint32(row[20:24]))
		if port == 0 {
			continue
		}
		addr := net.IP(row[0:16]).String()
		pid := binary.LittleEndian.Uint32(row[52:56])
		out = append(out, model.Listener{Proto: "tcp", Addr: addr, Port: port, PID: pid})
	}
	return out
}
