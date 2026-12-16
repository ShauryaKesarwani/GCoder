package tools

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTodoSession(t *testing.T) {
	var todos Todos
	todos.Begin("Build\n the API")
	out, err := todos.Run(`{"items":[{"text":"Test endpoints","status":"pending"}]}`)
	if err != nil || !strings.Contains(out, "#2 [pending] Test endpoints") {
		t.Fatalf("add: %q, %v", out, err)
	}
	if todos.FinishReply() {
		t.Fatal("an answer alone must not close an explicit plan")
	}
	before := todos.Snapshot()
	if before.Pending != 1 || before.InProgress != 1 || before.PromptID != 1 {
		t.Fatalf("unexpected counts: %+v", before)
	}
	_, err = todos.Run(`{"items":[{"id":2,"text":"Test API","status":"completed"},{"id":1,"status":"completed"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	todos.Begin("Document API")
	if before.Items[0].Status != "in_progress" {
		t.Fatal("prior snapshot changed")
	}
	before.Items[0].Text = "mutated"
	s := todos.Snapshot()
	want := []Todo{{1, "Build the API", "completed"}, {2, "Test API", "completed"}, {3, "Document API", "in_progress"}}
	if !reflect.DeepEqual(s.Items, want) || s.Total != 3 || s.Completed != 2 || s.PromptID != 3 {
		t.Fatalf("unexpected history: %+v", s)
	}
	out, err = todos.Run(`{}`)
	if err != nil || out != todos.Display() || !strings.Contains(out, "2/3 completed") || !strings.Contains(out, "current prompt #3") {
		t.Fatalf("list: %q, %v", out, err)
	}
	if !json.Valid(todoSchema().Function.Parameters) {
		t.Fatal("invalid schema")
	}
}

func TestTodoAtomicity(t *testing.T) {
	var todos Todos
	todos.Begin("First")
	before := todos.Snapshot()
	for _, args := range []string{
		`null`, `{"items":null}`, `{"items":[]}`, `{"item":[]}`,
		`{"items":[{"id":0,"status":"pending"}]}`,
		`{"items":[{"id":1,"status":"completed"},{"id":1,"status":"pending"}]}`,
		`{"items":[{"id":1,"status":"completed"},{"text":"bad","status":"done"}]}`,
		`{"items":[{"text":"new","status":"pending"},{"id":2,"status":"completed"}]}`,
		`{"items":[{"status":"pending"}]}`,
		`{"items":[{"text":"  ","status":"pending"}]}`,
		`{"items":[{"text":"x","status":"pending","other":1}]}`,
	} {
		if _, err := todos.Run(args); err == nil || !reflect.DeepEqual(before, todos.Snapshot()) {
			t.Errorf("expected atomic rejection of %s", args)
		}
	}
}

func TestTodoBoundedDisplay(t *testing.T) {
	var todos Todos
	for range 100 {
		todos.Begin(strings.Repeat("界", 300))
	}
	out := todos.Display()
	if len(out) > outputLimit || !utf8.ValidString(out) || !strings.Contains(out, "#100 [in_progress]") || !strings.Contains(out, "older todos omitted") {
		t.Fatal("expected bounded display with newest item and omission notice")
	}
	if s := todos.Snapshot(); s.InProgress != 100 || len(s.Items) != 100 {
		t.Fatal("new prompts should retain unfinished work")
	}
}
