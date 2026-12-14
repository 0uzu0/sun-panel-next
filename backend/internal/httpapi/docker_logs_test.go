package httpapi

import (
	"encoding/binary"
	"testing"
)

func TestDecodeDockerMultiplexedLogs(t *testing.T) {
	payload := []byte("container started\n")
	frame := make([]byte, 8+len(payload))
	frame[0] = 1
	binary.BigEndian.PutUint32(frame[4:8], uint32(len(payload)))
	copy(frame[8:], payload)
	if got := decodeDockerLogs(frame); got != string(payload) {
		t.Fatalf("decoded logs = %q", got)
	}
	if got := decodeDockerLogs([]byte("plain tty output")); got != "plain tty output" {
		t.Fatalf("plain logs changed: %q", got)
	}
}
