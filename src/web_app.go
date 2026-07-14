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

	cloudRunURL := os.Getenv("CLOUD_RUN_URL")
	if cloudRunURL == "" {
		http.Error(w, "CLOUD_RUN_URL not configured", http.StatusInternalServerError)
		return
	}
	cloudRunURL = strings.TrimSuffix(cloudRunURL, "/")

	log.Printf("Routing storefront query to Cloud Run endpoint for session: %s\n", req.SessionID)

	// 1. Fetch IAM identity token from gcloud (for Cloud Run endpoint authentication)
	cmd := exec.Command("gcloud", "auth", "print-identity-token")
	tokenBytes, err := cmd.Output()
	if err != nil {
		log.Printf("Failed to print identity token: %v\n", err)
		http.Error(w, "Failed to authenticate with GCP", http.StatusInternalServerError)
		return
	}
	identityToken := strings.TrimSpace(string(tokenBytes))

	// Fetch GCP OAuth2 access token from gcloud (for Model Armor API client authentication)
	var accessToken string
	if os.Getenv("MODEL_ARMOR_ENABLED") == "true" {
		accCmd := exec.Command("gcloud", "auth", "print-access-token")
		accBytes, err := accCmd.Output()
		if err != nil {
			log.Printf("Failed to print access token: %v\n", err)
			http.Error(w, "Failed to fetch access token for Model Armor", http.StatusInternalServerError)
			return
		}
		accessToken = strings.TrimSpace(string(accBytes))
	}

	// 1.5 Filter input via Model Armor (if enabled)
	if os.Getenv("MODEL_ARMOR_ENABLED") == "true" {
		templateName := os.Getenv("MODEL_ARMOR_TEMPLATE")
		if templateName != "" {
			parts := strings.Split(templateName, "/")
			if len(parts) == 6 && parts[0] == "projects" && parts[2] == "locations" && parts[4] == "templates" {
				projectID := parts[1]
				location := parts[3]
				templateID := parts[5]

				log.Printf("[Model Armor] Sanitizing prompt: '%s'\n", req.Message)
				sanitizedPrompt, err := filterPromptWithModelArmor(r.Context(), projectID, location, templateID, req.Message, accessToken)
				if err != nil {
					log.Printf("[Model Armor] Request blocked: %v\n", err)
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					json.NewEncoder(w).Encode(map[string]string{
						"error": fmt.Sprintf("Security policy violation: %v", err),
					})
					return
				}
				if sanitizedPrompt != req.Message {
					log.Printf("[Model Armor] Prompt sanitized from '%s' to '%s'\n", req.Message, sanitizedPrompt)
					req.Message = sanitizedPrompt
				}
			} else {
				log.Printf("[Model Armor Warning] Invalid template format: '%s'\n", templateName)
			}
		}
	}

	// 2. Ensure session exists on Cloud Run (POST /api/apps/commerce_agent/users/{userId}/sessions/{sessionID})
	sessionURL := fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions/%s", cloudRunURL, userID, req.SessionID)
	sessReq, err := http.NewRequest("POST", sessionURL, nil)
	if err != nil {
		log.Printf("Failed to create session request: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	sessReq.Header.Set("Authorization", "Bearer "+identityToken)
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

	runURL := fmt.Sprintf("%s/api/run", cloudRunURL)
	runReq, err := http.NewRequest("POST", runURL, bytes.NewBuffer(payloadBytes))
	if err != nil {
		log.Printf("Failed to create run request: %v\n", err)
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	runReq.Header.Set("Content-Type", "application/json")
	runReq.Header.Set("Authorization", "Bearer "+identityToken)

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

	cloudRunURL := os.Getenv("CLOUD_RUN_URL")
	if cloudRunURL == "" {
		http.Error(w, "CLOUD_RUN_URL not configured", http.StatusInternalServerError)
		return
	}
	cloudRunURL = strings.TrimSuffix(cloudRunURL, "/")

	// Fetch IAM token
	cmd := exec.Command("gcloud", "auth", "print-identity-token")
	tokenBytes, err := cmd.Output()
	if err != nil {
		log.Printf("Failed to print identity token: %v\n", err)
		http.Error(w, "Failed to authenticate with GCP", http.StatusInternalServerError)
		return
	}
	token := strings.TrimSpace(string(tokenBytes))

	// Map relative path to target Cloud Run session APIs
	path := r.URL.Path
	var targetURL string
	if path == "/api/sessions" || path == "/api/sessions/" {
		targetURL = fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions", cloudRunURL, userID)
	} else {
		sessionID := strings.TrimPrefix(path, "/api/sessions/")
		targetURL = fmt.Sprintf("%s/api/apps/commerce_agent/users/%s/sessions/%s", cloudRunURL, userID, sessionID)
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
