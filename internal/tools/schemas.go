package tools

import (
	"encoding/json"
	"fmt"
	"time"

	"gcoder/internal/provider/deepseek"
)

// Schemas is the ordered list the model sees. Keep its order stable so
// follow-up requests can reuse the same cached prefix.
func (tools Registry) Schemas() []deepseek.Tool {
	schemas := []deepseek.Tool{
		tool("read", "Read a text file. Optional one-based line offset and line count limit.", `{
			"type":"object",
			"properties":{
				"path":{"type":"string"},
				"offset":{"type":"integer","minimum":1},
				"limit":{"type":"integer","minimum":1}
			},
			"required":["path"],"additionalProperties":false
		}`),
		tool("write", "Create or replace a text file, including parent directories.", `{
			"type":"object",
			"properties":{"path":{"type":"string"},"content":{"type":"string"}},
			"required":["path","content"],"additionalProperties":false
		}`),
		tool("edit", "Replace exactly one unique occurrence of oldText.", `{
			"type":"object",
			"properties":{"path":{"type":"string"},"oldText":{"type":"string"},"newText":{"type":"string"}},
			"required":["path","oldText","newText"],"additionalProperties":false
		}`),
	}
	if tools.Shell.Path != "" {
		description := fmt.Sprintf("Run one foreground command with %s in the workspace. Timeout in seconds, default and maximum %d. Commands may require approval. Use native tools for files.", tools.Shell.Name, tools.Timeout/time.Second)
		schemas = append(schemas, tool("bash", description, `{
			"type":"object",
			"properties":{
				"command":{"type":"string"},
				"timeout":{"type":"integer","minimum":1},
				"operation":{"type":"string","enum":["run"]}
			},
			"required":["command"],"additionalProperties":false
		}`))
	}
	return schemas
}

func tool(name, description, schema string) deepseek.Tool {
	return deepseek.Tool{
		Type: "function",
		Function: deepseek.Definition{
			Name: name, Description: description, Parameters: json.RawMessage(schema),
		},
	}
}
