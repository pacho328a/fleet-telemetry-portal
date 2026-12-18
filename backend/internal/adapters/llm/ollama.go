// Package llm adapts model providers to app.LLM.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/pacho328a/fleet-telemetry-portal/backend/internal/app"
)

// Ollama talks to a local model: no cost and no data leaving the machine.
type Ollama struct {
	BaseURL string
	Model   string
	HTTP    *http.Client
}

type function struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	Arguments   map[string]any `json:"arguments,omitempty"`
}

type call struct {
	Function function `json:"function"`
}

type message struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	ToolCalls []call `json:"tool_calls,omitempty"`
	ToolName  string `json:"tool_name,omitempty"`
}

type tool struct {
	Type     string   `json:"type"`
	Function function `json:"function"`
}

// Chat sends one non-streaming request.
func (o Ollama) Chat(ctx context.Context, messages []app.Message, specs []app.ToolSpec) (app.Message, error) {
	req := struct {
		Model    string         `json:"model"`
		Messages []message      `json:"messages"`
		Tools    []tool         `json:"tools"`
		Stream   bool           `json:"stream"`
		Options  map[string]any `json:"options"`
	}{Model: o.Model, Options: map[string]any{"temperature": 0, "num_ctx": 8192}}

	for _, m := range messages {
		out := message{Role: m.Role, Content: m.Content, ToolName: m.ToolName}
		for _, c := range m.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, call{function{Name: c.Name, Arguments: c.Args}})
		}
		req.Messages = append(req.Messages, out)
	}
	for _, s := range specs {
		req.Tools = append(req.Tools, tool{"function", function{Name: s.Name, Description: s.Description, Parameters: s.Parameters}})
	}

	body, err := json.Marshal(req)
	if err != nil {
		return app.Message{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return app.Message{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := o.HTTP.Do(httpReq)
	if err != nil {
		return app.Message{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return app.Message{}, fmt.Errorf("ollama: %s: %s", res.Status, detail)
	}
	var out struct {
		Message message `json:"message"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return app.Message{}, err
	}
	reply := app.Message{Role: "assistant", Content: out.Message.Content}
	for _, c := range out.Message.ToolCalls {
		reply.ToolCalls = append(reply.ToolCalls, app.ToolCall{Name: c.Function.Name, Args: c.Function.Arguments})
	}
	return reply, nil
}
