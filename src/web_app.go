package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	modelarmor "cloud.google.com/go/modelarmor/apiv1"
	"cloud.google.com/go/modelarmor/apiv1/modelarmorpb"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
)

var (
	cacheMu            sync.RWMutex
	cachedAgentBaseURL string
	cachedGCPToken     string
	tokenExpiryTime    time.Time

	sessionMu       sync.RWMutex
	createdSessions = make(map[string]bool)
)

func resolveCachedAgentBaseURL() (string, error) {
	if localURL := os.Getenv("LOCAL_AGENT_URL"); localURL != "" {
		return localURL, nil
	}

	cacheMu.RLock()
	if cachedAgentBaseURL != "" {
		url := cachedAgentBaseURL
		cacheMu.RUnlock()
		return url, nil
	}
	cacheMu.RUnlock()

	cacheMu.Lock()
	defer cacheMu.Unlock()
	if cachedAgentBaseURL != "" {
		return cachedAgentBaseURL, nil
	}

	log.Println("[Registry Cache] Resolving agent endpoint via Registry API...")
	url, err := resolveAgentBaseURL()
	if err != nil {
		return "", err
	}

	cachedAgentBaseURL = url
	return cachedAgentBaseURL, nil
}

func fetchCachedGCPToken() (string, error) {
	cacheMu.RLock()
	if cachedGCPToken != "" && time.Now().Before(tokenExpiryTime) {
		token := cachedGCPToken
		cacheMu.RUnlock()
		return token, nil
	}
	cacheMu.RUnlock()

	cacheMu.Lock()
	defer cacheMu.Unlock()
	if cachedGCPToken != "" && time.Now().Before(tokenExpiryTime) {
		return cachedGCPToken, nil
	}

	log.Println("[Auth Cache] Fetching a new GCP auth token via gcloud...")
	token, err := fetchGCPToken()
	if err != nil {
		return "", err
	}

	cachedGCPToken = token
	tokenExpiryTime = time.Now().Add(50 * time.Minute)
	return cachedGCPToken, nil
}

type ChatRequest struct {
	Message   string `json:"message"`
	SessionID string `json:"sessionId"`
	UserID    string `json:"userId"`
}

type ChatResponse struct {
	Text string `json:"text"`
	A2UI string `json:"a2ui"`
}

// loadEnv parses the local .env file.
func loadEnv() {
	file, err := os.Open(".env")
	if err != nil {
		return
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		os.Setenv(key, val)
	}
}

func handleIndex(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	w.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Expires", "0")
	if path == "/" || path == "/index.html" || path == "/clientA" {
		http.ServeFile(w, r, "static/index.html")
		return
	}
	cleanedPath := "static/" + strings.TrimPrefix(path, "/")
	if _, err := os.Stat(cleanedPath); err == nil {
		http.ServeFile(w, r, cleanedPath)
		return
	}
	http.ServeFile(w, r, "static/index.html")
}

type ADKEvent struct {
	Author  string `json:"author"`
	Content *struct {
		Parts []struct {
			Text string `json:"text"`
		} `json:"parts"`
	} `json:"content"`
}

func filterPromptWithModelArmor(ctx context.Context, templateName, promptText, token string) (string, error) {
	// Extract project and location from template path to determine endpoint
	parts := strings.Split(templateName, "/")
	if len(parts) != 6 || parts[0] != "projects" || parts[2] != "locations" || parts[4] != "templates" {
		return "", fmt.Errorf("invalid MODEL_ARMOR_TEMPLATE format: %s", templateName)
	}
	location := parts[3]

	var endpoint string
	if location == "global" {
		endpoint = "modelarmor.googleapis.com:443"
	} else {
		endpoint = fmt.Sprintf("modelarmor.%s.rep.googleapis.com:443", location)
	}

	client, err := modelarmor.NewClient(ctx, option.WithEndpoint(endpoint), option.WithTokenSource(
		oauth2.StaticTokenSource(&oauth2.Token{AccessToken: token}),
	))
	if err != nil {
		return "", fmt.Errorf("failed to create model armor client: %w", err)
	}
	defer client.Close()

	req := &modelarmorpb.SanitizeUserPromptRequest{
		Name: templateName,
		UserPromptData: &modelarmorpb.DataItem{
			DataItem: &modelarmorpb.DataItem_Text{
				Text: promptText,
			},
		},
	}

	resp, err := client.SanitizeUserPrompt(ctx, req)
	if err != nil {
		return "", fmt.Errorf("model armor sanitize call failed: %w", err)
	}
	log.Printf("[Model Armor Debug] Response: %+v\n", resp)

	result := resp.GetSanitizationResult()
	if result == nil {
		return "", fmt.Errorf("empty sanitization result from model armor")
	}

	// Check if prompt was matched/flagged
	if result.GetFilterMatchState() == modelarmorpb.FilterMatchState_MATCH_FOUND {
		return "", fmt.Errorf("security policy violation: prompt matched safety/security filters")
	}

	metadata := result.GetSanitizationMetadata()
	if metadata == nil {
		return promptText, nil
	}

	processedChunk := metadata.GetStreamChunkProcessed()
	if processedChunk == nil {
		return promptText, nil
	}

	sanitized := processedChunk.GetText()
	if sanitized == "" {
		return promptText, nil
	}
	return sanitized, nil
}

