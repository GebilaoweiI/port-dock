package discovery

import (
	"encoding/binary"
	"net"
	"reflect"
	"testing"

	"portdock/internal/model"
)

func putTCP4Row(buf []byte, addr [4]byte, port uint16, pid uint32) {
	// dwState
	binary.LittleEndian.PutUint32(buf[0:4], 2)
	copy(buf[4:8], addr[:]) // 网络序地址，按内存原样拷贝
	// dwLocalPort: 低 16 位为网络字节序，写回内存字节 [portHi, portLo]
	buf[8] = byte(port >> 8)
	buf[9] = byte(port)
	binary.LittleEndian.PutUint32(buf[20:24], pid)
}

func TestParseTCP4Table(t *testing.T) {
	buf := make([]byte, 4+3*24)
	binary.LittleEndian.PutUint32(buf[0:4], 3)
	putTCP4Row(buf[4:28], [4]byte{127, 0, 0, 1}, 8080, 100)
	putTCP4Row(buf[28:52], [4]byte{0, 0, 0, 0}, 3306, 200)
	putTCP4Row(buf[52:76], [4]byte{192, 168, 1, 5}, 65535, 300)

	got := parseTCP4Table(buf)
	want := []model.Listener{
		{Proto: "tcp", Addr: "127.0.0.1", Port: 8080, PID: 100},
		{Proto: "tcp", Addr: "0.0.0.0", Port: 3306, PID: 200},
		{Proto: "tcp", Addr: "192.168.1.5", Port: 65535, PID: 300},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestParseTCP4Truncated(t *testing.T) {
	buf := make([]byte, 4+24+10) // 声称 2 条但第二条不完整
	binary.LittleEndian.PutUint32(buf[0:4], 2)
	putTCP4Row(buf[4:28], [4]byte{127, 0, 0, 1}, 8080, 100)
	got := parseTCP4Table(buf)
	if len(got) != 1 || got[0].Port != 8080 {
		t.Fatalf("truncated table should yield only complete rows: %+v", got)
	}
	if got := parseTCP4Table(nil); len(got) != 0 {
		t.Fatalf("nil buf: %+v", got)
	}
	if got := parseTCP4Table([]byte{1, 2}); len(got) != 0 {
		t.Fatalf("short buf: %+v", got)
	}
}

func TestParseTCP4SkipsZeroPort(t *testing.T) {
	buf := make([]byte, 4+24)
	binary.LittleEndian.PutUint32(buf[0:4], 1)
	putTCP4Row(buf[4:28], [4]byte{127, 0, 0, 1}, 0, 100)
	if got := parseTCP4Table(buf); len(got) != 0 {
		t.Fatalf("port 0 row should be skipped: %+v", got)
	}
}

func putTCP6Row(buf []byte, addr net.IP, port uint16, pid uint32) {
	a16 := addr.To16()
	copy(buf[0:16], a16)
	buf[20] = byte(port >> 8)
	buf[21] = byte(port)
	binary.LittleEndian.PutUint32(buf[48:52], 2)
	binary.LittleEndian.PutUint32(buf[52:56], pid)
}

func TestParseTCP6Table(t *testing.T) {
	buf := make([]byte, 4+2*56)
	binary.LittleEndian.PutUint32(buf[0:4], 2)
	putTCP6Row(buf[4:60], net.ParseIP("::"), 8080, 100)
	putTCP6Row(buf[60:116], net.ParseIP("::1"), 6379, 400)
	got := parseTCP6Table(buf)
	want := []model.Listener{
		{Proto: "tcp", Addr: "::", Port: 8080, PID: 100},
		{Proto: "tcp", Addr: "::1", Port: 6379, PID: 400},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if got := parseTCP6Table(buf[:30]); len(got) != 0 {
		t.Fatalf("truncated v6 should be empty: %+v", got)
	}
}
