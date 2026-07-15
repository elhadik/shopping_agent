package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

func parseStreamingPayload(currentFullText string) (string, string) {
	// Case 1: Tagged block
	a2uiStart := strings.Index(currentFullText, "<a2ui-json>")
	if a2uiStart != -1 {
		a2uiEnd := strings.Index(currentFullText, "</a2ui-json>")
		if a2uiEnd != -1 && a2uiEnd > a2uiStart {
			text := strings.TrimSpace(currentFullText[:a2uiStart]) + "\n" + strings.TrimSpace(currentFullText[a2uiEnd+len("</a2ui-json>"):])
			a2uiBlock := currentFullText[a2uiStart : a2uiEnd+len("</a2ui-json>")]
			return text, a2uiBlock
		}
		// If tag started but not ended, omit the block from text
		return strings.TrimSpace(currentFullText[:a2uiStart]), ""
	}

	// Case 2: Untagged JSON array block
	arrayStart := strings.Index(currentFullText, "[")
	if arrayStart != -1 {
		// Verify if the substring from arrayStart contains A2UI keywords
		candidate := currentFullText[arrayStart:]
		if strings.Contains(candidate, "beginRendering") || strings.Contains(candidate, "webFrameSrcdoc") || strings.Contains(candidate, "surfaceUpdate") {
			// Find the last closing bracket in candidate
			arrayEnd := strings.LastIndex(currentFullText, "]")
			if arrayEnd != -1 && arrayEnd > arrayStart {
				jsonCandidate := currentFullText[arrayStart : arrayEnd+1]
				// Verify if it is valid JSON
				var test []interface{}
				if err := json.Unmarshal([]byte(jsonCandidate), &test); err == nil {
					// Valid JSON array! Extract it
					text := strings.TrimSpace(currentFullText[:arrayStart]) + "\n" + strings.TrimSpace(currentFullText[arrayEnd+1:])
					a2uiBlock := "<a2ui-json>\n" + jsonCandidate + "\n</a2ui-json>"
					return text, a2uiBlock
				}
			}
			// If candidate array has started but is not fully complete/valid yet, omit it from the stream text
			return strings.TrimSpace(currentFullText[:arrayStart]), ""
		}
	}

	return currentFullText, ""
}

func main() {
	fmt.Println("--- Test Case 1: Standard Tagged Streaming ---")
	chunks1 := []string{
		"Here is ",
		"the patio furniture:\n<a2ui-",
		"json>\n[\n  {\n    \"beginRendering\": true\n  }\n]\n</a",
		"2ui-json>\nHope you like it!",
	}
	var fullText1 string
	for _, chunk := range chunks1 {
		fullText1 += chunk
		text, a2ui := parseStreamingPayload(fullText1)
		fmt.Printf("Chunk Added: %q\n  Parsed Text: %q\n  Parsed A2UI: %q\n\n", chunk, text, a2ui)
	}

	fmt.Println("\n--- Test Case 2: Untagged Streaming ---")
	chunks2 := []string{
		"Here is the product list: \n",
		"[\n  {\n    \"webFrameSrc",
		"doc\": {\n      \"htmlContent\": {\n        \"literalString\": \"<h1>Hi</h1>\"\n      }\n    }\n  }\n",
		"]\nDone!",
	}
	var fullText2 string
	for _, chunk := range chunks2 {
		fullText2 += chunk
		text, a2ui := parseStreamingPayload(fullText2)
		fmt.Printf("Chunk Added: %q\n  Parsed Text: %q\n  Parsed A2UI: %q\n\n", chunk, text, a2ui)
	}
}
