---
name: deploy-go-adk-agent
description: Guides the compilation, containerization, and deployment of a Go ADK agent to Google Cloud Run (Agent Engine).
---

# Deploy Go ADK Agent to Cloud Run

This skill guides the containerization and deployment of a native Go ADK agent to Google Cloud Run (Agent Engine).

## 1. Prerequisites and Environment Setup

Ensure you have the following CLI tools installed and authenticated:
1.  **Google Agents CLI**:
    ```bash
    uv tool install google-agents-cli
    ```
2.  **Google Cloud SDK (gcloud)**:
    ```bash
    gcloud auth login
    gcloud config set project <PROJECT_ID>
    ```

## 2. Dockerfile Configuration

Because Go ADK agents need to establish secure SSL/TLS handshakes with Google Cloud Vertex AI endpoints, you **MUST** install the root CA certificates inside the container.

Use a multi-stage Docker build to build the Go binary and run it in a clean runtime environment:

```dockerfile
# Stage 1: Build the Go binary
FROM golang:1.26-bookworm AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o commerce_agent src/main.go

# Stage 2: Minimal runtime image
FROM debian:bookworm-slim
# Install ca-certificates to avoid SSL/TLS handshake errors to Vertex AI endpoints
RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /app/commerce_agent .
COPY --from=builder /app/static ./static

EXPOSE 8080
# Run the Go ADK agent in web API mode on port 8080 with 60-second timeouts
CMD ["./commerce_agent", "web", "-port", "8080", "-write-timeout", "60s", "-read-timeout", "60s", "api"]
```

## 3. Manifest Definition (`agents-cli-manifest.yaml`)

Define the deployment target inside the manifest file `agents-cli-manifest.yaml` in the root of the project:
```yaml
name: <agent_name>
deployment_target: cloud_run
base_template: adk
```

## 4. Execution Step (Scaling Limits)

Run the deployment using the CLI tool. 

> [!IMPORTANT]
> Because Go ADK REST APIs manage conversational threads in-memory, you **MUST** configure `--max-instances 1` to restrict scaling to exactly one instance. This ensures subsequent user messages are routed to the same container instance keeping session state active.

```bash
./venv/bin/agents-cli deploy \
  --project <PROJECT_ID> \
  --no-confirm-project \
  --max-instances 1
```

Once deployment completes, compile and route your web client calls to the resulting Service URL:
`https://<agent-service-name-hash>.us-central1.run.app`
