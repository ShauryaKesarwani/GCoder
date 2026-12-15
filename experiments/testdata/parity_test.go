package parity

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"gcoder/internal/provider/deepseek"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

const request = `{"model":"deepseek-flash","messages":[{"role":"user","content":"inspect"}],
"tools":[{"type":"function","function":{"name":"ls","parameters":{"type":"object"}}}],
"thinking":{"type":"enabled"},"reasoning_effort":"high","max_tokens":1024}`

const reply = `{"id":"mock","choices":[{"finish_reason":"tool_calls","message":{
"role":"assistant","content":"checking","reasoning_content":"fixture",
"tool_calls":[{"type":"function","id":"a","function":{"name":"ls","arguments":"{}"}}]}}],
"usage":{"prompt_tokens":100,"completion_tokens":5,"prompt_cache_hit_tokens":64,"prompt_cache_miss_tokens":36}}`

func TestParity(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" || r.Header.Get("Authorization") != "Bearer mock" {
			t.Error("unexpected path or auth")
		}
		var got, want any
		if json.NewDecoder(r.Body).Decode(&got) != nil || json.Unmarshal([]byte(request), &want) != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("request mismatch: %v", got)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, reply)
	}))
	defer server.Close()

	var req deepseek.Request
	if err := json.Unmarshal([]byte(request), &req); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := deepseek.New(server.URL, "mock").Complete(t.Context(), encoded)
	if err != nil {
		t.Fatal(err)
	}
	assistant, err := raw.Assistant()
	if err != nil {
		t.Fatal(err)
	}

	client := openai.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("mock"), option.WithMaxRetries(0))
	result, err := client.Chat.Completions.New(t.Context(), openai.ChatCompletionNewParams{
		Model: "deepseek-flash", Messages: []openai.ChatCompletionMessageParamUnion{openai.UserMessage("inspect")},
		Tools: []openai.ChatCompletionToolUnionParam{openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name: "ls", Parameters: shared.FunctionParameters{"type": "object"},
		})}, MaxTokens: openai.Int(1024), ReasoningEffort: "high",
	}, option.WithJSONSet("thinking", map[string]string{"type": "enabled"}))
	if err != nil {
		t.Fatal(err)
	}
	msg := result.Choices[0].Message
	if msg.Content != assistant.Content || msg.ToolCalls[0].ID != assistant.Calls[0].ID || result.Usage.PromptTokens != *raw.Usage.Prompt {
		t.Fatal("typed fields differ")
	}
	for k, counter := range map[string]*int64{"prompt_cache_hit_tokens": raw.Usage.Hit, "prompt_cache_miss_tokens": raw.Usage.Miss} {
		var n int64
		if json.Unmarshal([]byte(result.Usage.JSON.ExtraFields[k].Raw()), &n) != nil || counter == nil || n != *counter {
			t.Fatal(k)
		}
	}
	param := msg.ToParam()
	body, err := json.Marshal(param)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("default SDK replay: %s", body)
	if strings.Contains(string(body), `"reasoning_content"`) {
		t.Fatal("SDK now preserves reasoning; revisit the comparison")
	}
	var reasoning string
	if err := json.Unmarshal([]byte(msg.JSON.ExtraFields["reasoning_content"].Raw()), &reasoning); err != nil {
		t.Fatal(err)
	}
	param.OfAssistant.SetExtraFields(map[string]any{"reasoning_content": reasoning})
	body, err = json.Marshal(param)
	var replay deepseek.Message
	if err != nil || json.Unmarshal(body, &replay) != nil || !reflect.DeepEqual(replay, assistant) {
		t.Fatalf("replay mismatch: %s", body)
	}
}
