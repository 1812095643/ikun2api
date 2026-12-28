package service

import (
	"bytes"
	"testing"
)

// Keep the old byte-by-byte walk as an independent reference, including
// incomplete frames where the bridge must stop at the end of the buffer.
func referenceOpenAIStringEnd(payload []byte, start int) int {
	for i := start + 1; i < len(payload); i++ {
		switch payload[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(payload)
}

func TestOpenAIJSONStringBoundaries(t *testing.T) {
	const prefix = "{\"value\":"
	for _, size := range []int{0, 1, 15, 16, 31, 32, 63, 64, 65, 8192} {
		for slashes := 0; slashes <= 12; slashes++ {
			raw := append([]byte(prefix+"\""), bytes.Repeat([]byte("x"), size)...)
			raw = append(raw, bytes.Repeat([]byte{'\\'}, slashes)...)
			raw = append(raw, "\"中文\\\"more\",\"next\":true}"...)
			for n := len(prefix) + 1 + size; n <= len(raw); n++ {
				got := scanOpenAIWSJSONString(raw[:n], len(prefix))
				if want := referenceOpenAIStringEnd(raw[:n], len(prefix)); got != want {
					t.Fatalf("size=%d slashes=%d cut=%d: got %d, want %d", size, slashes, n, got, want)
				}
			}
		}
	}
}

func FuzzOpenAIJSONStringEnd(f *testing.F) {
	f.Add([]byte("plain\","))
	f.Add([]byte("contains\\\"quotes\\\\\"}"))
	f.Add([]byte{'\\', '"', '\\'})
	f.Fuzz(func(t *testing.T, contents []byte) {
		raw := append([]byte{'"'}, contents...)
		if got, want := scanOpenAIWSJSONString(raw, 0), referenceOpenAIStringEnd(raw, 0); got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	})
}
