package rules

import (
	"testing"

	"github.com/smshub/sms-firewall/internal/model"
)

func TestEngine_Evaluate(t *testing.T) {
	tests := []struct {
		name           string
		setup          func(*Engine)
		env            model.MessageEnvelope
		wantAction     string
		wantReasonHas  string
	}{
		{
			name: "no rules allows",
			env:  model.MessageEnvelope{SourceAddr: "12345", DestinationAddr: "66999000111", ShortMessage: "hello"},
			wantAction: "ALLOW",
		},
		{
			name: "source blocked",
			setup: func(e *Engine) { e.AddSourceBlock("12345") },
			env:  model.MessageEnvelope{SourceAddr: "12345", DestinationAddr: "66999000111"},
			wantAction:    "BLOCK",
			wantReasonHas: "source_blocked",
		},
		{
			name: "dest blocked",
			setup: func(e *Engine) { e.AddDestBlock("66999000111") },
			env:  model.MessageEnvelope{SourceAddr: "SENDER", DestinationAddr: "66999000111"},
			wantAction:    "BLOCK",
			wantReasonHas: "dest_blocked",
		},
		{
			name: "content pattern match case insensitive",
			setup: func(e *Engine) { e.AddContentPattern("SPAM") },
			env:  model.MessageEnvelope{SourceAddr: "x", DestinationAddr: "y", ShortMessage: "free spam offer"},
			wantAction:    "BLOCK",
			wantReasonHas: "content_match",
		},
		{
			name: "content pattern no match allows",
			setup: func(e *Engine) { e.AddContentPattern("SPAM") },
			env:  model.MessageEnvelope{SourceAddr: "x", DestinationAddr: "y", ShortMessage: "hello world"},
			wantAction: "ALLOW",
		},
		{
			name: "empty message allows",
			env:  model.MessageEnvelope{},
			wantAction: "ALLOW",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := NewEngine()
			if tt.setup != nil {
				tt.setup(e)
			}
			action, reason := e.Evaluate(tt.env)
			if action != tt.wantAction {
				t.Errorf("action = %q, want %q (reason=%q)", action, tt.wantAction, reason)
			}
			if tt.wantReasonHas != "" && !contains(reason, tt.wantReasonHas) {
				t.Errorf("reason = %q, want substring %q", reason, tt.wantReasonHas)
			}
		})
	}
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (s == sub || len(s) > 0 && containsStr(s, sub)))
}

func containsStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
