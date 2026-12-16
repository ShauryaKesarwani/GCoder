package process

import (
	"bytes"
	"strings"
	"sync"
	"unicode"
)

// Leave room inside the 16 KiB tool result for status and truncation text.
const outputBytes = 15 * 1024

// Keep a bounded beginning and end for the model. Only the beginning is
// streamed to the terminal. Continue consuming bytes after both limits.
type capture struct {
	// A background job can receive a status request while a pipe is writing.
	mu         sync.Mutex
	head, tail []byte
	truncated  bool
	pending    []byte
	streamed   int
	limit      int
	clean      func(string) string
	live       func(string)
}

func (out *capture) Write(data []byte) (int, error) {
	out.mu.Lock()
	defer out.mu.Unlock()
	size := len(data)
	out.stream(data)
	half := max(outputBytes, out.limit) / 2
	first := min(half-len(out.head), size)
	out.head = append(out.head, data[:first]...)
	data = data[first:]
	if len(data)+len(out.tail) > half {
		out.truncated = true
		keep := max(0, half-len(data))
		out.tail = append(out.tail[:0], out.tail[len(out.tail)-keep:]...)
		data = data[max(0, len(data)-half):]
	}
	out.tail = append(out.tail, data...)
	return size, nil
}

// Buffer incomplete lines so a credential split between writes is redacted
// as a single value. Never print an unfinished line at the streaming limit.
func (out *capture) stream(data []byte) {
	if out.live == nil || out.streamed >= outputBytes {
		return
	}
	part := data[:min(len(data), outputBytes-out.streamed)]
	out.streamed += len(part)
	out.pending = append(out.pending, part...)
	if end := bytes.LastIndexByte(out.pending, '\n'); end >= 0 {
		out.live(out.sanitize(out.pending[:end+1]))
		out.pending = append(out.pending[:0], out.pending[end+1:]...)
	}
	if out.streamed == outputBytes {
		out.live("[live output limit reached]\n")
		out.pending = nil
	}
}

func (out *capture) sanitize(data []byte) string {
	text := strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, string(data))
	if out.clean != nil {
		return out.clean(text)
	}
	return text
}

func (out *capture) finish() string {
	if len(out.pending) > 0 {
		out.live(out.sanitize(out.pending) + "\n")
	}
	return out.snapshot()
}

// Reading the output never consumes it. A later status can still see it.
func (out *capture) snapshot() string {
	out.mu.Lock()
	defer out.mu.Unlock()
	if out.truncated {
		return out.sanitize(out.head) + "\n[output truncated]\n" + out.sanitize(out.tail)
	}
	return out.sanitize(append(out.head, out.tail...))
}
