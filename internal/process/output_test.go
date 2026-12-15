package process

import (
	"strings"
	"testing"
)

func TestBoundedOutput(t *testing.T) {
	var live strings.Builder
	out := capture{
		clean: func(s string) string { return strings.ReplaceAll(s, "hidden-key", "[redacted]") },
		live:  func(s string) { live.WriteString(s) },
	}
	for _, chunk := range []string{"start\x1b hidden-", "key\n", strings.Repeat("abc\n", 100000), "last line\n"} {
		if n, err := out.Write([]byte(chunk)); n != len(chunk) || err != nil {
			t.Fatal(n, err)
		}
	}
	got := out.finish()
	for _, text := range []string{got, live.String()} {
		if !strings.HasPrefix(text, "start [redacted]\n") || len(text) > 16384 {
			t.Fatalf("bad prefix or length: %.30q, %d", text, len(text))
		}
	}
	if !strings.Contains(got, "[output truncated]") || !strings.HasSuffix(got, "last line\n") {
		t.Error("missing marker or tail")
	}
}
