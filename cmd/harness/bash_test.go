package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gcoder/internal/agent"
	"gcoder/internal/process"
	"gcoder/internal/provider/deepseek"
	"gcoder/internal/session"
	"gcoder/internal/tools"
)

func TestShellInConversation(t *testing.T) {
	shell := process.Detect()
	if shell.Path == "" {
		t.Skip("no shell installed")
	}
	for _, mode := range []string{"approve", "decline", "headless", "preapproved"} {
		t.Run(mode, func(t *testing.T) {
			command := "echo hello > created.txt"
			allowed := mode == "approve" || mode == "preapproved"
			workspace := t.TempDir()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req deepseek.Request
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				if len(req.Tools) < 4 || req.Tools[3].Function.Name != "bash" || !strings.Contains(req.Tools[3].Function.Description, shell.Name) || !strings.Contains(req.Messages[0].Content, shell.Name) {
					t.Error("missing shell snapshot")
				}
				if len(req.Messages) == 2 {
					fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"type":"function","id":"tool1","function":{"name":"bash","arguments":"{\"command\":\"echo hello > created.txt\"}"}}]},"finish_reason":"tool_calls"}]}`)
					return
				}
				if len(req.Messages) != 4 || req.Messages[3].CallID != "tool1" || strings.HasPrefix(req.Messages[3].Content, "exit status 0") != allowed {
					t.Errorf("unexpected result: %+v", req.Messages)
				}
				fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`)
			}))
			defer server.Close()
			root, err := os.OpenRoot(workspace)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			log, err := session.New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			run := agent.Run{Client: deepseek.New(server.URL, ""), Tools: tools.Registry{Root: root, Shell: shell, Timeout: 5 * time.Second}, Log: log, MaxTurns: 3, Progress: &output, Effort: "auto"}
			switch mode {
			case "approve":
				err = chat(t.Context(), &run, strings.NewReader("test\ny\n"), &output)
			case "decline":
				err = chat(t.Context(), &run, strings.NewReader("test\n\n"), &output)
			default:
				if mode == "preapproved" {
					run.Tools.AllowedCommands = []string{command}
				}
				_, err = run.Execute(t.Context(), "test")
			}
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(output.String(), "[y allow once / N deny]") != (mode == "approve" || mode == "decline") {
				t.Fatal(output.String())
			}
			_, err = os.Stat(filepath.Join(workspace, "created.txt"))
			if (err == nil) != allowed {
				t.Fatal("incorrect shell permission")
			}
		})
	}
}
