package host

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

const (
	MaxRequestSize  = 64 << 20
	MaxResponseSize = 1 << 20
)

var ErrTooLarge = errors.New("host: message too large")

func Read(r io.Reader, v any) error {
	var size uint32
	if err := binary.Read(r, binary.LittleEndian, &size); err != nil {
		return fmt.Errorf("host: read length: %w", err)
	}
	if size > MaxRequestSize {
		return ErrTooLarge
	}
	buf := make([]byte, size)
	if _, err := io.ReadFull(r, buf); err != nil {
		return fmt.Errorf("host: read message: %w", err)
	}
	if err := json.Unmarshal(buf, v); err != nil {
		return fmt.Errorf("host: decode message: %w", err)
	}
	return nil
}

func Write(w io.Writer, v any) error {
	buf, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("host: encode message: %w", err)
	}
	if len(buf) > MaxResponseSize {
		return ErrTooLarge
	}
	frame := make([]byte, 4+len(buf))
	binary.LittleEndian.PutUint32(frame, uint32(len(buf))) //nolint:gosec
	copy(frame[4:], buf)
	if _, err := w.Write(frame); err != nil {
		return fmt.Errorf("host: write message: %w", err)
	}
	return nil
}
