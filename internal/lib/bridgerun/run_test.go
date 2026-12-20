package bridgerun

import "testing"

func TestCappedBufferReportsFullWrites(t *testing.T) {
	var c cappedBuffer
	big := make([]byte, 3<<20)
	n, err := c.Write(big)
	if err != nil || n != len(big) {
		t.Fatalf("Write = %d, %v; want %d, nil", n, err, len(big))
	}
	if c.buf.Len() != 1<<20 {
		t.Fatalf("kept %d bytes, want %d", c.buf.Len(), 1<<20)
	}
}
