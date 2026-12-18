package host

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
)

type message struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func TestRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	in := message{Type: "ping", Text: "Привет"}
	if err := Write(&buf, in); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if got := binary.LittleEndian.Uint32(buf.Bytes()[:4]); int(got) != buf.Len()-4 {
		t.Fatalf("length prefix = %d, body = %d", got, buf.Len()-4)
	}
	var out message
	if err := Read(&buf, &out); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if out != in {
		t.Fatalf("got %+v, want %+v", out, in)
	}
}

func TestWriteTooLarge(t *testing.T) {
	err := Write(&bytes.Buffer{}, message{Text: strings.Repeat("x", MaxResponseSize)})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestReadErrors(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
	}{
		{"empty", nil},
		{"short length", []byte{1, 0}},
		{"truncated body", append(binary.LittleEndian.AppendUint32(nil, 10), '{')},
		{"invalid json", append(binary.LittleEndian.AppendUint32(nil, 1), '{')},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var m message
			if err := Read(bytes.NewReader(tt.input), &m); err == nil {
				t.Fatal("Read: want error")
			}
		})
	}
}

func TestReadTooLarge(t *testing.T) {
	var m message
	err := Read(bytes.NewReader(binary.LittleEndian.AppendUint32(nil, MaxRequestSize+1)), &m)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}
