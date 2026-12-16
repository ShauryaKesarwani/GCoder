package tools

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestPrivateOutputPagingAndBounds(t *testing.T) {
	o := &Outputs{Dir: t.TempDir()}
	text := strings.Repeat("界", 5000) + "needle" + strings.Repeat("a", 6000)
	preview := o.Preview("bash", text)
	if len(preview) > 4096 || !utf8.ValidString(preview) || !strings.Contains(preview, "read_output id=1") || strings.Contains(preview, "needle") {
		t.Fatal("incorrect preview")
	}
	if o.Preview("bash", text) != preview || len(o.entries) != 1 {
		t.Fatal("duplicate output was saved twice")
	}
	for _, args := range []string{`{"id":2}`, `{"id":0}`, `{"id":1,"path":"../history.jsonl"}`, `{"id":1,"offset":-1}`, `{"id":1,"limit":99999}`} {
		if _, err := o.read(args); err == nil {
			t.Fatal(args)
		}
	}
	page, err := o.read(`{"id":1,"offset":1,"limit":7}`)
	if err != nil || !utf8.ValidString(page) || !strings.Contains(page, "界界\n[next offset=9]") {
		t.Fatal(page, err)
	}
	page, err = o.read(`{"id":1,"search":"needle","limit":6}`)
	if err != nil || !strings.Contains(page, "needle\n[next offset=15006]") {
		t.Fatal(page, err)
	}
	o.size = sessionBytes
	if p := o.Preview("bash", text+"extra"); !strings.Contains(p, "archive unavailable") {
		t.Fatal("over quota")
	}
	name := o.file.Name()
	if err := o.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("scratch file left behind")
	}
}
