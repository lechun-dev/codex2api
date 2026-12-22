package proxy

import (
	"errors"
	"strings"
	"testing"
)

func TestImageSSEStreamAllowsLinesAboveDefaultLimit(t *testing.T) {
	// One image result arrives as a single base64 data line.
	data := strings.Repeat("a", maxSSELineBytes+1024)
	line := "data: " + data + "\n\n"

	if err := ReadSSEStreamWithEvent(strings.NewReader(line), func(string, []byte) bool { return true }); !errors.Is(err, errSSELineTooLong) {
		t.Fatalf("default limit should reject the oversized line, got %v", err)
	}

	var got int
	if err := readImageSSEStreamWithEvent(strings.NewReader(line), func(_ string, eventData []byte) bool {
		got = len(eventData)
		return true
	}); err != nil {
		t.Fatalf("image stream should accept the line: %v", err)
	}
	if got != len(data) {
		t.Fatalf("image event data = %d bytes, want %d", got, len(data))
	}
}

func TestImageSSEStreamAllowsLargeMultiLineEvents(t *testing.T) {
	chunk := "data: " + strings.Repeat("b", 1<<20) + "\n"
	payload := strings.Repeat(chunk, 9) + "\n"
	if err := ReadSSEStreamWithEvent(strings.NewReader(payload), func(string, []byte) bool { return true }); !errors.Is(err, errSSEEventTooLarge) {
		t.Fatalf("default limit should reject the oversized event, got %v", err)
	}
	if err := readImageSSEStreamWithEvent(strings.NewReader(payload), func(string, []byte) bool { return true }); err != nil {
		t.Fatalf("image stream should accept the >8 MiB event: %v", err)
	}
}
