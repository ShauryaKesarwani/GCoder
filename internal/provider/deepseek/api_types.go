// Package deepseek implements the non-streaming Chat Completions protocol.
// Think of these structs as Python dataclasses. The json tags specify the
// provider's field names; omitempty leaves unused optional fields out.
package deepseek

import "encoding/json"

const Model = "deepseek-flash"

// Request is the JSON body sent to POST /chat/completions.
type Request struct {
	Model     string    `json:"model"`
	Messages  []Message `json:"messages"`
	Tools     []Tool    `json:"tools,omitempty"`
	Thinking  Thinking  `json:"thinking,omitzero"`
	Effort    string    `json:"reasoning_effort,omitempty"`
	MaxTokens int       `json:"max_tokens"`
}

type Thinking struct {
	Type string `json:"type"`
}

// Message represents a system instruction, user question, assistant reply
// or tool result. Reasoning stays in history for replay, not in the terminal.
type Message struct {
	Role      string  `json:"role"`
	Content   string  `json:"content"`
	Reasoning *string `json:"reasoning_content,omitempty"`
	Calls     []Call  `json:"tool_calls,omitempty"`
	CallID    string  `json:"tool_call_id,omitempty"`
	Archived  bool    `json:"-"` // Local marker: a retained sibling is already a checkpoint note.
}

// Tool advertises a function and its argument schema to the model.
type Tool struct {
	Type     string     `json:"type"`
	Function Definition `json:"function"`
}

type Definition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

// Call asks us to run one function. The result must echo its ID in CallID.
type Call struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Function Function `json:"function"`
}

type Function struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// Response is the server's JSON reply. We expect one choice per request.
type Response struct {
	LogID   string   `json:"-"` // Respan header for looking up the actual charge.
	ID      string   `json:"id"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}

type Choice struct {
	Message Message `json:"message"`
	Finish  string  `json:"finish_reason"`
}

// Pointer fields distinguish a reported zero from an absent counter (nil).
type Usage struct {
	Reasoning     *int64          `json:"reasoning_tokens,omitempty"`
	CostUSD       json.RawMessage `json:"cost_usd,omitempty"`
	Prompt        *int64          `json:"prompt_tokens"`
	Output        *int64          `json:"completion_tokens"`
	Hit           *int64          `json:"prompt_cache_hit_tokens"`
	Miss          *int64          `json:"prompt_cache_miss_tokens"`
	PromptDetails struct {
		Cached *int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	Details struct {
		Reasoning *int64 `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}
