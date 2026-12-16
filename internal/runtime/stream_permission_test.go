package runtime

import (
	"context"
	"testing"
)

type denyPrompt struct{}

func (denyPrompt) Decide(*PermissionRequest) PermissionPromptDecision { return DecisionDeny }

func TestStreamingRespectsPermissionPrompter(t *testing.T) {
	provider := &mockProvider{responses: []mockResponse{
		{toolCalls: []mockToolCall{{id: "t1", name: "Write", args: map[string]interface{}{}}}},
		{text: "done"},
	}}
	rt := NewConversationRuntime(provider, &mockToolExecutor{}, "test-model")
	rt.SetPermissionMode("read-only")
	rt.SetPermissionPrompter(denyPrompt{})
	outputs := make(chan TurnOutput, 16)
	usage := make(chan TokenUsage, 1)
	errs := make(chan error, 1)
	go rt.RunTurnStreaming(context.Background(), "test", outputs, usage, errs)
	denied := false
	for out := range outputs {
		if out.Type == "tool_result" && out.ToolName == "Write" {
			denied = out.IsError
		}
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	if !denied {
		t.Fatal("expected read-only streaming turn to deny Write")
	}
}
