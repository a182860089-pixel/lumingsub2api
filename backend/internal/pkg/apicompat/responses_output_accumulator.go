package apicompat

import "sort"

// ResponsesOutputAccumulator rebuilds output items from Responses SSE events.
// It is primarily used by non-streaming compatibility paths where the terminal
// response object can arrive with an empty output array even though the stream
// emitted the actual assistant content incrementally.
type ResponsesOutputAccumulator struct {
	items map[int]*ResponsesOutput
}

func NewResponsesOutputAccumulator() *ResponsesOutputAccumulator {
	return &ResponsesOutputAccumulator{
		items: make(map[int]*ResponsesOutput),
	}
}

func (a *ResponsesOutputAccumulator) Apply(evt *ResponsesStreamEvent) {
	if a == nil || evt == nil {
		return
	}

	switch evt.Type {
	case "response.output_item.added", "response.output_item.done":
		if evt.Item == nil {
			return
		}
		itemCopy := cloneResponsesOutput(evt.Item)
		a.items[evt.OutputIndex] = &itemCopy
	case "response.content_part.added", "response.content_part.done":
		if evt.Part == nil {
			return
		}
		item := a.ensureMessageItem(evt.OutputIndex)
		part := cloneResponsesContentPart(evt.Part)
		setContentPart(item, evt.ContentIndex, part)
	case "response.output_text.delta":
		item := a.ensureMessageItem(evt.OutputIndex)
		part := ensureOutputTextPart(item, evt.ContentIndex)
		part.Text += evt.Delta
	case "response.output_text.done":
		item := a.ensureMessageItem(evt.OutputIndex)
		part := ensureOutputTextPart(item, evt.ContentIndex)
		if evt.Text != "" {
			part.Text = evt.Text
		}
	case "response.function_call_arguments.delta":
		item := a.ensureFunctionCallItem(evt.OutputIndex)
		item.Arguments += evt.Delta
		if item.CallID == "" {
			item.CallID = evt.CallID
		}
		if item.Name == "" {
			item.Name = evt.Name
		}
	}
}

func (a *ResponsesOutputAccumulator) Outputs() []ResponsesOutput {
	if a == nil || len(a.items) == 0 {
		return nil
	}

	keys := make([]int, 0, len(a.items))
	for idx := range a.items {
		keys = append(keys, idx)
	}
	sort.Ints(keys)

	outputs := make([]ResponsesOutput, 0, len(keys))
	for _, idx := range keys {
		item := a.items[idx]
		if item == nil {
			continue
		}
		outputs = append(outputs, cloneResponsesOutput(item))
	}
	return outputs
}

func (a *ResponsesOutputAccumulator) ensureMessageItem(outputIndex int) *ResponsesOutput {
	if item := a.items[outputIndex]; item != nil {
		if item.Type == "" {
			item.Type = "message"
		}
		if item.Role == "" {
			item.Role = "assistant"
		}
		return item
	}

	item := &ResponsesOutput{
		Type:   "message",
		Role:   "assistant",
		Status: "completed",
	}
	a.items[outputIndex] = item
	return item
}

func (a *ResponsesOutputAccumulator) ensureFunctionCallItem(outputIndex int) *ResponsesOutput {
	if item := a.items[outputIndex]; item != nil {
		if item.Type == "" {
			item.Type = "function_call"
		}
		return item
	}

	item := &ResponsesOutput{
		Type: "function_call",
	}
	a.items[outputIndex] = item
	return item
}

func setContentPart(item *ResponsesOutput, contentIndex int, part ResponsesContentPart) {
	if item == nil {
		return
	}
	for len(item.Content) <= contentIndex {
		item.Content = append(item.Content, ResponsesContentPart{})
	}
	item.Content[contentIndex] = part
}

func ensureOutputTextPart(item *ResponsesOutput, contentIndex int) *ResponsesContentPart {
	if item == nil {
		return nil
	}
	for len(item.Content) <= contentIndex {
		item.Content = append(item.Content, ResponsesContentPart{})
	}
	part := &item.Content[contentIndex]
	if part.Type == "" {
		part.Type = "output_text"
	}
	return part
}

func cloneResponsesOutput(item *ResponsesOutput) ResponsesOutput {
	if item == nil {
		return ResponsesOutput{}
	}

	cloned := *item
	if len(item.Content) > 0 {
		cloned.Content = make([]ResponsesContentPart, len(item.Content))
		copy(cloned.Content, item.Content)
	}
	if len(item.Summary) > 0 {
		cloned.Summary = make([]ResponsesSummary, len(item.Summary))
		copy(cloned.Summary, item.Summary)
	}
	return cloned
}

func cloneResponsesContentPart(part *ResponsesContentPart) ResponsesContentPart {
	if part == nil {
		return ResponsesContentPart{}
	}
	return *part
}
