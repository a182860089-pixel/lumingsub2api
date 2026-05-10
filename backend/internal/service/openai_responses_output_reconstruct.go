package service

import (
	"encoding/json"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
)

func reconstructResponsesOutputFromSSEBody(body string) []apicompat.ResponsesOutput {
	acc := apicompat.NewResponsesOutputAccumulator()
	lines := strings.Split(body, "\n")
	for _, line := range lines {
		data, ok := extractOpenAISSEDataLine(line)
		if !ok || data == "" || data == "[DONE]" {
			continue
		}

		var evt apicompat.ResponsesStreamEvent
		if err := json.Unmarshal([]byte(data), &evt); err != nil {
			continue
		}
		acc.Apply(&evt)
	}
	return acc.Outputs()
}

func responsesOutputHasMeaningfulData(output []apicompat.ResponsesOutput) bool {
	for _, item := range output {
		switch item.Type {
		case "message":
			for _, part := range item.Content {
				if part.Type == "output_text" && strings.TrimSpace(part.Text) != "" {
					return true
				}
			}
		case "function_call":
			if strings.TrimSpace(item.Name) != "" || strings.TrimSpace(item.Arguments) != "" {
				return true
			}
		case "reasoning":
			for _, summary := range item.Summary {
				if strings.TrimSpace(summary.Text) != "" {
					return true
				}
			}
		}
	}
	return false
}
