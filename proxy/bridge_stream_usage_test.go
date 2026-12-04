package proxy

import (
	"testing"

	"github.com/tidwall/gjson"
)

func TestBridgeChatReportsReasoningDetails(t *testing.T) {
	for _, tc := range []struct {
		name, details string
		want          int64
		reported      bool
	}{
		{"reported", `,"output_tokens_details":{"reasoning_tokens":4}`, 4, true},
		{"zero", `,"output_tokens_details":{"reasoning_tokens":0}`, 0, true},
		{"absent", "", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			event := gjson.Parse(`{"type":"response.completed","response":{"usage":{"input_tokens":3,"output_tokens":5,"total_tokens":8` + tc.details + `}}}`)
			stream := NewStreamTranslator("id", "model", 1).TranslateParsedResult(event).Chunk
			buffered := BuildCompactChatResponse("id", "model", 1, "", "", nil, extractUsageFromResult(event.Get("response.usage")), "", "")
			for _, output := range [][]byte{stream, buffered} {
				usage := gjson.GetBytes(output, "usage")
				got := usage.Get("completion_tokens_details.reasoning_tokens")
				if got.Exists() != tc.reported || got.Int() != tc.want || usage.Get("reasoning_tokens").Int() != tc.want || usage.Get("total_tokens").Int() != 8 {
					t.Errorf("unexpected Chat usage: %s", output)
				}
			}
		})
	}
}