func fetchGCPToken() (string, error) {
	cloudRunURL := os.Getenv("CLOUD_RUN_URL")
	agentRegistryName := os.Getenv("AGENT_REGISTRY_NAME")
	var cmd *exec.Cmd
	if agentRegistryName != "" || strings.Contains(cloudRunURL, "aiplatform.googleapis.com") || strings.Contains(cloudRunURL, "reasoningEngines") {
		cmd = exec.Command("gcloud", "auth", "print-access-token")
	} else {
		cmd = exec.Command("gcloud", "auth", "print-identity-token")
	}
	tokenBytes, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(tokenBytes)), nil
}

func resolveAgentBaseURL() (string, error) {
	agentRegistryName := os.Getenv("AGENT_REGISTRY_NAME")
	if agentRegistryName == "" {
		url := os.Getenv("CLOUD_RUN_URL")
		if url == "" {
			return "", fmt.Errorf("neither AGENT_REGISTRY_NAME nor CLOUD_RUN_URL is configured")
		}
		return url, nil
	}

	// 1. Fetch access token for Registry lookup
	token, err := exec.Command("gcloud", "auth", "print-access-token").Output()
	if err != nil {
		return "", fmt.Errorf("failed to fetch access token for registry lookup: %w", err)
	}
	accessToken := strings.TrimSpace(string(token))

	// 2. Query Agent Registry API
	url := fmt.Sprintf("https://agentregistry.googleapis.com/v1/%s", agentRegistryName)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("registry lookup HTTP call failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("registry lookup failed with status %d: %s", resp.StatusCode, string(body))
	}

	// 3. Parse JSON
	var registryData struct {
		Protocols []struct {
			Type       string `json:"type"`
			Interfaces []struct {
				URL string `json:"url"`
			} `json:"interfaces"`
		} `json:"protocols"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&registryData); err != nil {
		return "", fmt.Errorf("failed to decode registry JSON: %w", err)
	}

	// 4. Find CUSTOM url and strip suffix
	for _, p := range registryData.Protocols {
		if p.Type == "CUSTOM" {
			for _, inter := range p.Interfaces {
				if inter.URL != "" {
					baseURL := inter.URL
					if idx := strings.Index(baseURL, ":query"); idx != -1 {
						baseURL = baseURL[:idx]
					}
					if idx := strings.Index(baseURL, ":streamQuery"); idx != -1 {
						baseURL = baseURL[:idx]
					}
					// Map registry v1 path to reasoning engine endpoint prefix format if necessary
					if strings.Contains(baseURL, "aiplatform.googleapis.com/v1/projects/") {
						baseURL = strings.Replace(baseURL, "aiplatform.googleapis.com/v1/projects/", "aiplatform.googleapis.com/reasoningEngines/v1/projects/", 1)
					}
					return baseURL, nil
				}
			}
		}
	}

	// Fallback to A2A_AGENT if CUSTOM not found
	for _, p := range registryData.Protocols {
		if p.Type == "A2A_AGENT" {
			for _, inter := range p.Interfaces {
				if inter.URL != "" {
					baseURL := inter.URL
					if idx := strings.Index(baseURL, "/a2a"); idx != -1 {
						baseURL = baseURL[:idx]
					}
					// Map registry v1 path to reasoning engine endpoint prefix format if necessary
					if strings.Contains(baseURL, "aiplatform.googleapis.com/v1/projects/") {
						baseURL = strings.Replace(baseURL, "aiplatform.googleapis.com/v1/projects/", "aiplatform.googleapis.com/reasoningEngines/v1/projects/", 1)
					}
					return baseURL, nil
				}
			}
		}
	}

	return "", fmt.Errorf("no CUSTOM or A2A_AGENT protocols found in registry response")
}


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

func handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	userID := req.UserID
	if userID == "" {
		userID = "storefront-user"
	}

	agentBaseURL, err := resolveCachedAgentBaseURL()
	if err != nil {
		log.Printf("Failed to resolve agent base URL: %v\n", err)
		http.Error(w, "Failed to resolve agent endpoint via Registry", http.StatusInternalServerError)
		return
	}
	agentBaseURL = strings.TrimSuffix(agentBaseURL, "/")

	log.Printf("Routing storefront query to Cloud Run endpoint for session: %s\n", req.SessionID)

	// 1. Fetch appropriate GCP token for remote endpoint authorization
	targetToken, err := fetchCachedGCPToken()
	if err != nil {
		log.Printf("Failed to fetch GCP token: %v\n", err)
		http.Error(w, "Failed to authenticate with GCP", http.StatusInternalServerError)
		return
	}

	// 2. Ensure session exists on Cloud Run and check Model Armor in parallel
	maEnabled := os.Getenv("MODEL_ARMOR_ENABLED") == "true"
	maTemplate := os.Getenv("MODEL_ARMOR_TEMPLATE")

	var sanitizedPrompt = req.Message

	type result struct {
		err error
	}
	ch := make(chan result, 2)

	// Goroutine A: Session cache/verification
	go func() {
		sessionKey := fmt.Sprintf("%s:%s", userID, req.SessionID)
		sessionMu.RLock()
		sessionExists := createdSessions[sessionKey]
		sessionMu.RUnlock()

		if !sessionExists {
			log.Printf("[Session Cache] Creating remote session: %s\n", sessionKey)
			sessionURL := fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions/%s", agentBaseURL, userID, req.SessionID)
			sessReq, err := http.NewRequest("POST", sessionURL, nil)
			if err != nil {
				ch <- result{err: fmt.Errorf("failed to create session request: %w", err)}
				return
			}
			sessReq.Header.Set("Authorization", "Bearer "+targetToken)
			client := &http.Client{Timeout: 10 * time.Second}
			sessResp, err := client.Do(sessReq)
			if err != nil {
				ch <- result{err: fmt.Errorf("session creation request failed: %w", err)}
				return
			}
			sessResp.Body.Close()

			sessionMu.Lock()
			createdSessions[sessionKey] = true
			sessionMu.Unlock()
		} else {
			log.Printf("[Session Cache] Reusing existing remote session: %s\n", sessionKey)
		}
		ch <- result{err: nil}
	}()

	// Goroutine B: Model Armor prompt sanitization
	go func() {
		if maEnabled && maTemplate != "" {
			log.Printf("[Model Armor Gateway] Sanitizing prompt: %q\n", req.Message)
			filtered, err := filterPromptWithModelArmor(r.Context(), maTemplate, req.Message, targetToken)
			if err != nil {
				ch <- result{err: err}
				return
			}
			sanitizedPrompt = filtered
		}
		ch <- result{err: nil}
	}()

	// Wait for both tasks to complete
	for i := 0; i < 2; i++ {
		res := <-ch
		if res.err != nil {
			log.Printf("Parallel task execution failed: %v\n", res.err)
			http.Error(w, res.err.Error(), http.StatusInternalServerError)
			return
		}
	}

	// 3. Invoke /api/run_sse (the streaming endpoint)
	runPayload := map[string]interface{}{
		"appName":   "commerce_agent",
		"userId":    userID,
		"sessionId": req.SessionID,
		"newMessage": map[string]interface{}{
			"parts": []map[string]string{
				{"text": sanitizedPrompt},
			},
			"role": "user",
		},
	}
	payloadBytes, err := json.Marshal(runPayload)
	if err != nil {
		log.Printf("Failed to marshal run payload: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	runURL := fmt.Sprintf("%s/api/run_sse", agentBaseURL)
	runReq, err := http.NewRequest("POST", runURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		log.Printf("Failed to create run request: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	runReq.Header.Set("Content-Type", "application/json")
	runReq.Header.Set("Authorization", "Bearer "+targetToken)
	runReq.Header.Set("Accept", "text/event-stream")

	// Since model execution can take up to 45s, let's use a 5-minute timeout client for stream reading
	runClient := &http.Client{Timeout: 5 * time.Minute}
	runResp, err := runClient.Do(runReq)
	if err != nil {
		log.Printf("API run execution request failed: %v\n", err)
		http.Error(w, "Agent execution failed", http.StatusInternalServerError)
		return
	}
	defer runResp.Body.Close()

	if runResp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(runResp.Body)
		log.Printf("API run returned error status %d: %s\n", runResp.StatusCode, string(bodyBytes))
		http.Error(w, "Agent execution error: "+string(bodyBytes), http.StatusInternalServerError)
		return
	}

	// Set response headers for SSE streaming to client
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Transfer-Encoding", "chunked")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	// Read stream from agent and forward parsed content to client
	reader := bufio.NewReader(runResp.Body)
	var fullTextBuilder strings.Builder

	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			log.Printf("Error reading stream chunk: %v\n", err)
			break
		}

		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}

		dataJSON := strings.TrimPrefix(line, "data:")
		dataJSON = strings.TrimSpace(dataJSON)

		// Check for error payload first
		var rawMap map[string]interface{}
		if err := json.Unmarshal([]byte(dataJSON), &rawMap); err == nil {
			if errMsg, ok := rawMap["error"].(string); ok {
				log.Printf("Agent returned error event: %s\n", errMsg)
				clientPayload := map[string]string{
					"error": errMsg,
				}
				payloadBytes, _ := json.Marshal(clientPayload)
				fmt.Fprintf(w, "data: %s\n\n", string(payloadBytes))
				flusher.Flush()
				continue
			}
		}

		// Parse the ADKEvent
		var ev ADKEvent
		if err := json.Unmarshal([]byte(dataJSON), &ev); err != nil {
			// Some events are progress or telemetry events, skip if unmarshallable
			continue
		}

		if ev.Author != "user" && ev.Author != "" && ev.Content != nil {
			var chunkText string
			for _, part := range ev.Content.Parts {
				chunkText += part.Text
			}

			if chunkText != "" {
				fullTextBuilder.WriteString(chunkText)
				currentFullText := fullTextBuilder.String()

				// Parse current accumulated text
				streamText, streamA2UI := parseStreamingPayload(currentFullText)

				// Strip author prefixes if present
				agentIdx := strings.Index(streamText, "Agent ->")
				if agentIdx != -1 {
					streamText = streamText[agentIdx+len("Agent ->"):]
				}
				userIdx := strings.LastIndex(streamText, "User ->")
				if userIdx != -1 {
					streamText = streamText[:userIdx]
				}
				streamText = strings.TrimSpace(streamText)

				// Construct client payload
				clientPayload := map[string]string{
					"text": streamText,
				}
				if streamA2UI != "" {
					clientPayload["a2ui"] = streamA2UI
				}

				payloadBytes, _ := json.Marshal(clientPayload)
				fmt.Fprintf(w, "data: %s\n\n", string(payloadBytes))
				flusher.Flush()
			}
		}
	}

	fmt.Fprintf(w, "data: [DONE]\n\n")
	flusher.Flush()
}

func handleSessions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID := r.URL.Query().Get("userId")
	if userID == "" {
		http.Error(w, "userId query parameter is required", http.StatusBadRequest)
		return
	}

	agentBaseURL, err := resolveCachedAgentBaseURL()
	if err != nil {
		log.Printf("Failed to resolve agent base URL: %v\n", err)
		http.Error(w, "Failed to resolve agent endpoint via Registry", http.StatusInternalServerError)
		return
	}
	agentBaseURL = strings.TrimSuffix(agentBaseURL, "/")

	// Fetch appropriate GCP token for remote endpoint authorization
	token, err := fetchCachedGCPToken()
	if err != nil {
		log.Printf("Failed to fetch GCP token: %v\n", err)
		http.Error(w, "Failed to authenticate with GCP", http.StatusInternalServerError)
		return
	}

	// Map relative path to target Cloud Run session APIs
	path := r.URL.Path
	var targetURL string
	if path == "/api/sessions" || path == "/api/sessions/" {
		targetURL = fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions", agentBaseURL, userID)
	} else {
		sessionID := strings.TrimPrefix(path, "/api/sessions/")
		targetURL = fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions/%s", agentBaseURL, userID, sessionID)
	}

	req, err := http.NewRequest("GET", targetURL, nil)
	if err != nil {
		log.Printf("Failed to create request: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Authorization", "Bearer "+token)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Printf("Remote session query failed: %v\n", err)
		http.Error(w, "Remote execution failed", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func main() {
	// 1. Load configuration from .env file
	loadEnv()

	// 2. Register HTTP handlers
	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/api/chat", handleChat)
	http.HandleFunc("/api/sessions", handleSessions)
	http.HandleFunc("/api/sessions/", handleSessions)

	// Get port from environment or fallback to 8081
	port := "8081"
	log.Printf("Starting luxury commerce web server on http://localhost:%s\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%s", port), nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
