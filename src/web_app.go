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
	"time"

	modelarmor "cloud.google.com/go/modelarmor/apiv1"
	"cloud.google.com/go/modelarmor/apiv1/modelarmorpb"
	"golang.org/x/oauth2"
	"google.golang.org/api/option"
)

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

func filterPromptWithModelArmor(ctx context.Context, projectID, location, templateID, promptText, token string) (string, error) {
	// Construct regional endpoint (or use global base)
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
		Name: fmt.Sprintf("projects/%s/locations/%s/templates/%s", projectID, location, templateID),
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

	agentBaseURL, err := resolveAgentBaseURL()
	if err != nil {
		log.Printf("Failed to resolve agent base URL: %v\n", err)
		http.Error(w, "Failed to resolve agent endpoint via Registry", http.StatusInternalServerError)
		return
	}
	agentBaseURL = strings.TrimSuffix(agentBaseURL, "/")

	log.Printf("Routing storefront query to Cloud Run endpoint for session: %s\n", req.SessionID)

	// 1. Fetch appropriate GCP token for remote endpoint authorization
	targetToken, err := fetchGCPToken()
	if err != nil {
		log.Printf("Failed to fetch GCP token: %v\n", err)
		http.Error(w, "Failed to authenticate with GCP", http.StatusInternalServerError)
		return
	}



	// Prompt filtering is centralized on the Agent Engine container backend

	// 2. Ensure session exists on Cloud Run (POST /api/apps/commerce_agent/users/{userId}/sessions/{sessionID})
	sessionURL := fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions/%s", agentBaseURL, userID, req.SessionID)
	sessReq, err := http.NewRequest("POST", sessionURL, nil)
	if err != nil {
		log.Printf("Failed to create session request: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	sessReq.Header.Set("Authorization", "Bearer "+targetToken)
	client := &http.Client{Timeout: 10 * time.Second}
	sessResp, err := client.Do(sessReq)
	if err != nil {
		log.Printf("Session creation request failed: %v\n", err)
		http.Error(w, "Failed to initialize remote session", http.StatusInternalServerError)
		return
	}
	sessResp.Body.Close()

	// 3. Invoke /api/run
	runPayload := map[string]interface{}{
		"appName":   "commerce_agent",
		"userId":    userID,
		"sessionId": req.SessionID,
		"newMessage": map[string]interface{}{
			"parts": []map[string]string{
				{"text": req.Message},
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

	runURL := fmt.Sprintf("%s/api/run", agentBaseURL)
	runReq, err := http.NewRequest("POST", runURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		log.Printf("Failed to create run request: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	runReq.Header.Set("Content-Type", "application/json")
	runReq.Header.Set("Authorization", "Bearer "+targetToken)

	// Since model execution can take up to 45s, let's use a 60s timeout client
	runClient := &http.Client{Timeout: 60 * time.Second}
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

	var events []ADKEvent
	if err := json.NewDecoder(runResp.Body).Decode(&events); err != nil {
		log.Printf("Failed to decode events payload: %v\n", err)
		http.Error(w, "Failed to decode agent response", http.StatusInternalServerError)
		return
	}

	var responseOutput string
	for _, ev := range events {
		if ev.Author != "user" && ev.Author != "" && ev.Content != nil {
			for _, part := range ev.Content.Parts {
				responseOutput += part.Text
			}
		}
	}

	// 4. Parse text response and A2UI block (using existing separation logic)
	var agentText string
	var a2uiBlock string

	cleaned := responseOutput
	agentIndex := strings.Index(cleaned, "Agent ->")
	if agentIndex != -1 {
		cleaned = cleaned[agentIndex+len("Agent ->"):]
	}
	userIndex := strings.LastIndex(cleaned, "User ->")
	if userIndex != -1 {
		cleaned = cleaned[:userIndex]
	}

	cleaned = strings.TrimSpace(cleaned)

	a2uiStart := strings.Index(cleaned, "<a2ui-json>")
	a2uiEnd := strings.Index(cleaned, "</a2ui-json>")

	if a2uiStart != -1 && a2uiEnd != -1 && a2uiEnd > a2uiStart {
		agentText = strings.TrimSpace(cleaned[:a2uiStart]) + "\n" + strings.TrimSpace(cleaned[a2uiEnd+len("</a2ui-json>"):])
		a2uiBlock = cleaned[a2uiStart : a2uiEnd+len("</a2ui-json>")]
	} else {
		arrayStart := strings.Index(cleaned, "[")
		arrayEnd := strings.LastIndex(cleaned, "]")
		if arrayStart != -1 && arrayEnd != -1 && arrayEnd > arrayStart {
			jsonCandidate := cleaned[arrayStart : arrayEnd+1]
			if strings.Contains(jsonCandidate, "beginRendering") || strings.Contains(jsonCandidate, "webFrameSrcdoc") {
				agentText = strings.TrimSpace(cleaned[:arrayStart]) + "\n" + strings.TrimSpace(cleaned[arrayEnd+1:])
				a2uiBlock = "<a2ui-json>\n" + jsonCandidate + "\n</a2ui-json>"
			} else {
				agentText = cleaned
			}
		} else {
			agentText = cleaned
		}
	}

	resp := ChatResponse{
		Text: strings.TrimSpace(agentText),
		A2UI: a2uiBlock,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("Failed to encode response: %v\n", err)
	}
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

	agentBaseURL, err := resolveAgentBaseURL()
	if err != nil {
		log.Printf("Failed to resolve agent base URL: %v\n", err)
		http.Error(w, "Failed to resolve agent endpoint via Registry", http.StatusInternalServerError)
		return
	}
	agentBaseURL = strings.TrimSuffix(agentBaseURL, "/")

	// Fetch appropriate GCP token for remote endpoint authorization
	token, err := fetchGCPToken()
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
