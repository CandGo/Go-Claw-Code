package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CandGo/Go-Claw-Code/internal/commands"
)

func TestLocalFlags(t *testing.T) {
	for arg, want := range map[string]string{"--help": "Usage: go-claw-code", "--version": commands.Version} {
		var out bytes.Buffer
		if err := run([]string{arg}, &out); err != nil || !strings.Contains(out.String(), want) {
			t.Errorf("%s: output %q, err %v", arg, out.String(), err)
		}
	}
	if err := run([]string{"--permission-mode", "typo", "hello"}, new(bytes.Buffer)); err == nil {
		t.Fatal("invalid permission mode accepted")
	}
}

func TestOneShot(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "fixture" {
			t.Error("unexpected messages request")
		}
		var req struct {
			Model    string
			Messages []struct{ Content []struct{ Text string } }
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Model != "cli-model" || len(req.Messages) != 1 || len(req.Messages[0].Content) != 1 || req.Messages[0].Content[0].Text != "test prompt" {
			t.Errorf("unexpected request: %+v (%v)", req, err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, event := range []string{
			`{"type":"message_start","message":{"id":"msg_1","role":"assistant"}}`,
			`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
			`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"hello"}}`,
			`{"type":"content_block_stop","index":0}`,
			`{"type":"message_stop"}`,
		} {
			fmt.Fprintf(w, "event: event\ndata: %s\n\n", event)
		}
	}))
	defer server.Close()
	t.Setenv("CLAW_CONFIG_HOME", t.TempDir())
	t.Setenv("CLAW_BASE_URL", server.URL)
	t.Setenv("CLAW_API_KEY", "fixture")
	t.Setenv("CLAW_AUTH_TOKEN", "")
	t.Setenv("CLAW_PERMISSION_MODE", "")
	t.Setenv("CLAW_MODEL", "env-model")
	var out bytes.Buffer
	if err := run([]string{"--model", "cli-model", "test", "prompt"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "hello\n" {
		t.Fatalf("got %q", out.String())
	}
}
