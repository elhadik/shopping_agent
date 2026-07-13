package main

import (
	"bufio"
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
)

type ChatRequest struct {
	Message   string `json:"message"`
	SessionID string `json:"sessionId"`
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

type AgentSession struct {
	Cmd        *exec.Cmd
	Stdin      io.WriteCloser
	Stdout     *bufio.Reader
	LastAccess time.Time
	Model      string
}

var (
	sessions   = make(map[string]*AgentSession)
	sessionsMu sync.Mutex
)

func init() {
	go func() {
		for {
			time.Sleep(1 * time.Minute)
			sessionsMu.Lock()
			now := time.Now()
			for sid, sess := range sessions {
				if now.Sub(sess.LastAccess) > 10*time.Minute {
					log.Printf("[Session Cleaner] Terminating idle session %s...\n", sid)
					if sess.Cmd != nil && sess.Cmd.Process != nil {
						sess.Cmd.Process.Kill()
					}
					delete(sessions, sid)
				}
			}
			sessionsMu.Unlock()
		}
	}()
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

	log.Printf("Executing agent turn for query: '%s'\n", req.Message)

	// Determine model fallback chain
	var models []string
	primaryModel := os.Getenv("GEMINI_MODEL")
	if primaryModel != "" {
		models = append(models, primaryModel)
	} else {
		models = append(models, "gemini-3.5-flash")
	}

	for _, m := range []string{"gemini-2.5-flash", "gemini-1.5-flash"} {
		if m != models[0] {
			models = append(models, m)
		}
	}

	var lastErrDetails string
	var success bool
	var responseOutput string

	for _, targetModel := range models {
		sessionsMu.Lock()
		var sess *AgentSession
		var exists bool
		if req.SessionID != "" {
			sess, exists = sessions[req.SessionID]
			if exists && sess.Model != targetModel {
				log.Printf("[Session Map] Model mismatch. Terminating session %s bound to model %s to switch to %s\n", req.SessionID, sess.Model, targetModel)
				if sess.Cmd != nil && sess.Cmd.Process != nil {
					sess.Cmd.Process.Kill()
				}
				delete(sessions, req.SessionID)
				exists = false
			}
		}

		if !exists {
			log.Printf("[Session Map] Spawning new commerce_agent session for model %s\n", targetModel)
			cmd := exec.Command("./commerce_agent", "console")

			// Load parent env and set GEMINI_MODEL env var override
			env := os.Environ()
			modelEnvVar := "GEMINI_MODEL=" + targetModel
			modelFound := false
			for i, ev := range env {
				if strings.HasPrefix(ev, "GEMINI_MODEL=") {
					env[i] = modelEnvVar
					modelFound = true
					break
				}
			}
			if !modelFound {
				env = append(env, modelEnvVar)
			}
			cmd.Env = env

			stdin, err := cmd.StdinPipe()
			if err != nil {
				sessionsMu.Unlock()
				lastErrDetails = fmt.Sprintf("Failed to get stdin: %v", err)
				continue
			}

			stdout, err := cmd.StdoutPipe()
			if err != nil {
				sessionsMu.Unlock()
				lastErrDetails = fmt.Sprintf("Failed to get stdout: %v", err)
				continue
			}

			if err := cmd.Start(); err != nil {
				sessionsMu.Unlock()
				lastErrDetails = fmt.Sprintf("Failed to start agent command: %v", err)
				continue
			}

			reader := bufio.NewReader(stdout)

			// Read until prompt "User ->" (startup)
			buf := make([]byte, 1024)
			var startupOutput string
			startupChan := make(chan bool, 1)
			go func() {
				for {
					n, rerr := reader.Read(buf)
					if rerr != nil {
						break
					}
					startupOutput += string(buf[:n])
					if strings.Contains(startupOutput, "User ->") {
						startupChan <- true
						break
					}
				}
			}()

			sessionsMu.Unlock()

			select {
			case <-startupChan:
				// Startup successful
			case <-time.After(15 * time.Second):
				cmd.Process.Kill()
				lastErrDetails = fmt.Sprintf("Agent startup timed out on model %s", targetModel)
				log.Printf("[Model Chain] Timeout: %s\n", lastErrDetails)
				continue
			}

			sessionsMu.Lock()
			sess = &AgentSession{
				Cmd:        cmd,
				Stdin:      stdin,
				Stdout:     reader,
				LastAccess: time.Now(),
				Model:      targetModel,
			}
			if req.SessionID != "" {
				sessions[req.SessionID] = sess
			}
		} else {
			log.Printf("[Session Map] Reusing active commerce_agent session for model %s\n", targetModel)
			sess.LastAccess = time.Now()
		}
		sessionsMu.Unlock()

		// Write user query to session stdin
		_, err := io.WriteString(sess.Stdin, req.Message+"\n")
		if err != nil {
			log.Printf("[Session Error] Failed to write to session stdin: %v\n", err)
			sessionsMu.Lock()
			if sess.Cmd != nil && sess.Cmd.Process != nil {
				sess.Cmd.Process.Kill()
			}
			if req.SessionID != "" {
				delete(sessions, req.SessionID)
			}
			sessionsMu.Unlock()
			lastErrDetails = fmt.Sprintf("Failed to write to agent stdin: %v", err)
			continue
		}

		// Read response until next prompt "User ->" or EOF
		buf := make([]byte, 1024)
		var turnOutput string
		turnChan := make(chan bool, 1)
		go func() {
			for {
				n, rerr := sess.Stdout.Read(buf)
				if rerr != nil {
					break
				}
				turnOutput += string(buf[:n])
				if strings.Contains(turnOutput, "User ->") {
					turnChan <- true
					break
				}
			}
		}()

		select {
		case <-turnChan:
			// Turn completed
		case <-time.After(45 * time.Second):
			log.Printf("[Session Error] Timeout reading from session stdout on model %s\n", targetModel)
			sessionsMu.Lock()
			if sess.Cmd != nil && sess.Cmd.Process != nil {
				sess.Cmd.Process.Kill()
			}
			if req.SessionID != "" {
				delete(sessions, req.SessionID)
			}
			sessionsMu.Unlock()
			lastErrDetails = fmt.Sprintf("Agent execution timed out on model %s", targetModel)
			continue
		}

		// Verify if response contains errors
		if strings.Contains(turnOutput, "AGENT_ERROR") || strings.Contains(turnOutput, "is not found") || strings.Contains(turnOutput, "failed to create model") {
			lastErrDetails = strings.TrimSpace(turnOutput)
			log.Printf("[Model Chain] Attempt failed for '%s'. Error details: %s\n", targetModel, lastErrDetails)
			sessionsMu.Lock()
			if sess.Cmd != nil && sess.Cmd.Process != nil {
				sess.Cmd.Process.Kill()
			}
			if req.SessionID != "" {
				delete(sessions, req.SessionID)
			}
			sessionsMu.Unlock()
			continue
		}

		// Success!
		responseOutput = turnOutput
		success = true
		log.Printf("[Model Chain] Successful execution using model '%s'!\n", targetModel)
		break
	}

	if !success {
		log.Printf("[Model Chain] All attempts failed. Return error to client.\n")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]string{
			"error": fmt.Sprintf("Primary model and all fallback options failed to execute successfully. Last error details: %s", lastErrDetails),
		})
		return
	}

	// Clean up the output to parse the response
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

	// Separate the text response from the A2UI block
	a2uiStart := strings.Index(cleaned, "<a2ui-json>")
	a2uiEnd := strings.Index(cleaned, "</a2ui-json>")

	if a2uiStart != -1 && a2uiEnd != -1 && a2uiEnd > a2uiStart {
		agentText = strings.TrimSpace(cleaned[:a2uiStart]) + "\n" + strings.TrimSpace(cleaned[a2uiEnd+len("</a2ui-json>"):])
		a2uiBlock = cleaned[a2uiStart : a2uiEnd+len("</a2ui-json>")]
	} else {
		// Fallback: Check if a raw JSON array block is present in the text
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

func main() {
	// 1. Load configuration from .env file
	loadEnv()

	// 2. Register HTTP handlers
	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/api/chat", handleChat)

	// Get port from environment or fallback to 8081
	port := "8081"
	log.Printf("Starting luxury commerce web server on http://localhost:%s\n", port)
	if err := http.ListenAndServe(fmt.Sprintf(":%s", port), nil); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}
