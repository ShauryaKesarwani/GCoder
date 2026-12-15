package metrics

import (
	"gcoder/internal/provider/deepseek"
	"testing"
)

func TestRestart(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir, Dollar/2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(dir, Dollar/2); err == nil {
		t.Fatal("double lock")
	}
	if _, err := l.Reserve(1024); err != nil {
		t.Fatal(err)
	}
	if err := l.Settle(1000); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Reserve(1024); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	l, err = Open(dir, Dollar/2)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.Reserve(1024); err == nil {
		t.Fatal("lost ambiguous charge")
	}
}

func TestCache(t *testing.T) {
	var m Totals
	for _, v := range []struct{ hit, miss int64 }{{9, 1}, {1, 89}} {
		p := v.hit + v.miss
		out := int64(1)
		m.Add(deepseek.Usage{Prompt: &p, Output: &out, Hit: &v.hit, Miss: &v.miss}, 99999)
	}
	if m.CacheRate == nil || *m.CacheRate != 0.1 {
		t.Fatal(m)
	}
	if m.Add(deepseek.Usage{}, 999) != 999 || m.CacheRate != nil {
		t.Fatal("unknown usage")
	}
}
