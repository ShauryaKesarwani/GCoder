package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Log struct {
	Dir  string
	keys []string
}

func New(state string, keys ...string) (*Log, error) {
	dir, err := os.MkdirTemp(state, "run-")
	if err != nil {
		return nil, err
	}
	return &Log{Dir: dir, keys: keys}, nil
}

var credential = regexp.MustCompile(`(?i)(bearer\s+|(?:api[_-]?key|password|token|secret)\s*[:=]\s*["']?)[^\s"',;]+|sk-[a-zA-Z0-9_-]{12,}`)

func (l *Log) Clean(s string) string {
	for _, key := range l.keys {
		if key != "" {
			s = strings.ReplaceAll(s, key, "[redacted]")
		}
	}
	return credential.ReplaceAllString(s, "[redacted]")
}

func (l *Log) sanitize(v any) any {
	switch x := v.(type) {
	case string:
		return l.Clean(x)
	case []any:
		for i, item := range x {
			x[i] = l.sanitize(item)
		}
	case map[string]any:
		for k, item := range x {
			switch strings.ToLower(k) {
			case "reasoning_content", "authorization", "api_key", "password", "secret", "token":
				x[k] = "[redacted]"
			default:
				x[k] = l.sanitize(item)
			}
		}
	}
	return v
}

func (l *Log) Write(name string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	var decoded any
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	if decoder.Decode(&decoded) != nil {
		return errors.New("cannot sanitize log entry")
	}
	data, err = json.Marshal(l.sanitize(decoded))
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(l.Dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(append(data, '\n'))
	return errors.Join(err, f.Close())
}
