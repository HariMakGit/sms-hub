package rules

import (
	"testing"

	"github.com/smshub/carrier-firewall/internal/model"
)

func TestEngine_Evaluate(t *testing.T) {
	cases := []struct {
		name       string
		setup      func(*Engine)
		env        model.MessageEnvelope
		wantAction string
		wantReason string
	}{
		{
			name:       "no rules allows",
			setup:      func(_ *Engine) {},
			env:        model.MessageEnvelope{SourceAddr: "441234567890", DestinationAddr: "447700900000", Protocol: "SS7"},
			wantAction: "ALLOW",
		},
		{
			name:  "source GT blocked",
			setup: func(e *Engine) { e.AddBlockedGT("441234567890") },
			env:   model.MessageEnvelope{SourceAddr: "441234567890", Protocol: "DIAMETER"},
			wantAction: "BLOCK",
			wantReason: "source_gt_blocked",
		},
		{
			name:  "dest GT blocked",
			setup: func(e *Engine) { e.AddBlockedGT("447700900000") },
			env:   model.MessageEnvelope{SourceAddr: "441234567890", DestinationAddr: "447700900000", Protocol: "SS7"},
			wantAction: "BLOCK",
			wantReason: "dest_gt_blocked",
		},
		{
			name:  "IMSI blocked",
			setup: func(e *Engine) { e.AddBlockedIMSI("234201234567890") },
			env: model.MessageEnvelope{
				SourceAddr: "441234567890",
				Protocol:   "SS7",
				Metadata:   map[string]string{"imsi": "234201234567890"},
			},
			wantAction: "BLOCK",
			wantReason: "imsi_blocked",
		},
		{
			name:  "GT prefix blocked",
			setup: func(e *Engine) { e.AddGTPrefix("4420") },
			env:   model.MessageEnvelope{SourceAddr: "44201234567", Protocol: "DIAMETER"},
			wantAction: "BLOCK",
			wantReason: "source_gt_prefix:4420",
		},
		{
			name:  "different GT prefix not blocked",
			setup: func(e *Engine) { e.AddGTPrefix("4420") },
			env:   model.MessageEnvelope{SourceAddr: "44301234567", Protocol: "SS7"},
			wantAction: "ALLOW",
		},
		{
			name:  "IMSI absent allows",
			setup: func(e *Engine) { e.AddBlockedIMSI("234201234567890") },
			env:   model.MessageEnvelope{SourceAddr: "441234567890", Protocol: "SS7"},
			wantAction: "ALLOW",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := NewEngine()
			tc.setup(e)
			action, reason := e.Evaluate(tc.env)
			if action != tc.wantAction {
				t.Errorf("action = %q, want %q", action, tc.wantAction)
			}
			if tc.wantReason != "" && reason != tc.wantReason {
				t.Errorf("reason = %q, want %q", reason, tc.wantReason)
			}
		})
	}
}
