package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"gcoder/internal/provider/deepseek"
)

func todoSchema() deepseek.Tool {
	return tool("todo", `List with {}. Add with {"items":[{"text":"Run tests","status":"pending"}]}: NEVER assign a new id, the tool returns it. Update only IDs already listed, e.g. {"items":[{"id":1,"status":"completed"}]}. A batch succeeds or fails together. Mark the current prompt completed by id when finished.`, `{
		"type":"object","additionalProperties":false,
		"properties":{"items":{"type":"array","minItems":1,"maxItems":50,"items":{
			"type":"object","additionalProperties":false,"required":["status"],
			"properties":{
				"id":{"type":"integer","minimum":1,"description":"Existing task only. Omit when adding."},
				"text":{"type":"string","minLength":1,"maxLength":240},
				"status":{"type":"string","enum":["pending","in_progress","completed"]}
			}
		}}}
	}`)
}

// Todos belongs to one session. Items are never removed, so IDs are
// one-based positions even across successive user prompts.
type Todos struct {
	mu       sync.Mutex
	items    []Todo
	promptID int
	managed  bool
}

type Todo struct {
	ID     int    `json:"id"`
	Text   string `json:"text"`
	Status string `json:"status"`
}

type TodoSnapshot struct {
	Items      []Todo `json:"items"`
	PromptID   int    `json:"prompt_id"`
	Total      int    `json:"total"`
	Pending    int    `json:"pending"`
	InProgress int    `json:"in_progress"`
	Completed  int    `json:"completed"`
}

func todoLine(text string) string {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
	return strings.Join(words, " ")
}

// Begin adds a short prompt label, leaving prior work in its reported state.
func (t *Todos) Begin(prompt string) {
	text := todoLine(prompt)
	if text == "" {
		return
	}
	if utf8.RuneCountInString(text) > 240 {
		text = string([]rune(text)[:239]) + "…"
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.promptID = len(t.items) + 1
	t.managed = false
	t.items = append(t.items, Todo{ID: t.promptID, Text: text, Status: "in_progress"})
}

// An unexpanded seed tracks delivery of the reply, not verification of work.
// Once the model supplies a plan, only explicit updates can complete it.
func (t *Todos) FinishReply() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.promptID == 0 || t.managed {
		return false
	}
	t.items[t.promptID-1].Status = "completed"
	return true
}

// A missing ID means add; a missing text means keep the existing label.
type todoChange struct {
	ID     *int
	Text   *string
	Status string
}

// Run handles the two model requests: {} lists, {"items":[...]} edits.
func (t *Todos) Run(arguments string) (string, error) {
	var args struct{ Items json.RawMessage }
	if err := decodeArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Items == nil && strings.TrimSpace(arguments) != "null" {
		return t.Display(), nil
	}
	var changes []todoChange
	if err := decodeArguments(string(args.Items), &changes); err != nil {
		return "", err
	}
	if len(changes) < 1 || len(changes) > 50 {
		return "", errors.New("todo requires 1–50 items or {} to list")
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	// Work on a copy. Only replace the real list after every change succeeds.
	next := slices.Clone(t.items)
	seen := make(map[int]bool)
	for i, change := range changes {
		if err := change.validate(len(t.items), seen); err != nil {
			return "", fmt.Errorf("item %d: %w", i+1, err)
		}
		if change.ID == nil {
			next = append(next, Todo{ID: len(next) + 1, Text: todoLine(*change.Text), Status: change.Status})
			continue
		}
		id := *change.ID
		seen[id] = true
		next[id-1].Status = change.Status
		if change.Text != nil {
			next[id-1].Text = todoLine(*change.Text)
		}
	}
	t.items = next
	t.managed = true
	return t.display(), nil
}

func (change todoChange) validate(existing int, seen map[int]bool) error {
	switch change.Status {
	case "pending", "in_progress", "completed":
	default:
		return errors.New("expected pending, in_progress or completed")
	}
	if change.ID == nil && change.Text == nil {
		return errors.New("new todo requires text")
	}
	if change.ID != nil {
		id := *change.ID
		if id < 1 || id > existing {
			return fmt.Errorf("unknown todo id %d; omit id to add a new task", id)
		}
		if seen[id] {
			return fmt.Errorf("repeated todo id %d", id)
		}
	}
	if change.Text != nil && (todoLine(*change.Text) == "" || utf8.RuneCountInString(*change.Text) > 240) {
		return errors.New("expected nonblank text up to 240 characters")
	}
	return nil
}

// Restore is called between prompts when the user reverts a conversation.
func (t *Todos) Restore(s TodoSnapshot) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.items = slices.Clone(s.Items)
	t.promptID, t.managed = s.PromptID, false
}

func (t *Todos) Snapshot() TodoSnapshot {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.summary()
	s.Items = append([]Todo{}, t.items...)
	return s
}

func (t *Todos) summary() TodoSnapshot {
	s := TodoSnapshot{PromptID: t.promptID, Total: len(t.items)}
	for _, item := range t.items {
		switch item.Status {
		case "pending":
			s.Pending++
		case "in_progress":
			s.InProgress++
		case "completed":
			s.Completed++
		}
	}
	return s
}

func (t *Todos) Display() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.display()
}

func (t *Todos) display() string {
	s := t.summary()
	var out strings.Builder
	fmt.Fprintf(&out, "Todos: %d/%d completed, %d in_progress, %d pending", s.Completed, s.Total, s.InProgress, s.Pending)
	if s.PromptID != 0 {
		fmt.Fprintf(&out, " | current prompt #%d", s.PromptID)
	}
	// Keep the newest IDs visible even when the session exceeds the output limit.
	for i := len(t.items) - 1; i >= 0; i-- {
		item := t.items[i]
		line := fmt.Sprintf("\n#%d [%s] %s", item.ID, item.Status, item.Text)
		if out.Len()+len(line) > outputLimit-64 {
			fmt.Fprintf(&out, "\n[%d older todos omitted]", i+1)
			break
		}
		out.WriteString(line)
	}
	return out.String()
}
