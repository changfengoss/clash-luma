package mobile

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestPacketBatch(t *testing.T) {
	d := &packetDevice{serial: packetSerial.Add(1), out: make(chan []byte, 32), done: make(chan struct{})}
	before := active.Swap(d)
	defer active.Store(before)
	for i := range 19 {
		d.out <- []byte{0x45, byte(i)}
	}
	if OutputBatch(d.serial+1) != nil {
		t.Fatal("old writer stole new packets")
	}
	for _, start := range []int{0, 16} {
		buf := OutputBatch(d.serial)
		want := min(16, 19-start)
		if len(buf) != 4*want {
			t.Fatal(len(buf))
		}
		for i := range want {
			if binary.BigEndian.Uint16(buf) != 2 || buf[3] != byte(start+i) {
				t.Fatal("frame order")
			}
			buf = buf[4:]
		}
	}
	done := make(chan bool, 1)
	go func() { done <- OutputBatch(d.serial) == nil }()
	d.Close()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("late packet")
		}
	case <-time.After(time.Second):
		t.Fatal("writer did not stop")
	}
}
