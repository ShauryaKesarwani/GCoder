package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactionPreservesTypes(t *testing.T) {
	l, err := New(t.TempDir(), "configured-key")
	if err != nil {
		t.Fatal(err)
	}
	source := "pub password: String,\npub api_key: String,\npub reset_token: Option<String>,\napi_key: &str,"
	if got := l.Clean(source); got != source {
		t.Fatal(got)
	}
	for _, line := range []string{`let password: &str = "private value";`, `password = "private value"`, `{"password":"private value"}`, `token=private`, `Authorization: Basic private`, `Bearer private`, `api_key: "private".into()`, `configured-key`} {
		if got := l.Clean(line); strings.Contains(got, "private") || strings.Contains(got, "value") || !strings.Contains(got, "[redacted]") {
			t.Fatal(got)
		}
	}
	if err := l.Write("test", map[string]string{"arguments": `{"content":"password: \"private value\""}`}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(l.Dir, "test"))
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatal(string(data), err)
	}
}
