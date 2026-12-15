package tools

import (
	"encoding/json"

	"gcoder/internal/provider/deepseek"
)

// Schemas is the ordered list the model sees. Keep its order stable so
// follow-up requests can reuse the same cached prefix.
func Schemas() []deepseek.Tool {
	return []deepseek.Tool{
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
}

func tool(name, description, schema string) deepseek.Tool {
	return deepseek.Tool{
		Type: "function",
		Function: deepseek.Definition{
			Name: name, Description: description, Parameters: json.RawMessage(schema),
		},
	}
}
