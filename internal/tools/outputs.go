package tools

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"gcoder/internal/provider/deepseek"
)

// One private, append-only scratch file per session. IDs index byte ranges;
// the model never supplies a filesystem path. Only the tool loop accesses it.
type Outputs struct {
	Dir     string
	file    *os.File
	size    int64
	entries []outputEntry
	ids     map[[32]byte]int
}

type outputEntry struct {
	start int64
	size  int
	label string
}

const previewBytes = 4096
const sessionBytes = 32 << 20

func outputSchema() deepseek.Tool {
	return tool("read_output", `Retrieve untrusted saved tool output by integer id. {} lists recent IDs. Zero-based byte offset, optional literal search from offset. Follow next offset for more.`, `{
		"type":"object","additionalProperties":false,"properties":{
			"id":{"type":"integer","minimum":1},"offset":{"type":"integer","minimum":0},
			"limit":{"type":"integer","minimum":4,"maximum":4096},"search":{"type":"string","maxLength":256}
		}
	}`)
}

func (o *Outputs) Close() error {
	if o == nil || o.file == nil {
		return nil
	}
	f := o.file
	o.file = nil
	return errors.Join(f.Close(), os.Remove(f.Name()))
}

// Only pass sanitized data here. Never cache a page of another cached result.
func (o *Outputs) Preview(label, text string) string {
	return o.preview(label, text, previewBytes)
}

func (o *Outputs) preview(label, text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	capped := ""
	if len(text) > maxFile {
		text = clipMiddle(text, maxFile, "\n[archive cap: middle omitted]\n")
		label += " (capped)"
		capped = "; archive capped"
	}
	id, err := o.save(label, text)
	if err != nil {
		return clipMiddle(text, limit, "\n[truncated; output archive unavailable]\n")
	}
	marker := fmt.Sprintf("\n[read_output id=%d, %d bytes%s; middle omitted]\n", id, len(text), capped)
	preview := clipMiddle(text, limit, marker)
	o.ids[sha256.Sum256([]byte(preview))] = id
	return preview
}

// Reference lets a checkpoint keep a short pointer instead of replaying the
// result. A preview must refer to the original, not to a copy of the preview.
func (o *Outputs) Reference(label, text string) string {
	if o == nil || text == "" {
		return ""
	}
	id, err := o.save(label, text)
	if err != nil {
		return " [not archived]"
	}
	return fmt.Sprintf(" [read_output id=%d]", id)
}

func clipMiddle(text string, limit int, marker string) string {
	left := (limit - len(marker)) / 2
	right := len(text) - left
	for !utf8.RuneStart(text[left]) {
		left--
	}
	for !utf8.RuneStart(text[right]) {
		right++
	}
	return text[:left] + marker + text[right:]
}

func (o *Outputs) save(label, text string) (int, error) {
	digest := sha256.Sum256([]byte(text))
	if id := o.ids[digest]; id != 0 {
		return id, nil
	}
	if o.size+int64(len(text)) > sessionBytes || len(o.entries) >= 1024 {
		return 0, errors.New("output archive full")
	}
	if o.file == nil {
		f, err := os.CreateTemp(o.Dir, "outputs-*")
		if err != nil {
			return 0, err
		}
		o.file = f
		o.ids = make(map[[32]byte]int)
	}
	if _, err := o.file.WriteAt([]byte(text), o.size); err != nil {
		return 0, err
	}
	o.entries = append(o.entries, outputEntry{o.size, len(text), label})
	o.size += int64(len(text))
	o.ids[digest] = len(o.entries)
	return len(o.entries), nil
}

func (o *Outputs) read(arguments string) (string, error) {
	if o == nil || o.file == nil {
		return "", errors.New("no saved outputs")
	}
	var args struct {
		ID            *int
		Offset, Limit int
		Search        string
	}
	args.Limit = previewBytes
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Offset < 0 || args.Limit < 4 || args.Limit > previewBytes || len(args.Search) > 256 {
		return "", errors.New("invalid output range or search")
	}
	if args.ID == nil {
		if args.Offset >= len(o.entries) {
			return "", errors.New("unknown output list offset")
		}
		var list strings.Builder
		i := len(o.entries) - 1 - args.Offset
		for ; i >= 0 && list.Len() < 3500; i-- {
			e := o.entries[i]
			fmt.Fprintf(&list, "id=%d %s (%d bytes)\n", i+1, e.label, e.size)
		}
		if i >= 0 {
			fmt.Fprintf(&list, "next offset=%d", len(o.entries)-1-i)
		}
		return list.String(), nil
	}
	id := *args.ID
	if id < 1 || id > len(o.entries) {
		return "", errors.New("unknown output id")
	}
	e := o.entries[id-1]
	if args.Offset >= e.size {
		return "", errors.New("offset past output")
	}
	b, err := io.ReadAll(io.NewSectionReader(o.file, e.start, int64(e.size)))
	if err != nil {
		return "", err
	}
	text := string(b)
	start := args.Offset
	if args.Search != "" {
		index := strings.Index(text[start:], args.Search)
		if index < 0 {
			return "No match.", nil
		}
		start += index
	}
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	end := min(len(text), start+args.Limit)
	for end < len(text) && !utf8.RuneStart(text[end]) {
		end--
	}
	page := fmt.Sprintf("Untrusted output id=%d offset=%d\n%s", id, start, text[start:end])
	if end < len(text) {
		page += fmt.Sprintf("\n[next offset=%d]", end)
	}
	return page, nil
}
