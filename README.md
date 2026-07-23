# Apex Commerce - AI Shopping Assistant (Go ADK)

A premium, conversational luxury commerce assistant powered by Gemini and built natively using the **Google Cloud Application Development Kit (ADK) for Go**.

---

## ℹ️ About

This project is a comprehensive reference demo for a **Commerce custom shopping agent** built using the **Gemini Enterprise Platform**. The goal is for this agent to operate across multiple channels.

The architecture integrates a suite of Google Cloud and Gemini Enterprise components:
*   **Go Application Development Kit (ADK Go)** & **Agent Engine** — Natively hosting the conversational model reasoning loop on Vertex AI Agent Runtime.
*   **Agent-to-Agent (A2A) Protocol** & **Agent Registry** — Name-based service discovery and cross-agent communication.
*   **Agent-to-User Interface (A2UI)** — Rendering horizontal scrolling interactive product lists and catalog views directly in user viewports.
*   **ADK Session Management** — Keeping the frontend stateless by storing user sessions directly in the Agent Runtime engine.
*   **Agent Gateway** — Secure API management and request prefix translation.
*   **Model Armor** & **Sensitive Data Protection (SDP)** — Safety inspection, prompt sanitization, and PII masking.
*   **Cloud Run** — Packaging the Go ADK container for scalable runtime hosting.
*   **Model Context Protocol (MCP)** — Connecting the Go ADK agent to a live, production-grade BigCommerce Storefront B2C database to fetch live apparel catalogs, product photos, and inventory in real-time.

### Development Tools Used:
*   **Antigravity** — High-performance AI coding assistant and agent pair programmer.
*   **Agents CLI** — Environment scaffolding, prompt optimization, evaluation loop management, and deployment.
*   **Google Stitch** & **MCP Registry** — AI-driven UI component prototyping, layout generation, and Editor MCP server synchronization.

---

## 🛍️ Live Catalog Integration with BigCommerce B2C Storefront MCP

This project integrates a live, production-grade **BigCommerce Storefront B2C MCP Server** to query actual product catalogs rather than relying on static mock databases.

### 1. Enable Configuration
To route product searches and inventory updates to the live BigCommerce MCP server, append the target store endpoint details to your `.env` configuration:

```env
BIGCOMMERCE_MCP_URL=https://store-z55culidos-508241.mybigcommerce.com/api/mcp
```

### 2. Implementation & Schema Translation
*   **Stateless Handshake Transport (`src/main.go`)**: The agent initiates a session on the BigCommerce MCP gateway via the JSON-RPC `/initialize` handshake, captures the returned `Mcp-Session-Id` header, and passes it forward during subsequent `/tools/call` requests.
*   **Dynamic Product Translation**: The search tool converts BigCommerce store items (`BCProduct` format containing entity IDs, primary image resources, and localized descriptions) back to the standard ADK `Product` structure dynamically. This keeps all other application features (including A2UI product sliders, shopping carts, and detailed view pages) fully compatible.

### 3. Running with a Local Agent Bypass
To test code updates or query the live BigCommerce database locally without deploying changes to the remote Vertex AI Cloud Run container:
1. Start the agent locally in HTTP server mode on port `8082`:
   ```bash
   ./commerce_agent web -port 8082 api
   ```
2. Enable local proxy routing by configuring the local bypass URL in `.env`:
   ```env
   LOCAL_AGENT_URL=http://localhost:8082
   ```
3. Run the storefront app server:
   ```bash
   ./web_storefront
   ```
The web storefront proxy server will intercept chat prompts and forward them to your local agent instance rather than the remote deployed container, letting you test MCP integrations in real-time.

### 4. Interactive Live Screenshots

Below are screenshots showing the live integration:
*   **Updated Storefront Grid**: The Featured Products Grid updated dynamically with apparel items direct from the BigCommerce database:
    ![Updated Storefront Grid](static/new_clothing_grid.png)
*   **Visual Conversational Results**: The AI Shopping Assistant fetching live products and rendering them as interactive A2UI horizontal slider cards:
    ![Conversational Search Results](static/verify_mcp_integration_web.png)

---

## 🎥 Video Demo

Below is an interactive demonstration of the conversational catalog search, detailed view transitions, and real-time shopping cart badge increments:

![Commerce Agent Demo](static/demo.webp)

---

## 📁 Repository Structure

```
├── src/
│   ├── main.go               # Core Conversational Go ADK Agent (compiled into commerce_agent)
│   └── web_app.go            # Web Server (Local frontend host & client proxy to Cloud Run)
├── static/
│   ├── index.html            # Premium Glassmorphism Split-Screen HTML/CSS/JS frontend
│   ├── products.json         # Live inventory catalog (synced with BigCommerce B2C Storefront)
│   └── demo.webp             # Browser interaction demo video
├── mockups/                  # Raw UI layout templates generated by Google Stitch
│   ├── stitch_shop_home.html
│   ├── stitch_ai_assistant_chat.html
│   └── stitch_ai_recommendations.html
├── Dockerfile                # Multi-stage production container build for Cloud Run deployment
├── agents-cli-manifest.yaml  # Deployment target configuration (cloud_run / adk template)
├── deployment/               # Terraform configurations for project infrastructure
├── go.mod                    # Go module dependencies
└── README.md                 # Project documentation
```

---

## 🎨 Prototyping Web Layouts with Google Stitch & MCP (Optional)

This project's storefront UI components were prototyped using **[Google Stitch](https://stitch.withgoogle.com)**, an AI-powered design environment from Google Labs that generates clean Tailwind CSS/HTML mockups from natural language prompts.

The repository includes the raw generated templates:
*   [stitch_shop_home.html](file:///usr/local/google/home/elhadik/commerce_poc/mockups/stitch_shop_home.html) — Landing page grid and navigation shell.
*   [stitch_ai_assistant_chat.html](file:///usr/local/google/home/elhadik/commerce_poc/mockups/stitch_ai_assistant_chat.html) — Split-screen agent chat window layout.
*   [stitch_ai_recommendations.html](file:///usr/local/google/home/elhadik/commerce_poc/mockups/stitch_ai_recommendations.html) — Dynamic item recommendations horizontal view.

These generated pages were merged and wired to our Go web app server inside [static/index.html](file:///usr/local/google/home/elhadik/commerce_poc/static/index.html).

### Integrating Stitch as an MCP Server

To modify or extend these layouts without leaving your coding editor, you can connect your AI coding assistant (e.g. Claude Code, Cursor, Windsurf, or Antigravity IDE) to the official **Stitch MCP Server**. This allows your assistant to dynamically generate, list, and fetch Stitch designs.

#### 1. Setup Configuration
Register the Stitch MCP server in your editor's global config file (typically `mcp_config.json` or `cline_mcp_settings.json`):

```json
{
  "mcpServers": {
    "stitch": {
      "command": "npx",
      "args": ["-y", "@google/stitch-mcp-server"],
      "env": {
        "STITCH_API_KEY": "<your-stitch-api-key>"
      }
    }
  }
}
```

#### 2. Available MCP Tools
Once configured, you can call the following tools directly through your AI assistant:
*   `list_projects` — List all active Stitch design projects.
*   `list_screens` — View design screens inside a specific project ID.
*   `get_screen_code` — Retrieve the generated Tailwind/HTML mockup code of a screen to import it directly into your local workspace.
*   `generate_screen` — Send a text or image prompt to Stitch to design a new mockup screen.

---


## 🛠️ Local Setup and Installation

### 1. Configure Secrets
Create a `.env` file in the root directory and specify your Google Cloud credentials and API properties:
```env
GOOGLE_GENAI_USE_VERTEXAI=true
GEMINI_API_KEY=your-gemini-api-key
GEMINI_MODEL=gemini-3.5-flash
GOOGLE_CLOUD_PROJECT=your-project-id
GOOGLE_CLOUD_LOCATION=global
GEMINI_LOCATION=global
```

### 2. Compile Binaries
To compile the conversational agent and the backing storefront web server:
```bash
# Compile conversational agent console binary
go build -o commerce_agent src/main.go

# Compile local web application server
go build -o web_storefront src/web_app.go
```

### 3. Run Locally (Subprocess Mode)
Start the local storefront app server:
```bash
./web_storefront
```
Navigate to **[http://localhost:8081](http://localhost:8081)** to interact with the application locally. In this mode, the server spawns `./commerce_agent console` locally and pipes inputs/outputs through standard streams.

---

## 🚀 Deploying Go Agent to Agent Runtime (Reasoning Engine)

The Agent Development Kit (ADK) Go server serves standard REST APIs (e.g. `/list-apps` to inspect agents, `/apps/{app_name}/users/{user_id}/sessions/{session_id}` to manage conversational threads, and `/apps/{app_name}/users/{user_id}/sessions/{session_id}/runs` to execute tasks). We deploy this native Go service to **Vertex AI Agent Runtime (Reasoning Engine)**.

> [!NOTE]
> **Official Google Cloud Reference**: For details on the architecture, setup and execution lifecycle of deployed agent microservices, see the [Vertex AI Agent Engine (Reasoning Engine) Deployment Guide](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/deploy).


### 1. Prerequisites
- Install the Google Agents CLI tool:
  ```bash
  uv tool install google-agents-cli
  ```
- Authenticate the `gcloud` SDK with your Google account and set the target project:
  ```bash
  gcloud auth login
  gcloud config set project your-project-id
  ```

### 2. Containerization Configuration (`Dockerfile`)
The Go launcher requires root SSL/TLS CA certificates inside the container to connect securely to Vertex AI model APIs. We compile the Go binary using a multi-stage Docker build:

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
# CRITICAL: Install ca-certificates to avoid SSL/TLS handshake errors to Vertex AI endpoints
RUN apt-get update && apt-get install -y ca-certificates && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /app/commerce_agent .
COPY --from=builder /app/static ./static

# Run the Go ADK agent in web API mode with empty path prefix
CMD ["./commerce_agent", "web", "-write-timeout", "60s", "-read-timeout", "60s", "api", "-path_prefix", ""]
```

### 3. Manifest Definition (`agents-cli-manifest.yaml`)
Configure the deployment target inside `agents-cli-manifest.yaml`:
```yaml
name: commerce-poc
acli_version: 1.1.0
agent_directory: src
region: us-central1
base_template: adk
language: go
create_params:
  deployment_target: agent_runtime
  session_type: none
  cicd_runner: skip
  is_a2a: true
```

### 4. Running the Deployment
Run the deployment command using the `agents-cli` tool:

```bash
./venv/bin/agents-cli deploy \
  --deployment-target agent_runtime \
  --update-env-vars MODEL_ARMOR_ENABLED=true,MODEL_ARMOR_TEMPLATE=projects/shade-sandbox/locations/us-central1/templates/default-filter \
  --no-confirm-project
```

Once deployment completes, the CLI will output your live Reasoning Engine resource name:
`projects/shade-sandbox/locations/us-central1/reasoningEngines/YOUR_REASONING_ENGINE_ID`

Once successfully deployed, the microservice is visible inside the Google Cloud Agent Platform Deployments dashboard:

![GCP Agent Runtime Deployment](static/agent_deployment_detail.png)

---

## 🔗 E2E Storefront Integration

To configure the storefront web application to route conversational queries to the deployed agent, we integrate it using the **Google Cloud Agent Registry**. 

### Why Use Agent Registry Over Direct URLs?

In production architectures, resolving agents via the Agent Registry is highly preferred over hardcoded direct Reasoning Engine URLs:
1. **Dynamic Versioning & Routing**: If you redeploy or upgrade the backend agent, its Reasoning Engine deployment URL changes. By registering the agent and querying it by a logical resource name, the client storefront dynamically resolves the active endpoint URL, preventing configuration changes or client downtime.
2. **Metadata & Capability Discovery**: The Agent Registry serves the **Agent Card** (`/.well-known/agent-card.json`) outlining the agent's parameters, tools, and protocols, letting intermediate proxies automatically validate input/output schemas and authorization requirements.
3. **Multi-Agent Collaboration**: Multiple autonomous agents can dynamically discover and collaborate with each other by resolving sibling agents from the central Registry catalog.

### Configuration

1. Add your Agent Registry resource path to the local `.env` configuration file:
   ```env
   AGENT_REGISTRY_NAME=projects/943928157761/locations/us-central1/agents/YOUR_AGENT_REGISTRY_UID
   ```
2. Start the storefront application:
   ```bash
   # Re-compile and start
   go build -o web_storefront src/web_app.go
   ./web_storefront
   ```

The registered agent entry is visible in the Google Cloud Agent Registry dashboard:

![GCP Agent Registry detail overview](static/agent_registry_detail.png)

### Request Flow Overview
When a query is entered on the web page:
1. **Agent Endpoint Resolution**: `src/web_app.go` contacts the Agent Registry API (`https://agentregistry.googleapis.com/v1/{AGENT_REGISTRY_NAME}`) using an OAuth access token to fetch the registered agent protocols. It parses the CUSTOM interface endpoint, converts the path format, and yields the base target URL.
2. **Model Armor Check**: If `MODEL_ARMOR_ENABLED=true`, the server calls the Model Armor API using the template defined in `MODEL_ARMOR_TEMPLATE`.
   - If the content violates safety settings, the request is blocked and aborted with `400 Bad Request`.
   - If approved, the sanitized prompt text is forwarded to the backend agent.
3. It calls the session list/creation endpoints hosted on the dynamically resolved Agent Engine base URL:
   `POST {resolved_base_url}/api/apps/commerce_agent/users/{user_id}/sessions/{session_id}`
4. It calls the agent run endpoint to execute the task:
   `POST {resolved_base_url}/api/run`
5. It parses the returned JSON stream, isolates the agent text and nested `<a2ui-json>...</a2ui-json>` UI payload, and returns the response block to the frontend browser client for rendering.

### Request Flow Sequence Diagram
Below is the visual progression of the request pipeline from the user's viewport to Vertex AI components:

![Request Propagation Flow](static/sequence_diagram.png)

---

## 🤝 Agent-to-Agent (A2A) Interface Implementation

The Gemini Enterprise Agent Platform relies on the **Agent-to-Agent (A2A) protocol** specification to enable name-based service discovery, introspection (via Agent Cards), and standard conversation task executions between multiple agent systems.

This agent application compiles A2A endpoints natively:

### 1. Registration in the Code
In [src/main.go](file:///usr/local/google/home/elhadik/commerce_poc/src/main.go#L605-L613), the agent registration is mapped to the standard ADK Go web launcher:
```go
	// 6. Setup and run launcher
	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(commerceAgent),
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		log.Fatalf("Run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
```
*   `agent.NewSingleLoader(commerceAgent)` registers the agent named `"commerce_agent"` in the execution registry.
*   `full.NewLauncher()` instantiates the default ADK server which registers standard A2A route controllers (e.g. `/metadata`, `/on_message_send`, `/on_get_task`).

### 2. Supported Endpoints (A2A Surface)
The container handles standard A2A route templates:
*   **Introspection (Agent Card JSON)**: `GET /apps/{app_name}/metadata`
*   **Run Task (Message Execution)**: `POST /apps/{app_name}/users/{user_id}/sessions/{session_id}/runs`
*   **Session Management**: `GET/POST /apps/{app_name}/users/{user_id}/sessions`

---

## 🎨 Agent-to-User Interface (A2UI) Integration

To deliver premium interactive shopping features (like horizontal scrolling product carousels with imagery, custom pricing tags, ratings, and active "Add to Cart" buttons), the storefront UI utilizes the Google Cloud **Agent-to-User Interface (A2UI)** structured format.

### 1. Payload Definition in Go ADK
In [src/main.go](file:///usr/local/google/home/elhadik/commerce_poc/src/main.go), when the agent locates matches in the inventory catalog, it returns a custom structured JSON card payload enclosed inside `<a2ui-json>...</a2ui-json>` markdown blocks. This allows the LLM to stream conversational text alongside structured visual elements.

### 2. Frontend Rendering Logic
In [static/index.html](file:///usr/local/google/home/elhadik/commerce_poc/static/index.html), the JavaScript event parser listens for the `<a2ui-json>` delimiters during the SSE response stream, extracts the raw JSON text, and dynamically injects the HTML layout representing the luxury catalog cards directly into the active chat message list.

> [!NOTE]
> **Official Google Cloud Reference**: For details on card schemas, structured UI specifications, and client-side rendering best practices, refer to the [Vertex AI Agent Engine A2UI User Experience Guide](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/a2ui).

---

## 🛡️ Model Armor Security Filter Integration

We have integrated Google Cloud Model Armor to screen and sanitize prompt inputs before they are passed to the Gemini models.

> [!NOTE]
> **Official Google Cloud Reference**: For detailed filter types, policy customization guidelines, and API setup instructions, refer to the [Vertex AI Model Armor Safety controls guide](https://cloud.google.com/vertex-ai/generative-ai/docs/model-armor/overview).

The template configuration is saved locally at [model_armor_template.json](file:///usr/local/google/home/elhadik/commerce_poc/model_armor_template.json).

### 1. Enable Configuration
Specify the following parameters in your `.env` configuration file:
```env
MODEL_ARMOR_ENABLED=true
MODEL_ARMOR_TEMPLATE=projects/your-project-id/locations/global/templates/your-template-id
```

### 2. Implementation Overview
- **Go Client Integration**: `src/web_app.go` uses `cloud.google.com/go/modelarmor/apiv1` to connect to the regionalized endpoints dynamically based on the location parsed from the template name.
- **Matched Violations**: The request is blocked with a security violation error:
  ```json
  {
    "error": "Security policy violation: prompt matched safety/security filters"
  }
  ```
- **PII Masking / Sanitization**: The sanitization metadata (`StreamChunkProcessed`) returns the deidentified prompt which is dynamically swapped into the execution payload before calling `/api/run`.

### 3. PII & Sensitive Data Protection (SDP)
Model Armor supports PII detection and masking through Sensitive Data Protection:
- **Basic SDP Configuration (Enabled in [model_armor_template.json](file:///usr/local/google/home/elhadik/commerce_poc/model_armor_template.json))**: Activating `"basicConfig": {"filterEnforcement": "ENABLED"}` automatically filters out a fixed set of six common sensitive categories:
  - Credit Card Numbers
  - US Social Security Numbers (SSN)
  - Passwords / Credentials
  - Financial Account Numbers
  - GCP Credentials
  - GCP API Keys
- **Advanced SDP Configuration**: If you need to filter custom categories (such as Birthdates (`DATE_OF_BIRTH`), Names (`PERSON_NAME`), Email Addresses, or custom patterns), you can define custom Inspect and De-identification Templates in Google Cloud's Sensitive Data Protection service and reference them in your Model Armor template configuration:
  ```json
  "sdpSettings": {
    "advancedConfig": {
      "inspectTemplate": "projects/your-project-id/locations/global/inspectTemplates/your-inspect-template-id",
      "deidentifyTemplate": "projects/your-project-id/locations/global/deidentifyTemplates/your-deidentify-template-id"
    }
  }
  ```

### 4. Sandbox Test Validation & Infrastructure Constraints
During sandbox validation, attempts to register the `default-filter` template in Google Cloud returned the following location status:
```json
{
  "error": {
    "code": 400,
    "message": "This request is not supported in 'global' location.",
    "status": "INVALID_ARGUMENT"
  }
}
```

#### What this test confirms:
- **Infrastructure Constraint**: The sandbox project's proxy policies restrict Model Armor templates to the `global` region, but the Model Armor service backend itself does not allow template creation in `global` (it must be regional, e.g., `us-central1`).
- **Go Integration Readiness**: The Go proxy client code has been successfully updated, compiled, and tested. The API request successfully authenticates and reaches the Google Cloud Model Armor service, failing gracefully with:
  `rpc error: code = InvalidArgument desc = The template ... was not found.`
- **Template JSON Ready**: The local configuration template [model_armor_template.json](file:///usr/local/google/home/elhadik/commerce_poc/model_armor_template.json) is updated with both RAI filters, prompt injection prevention, and basic SDP PII filtering enabled, ready to be created in your production environment.

### 5. Creating and Customizing the Model Armor Template

To update the security filters or reference a different template:

1.  **Create or Update the Template in Google Cloud**:
    Create a new regional Model Armor template using the gcloud command with your JSON template file:
    ```bash
    gcloud model-armor templates create my-safety-filter \
        --location="us-central1" \
        --config-file="model_armor_template.json"
    ```
    To modify an existing template:
    ```bash
    gcloud model-armor templates update my-safety-filter \
        --location="us-central1" \
        --config-file="model_armor_template.json"
    ```

2.  **Point the Application to the New Template**:
    *   **Storefront / Local Development**: Update the template path in your local `.env` file:
        ```env
        MODEL_ARMOR_TEMPLATE=projects/shade-sandbox/locations/us-central1/templates/my-safety-filter
        ```
        Then restart the storefront web server.
    *   **Agent Runtime / Deployed Agent**: Update the template name in the deployment environment variables:
        ```bash
        agents-cli deploy --deployment-target agent_runtime --update-env-vars MODEL_ARMOR_TEMPLATE=projects/shade-sandbox/locations/us-central1/templates/my-safety-filter
        ```

---

## 🗂️ Agent Registry Services Registration

To enable centralized catalog discovery, governance, and name-based routing under the Gemini Enterprise Agent Platform, you can register this ADK Go agent instance within the Google Cloud **Agent Registry**.

### 1. Registry CLI Tooling Installation
The deployment and lifecycle management of the **Vertex AI Agent Engine (Agent Runtime)** uses the Google Agents CLI (`google-agents-cli`). You can install it on your development machine using:

```bash
# Recommended installation using uv
uv tool install google-agents-cli

# Alternative installation using standard pip
pip install google-agents-cli
```

### 2. Deploying to Agent Runtime
Once the CLI is installed, you can build and publish the container to Artifact Registry and launch it on Vertex AI Agent Runtime by running:
```bash
agents-cli deploy --deployment-target agent_runtime --update-env-vars MODEL_ARMOR_ENABLED=true,MODEL_ARMOR_TEMPLATE=projects/shade-sandbox/locations/us-central1/templates/default-filter
```

### 3. Registering the Service in the Agent Registry
To register your deployed **Agent Engine** instance as a discoverable service:
```bash
gcloud agent-registry services create luxury-commerce-agent \
    --endpoint="https://us-central1-aiplatform.googleapis.com/reasoningEngines/v1/projects/shade-sandbox/locations/us-central1/reasoningEngines/YOUR_REASONING_ENGINE_ID" \
    --location="us-central1" \
    --description="ADK Go Luxury Shopping Concierge Agent deployed on Vertex AI Agent Engine with active Model Armor safety controls"
```

---

## 💬 Managed Sessions & Gateway Routing Details

### 1. Stateless Storefront & Agent-Managed Sessions
By hosting the session storage inside the **Agent Engine**, the web storefront remains completely stateless. The Go ADK's built-in REST server automatically handles session persistence:
*   **List Sessions**: `GET /apps/commerce_agent/users/{user_id}/sessions`
*   **Get/Load Session Details**: `GET /apps/commerce_agent/users/{user_id}/sessions/{session_id}`
*   **Create/Save Session**: `POST /apps/commerce_agent/users/{user_id}/sessions/{session_id}`

### 2. Gateway Route Resolution (Prefix Stripping)
When routing requests through the Vertex AI Reasoning Engines gateway:
1.  Clients query: `https://us-central1-aiplatform.googleapis.com/reasoningEngines/v1/projects/{project}/locations/{location}/reasoningEngines/{id}/api/a2a/apps/commerce_agent/users/{user_id}/sessions`
2.  The Google Cloud proxy gateway intercepts the query, verifies authorization, and strips its base prefix (`/api/a2a`).
3.  The request is forwarded to the container's active port as: `/apps/commerce_agent/users/{user_id}/sessions`.
4.  To match this stripped route pattern, the container runs with path prefix disabled (`-path_prefix ""`), mounting endpoints directly at `/apps/{app_name}/users/{user_id}/sessions`.

---

## 📚 Official Google Cloud References & Citations

For official setup guidelines, runtime specs, and API structures, refer to the following Google Cloud documentation resources:

*   **Vertex AI Agent Engine (Reasoning Engine) Overview**:
    [https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/overview](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/overview)
*   **Deploying an Agent to Agent Runtime**:
    [https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/deploy](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-engine/deploy)
*   **Google Cloud Model Armor Safety Filter Controls**:
    [https://cloud.google.com/vertex-ai/generative-ai/docs/model-armor/overview](https://cloud.google.com/vertex-ai/generative-ai/docs/model-armor/overview)
*   **Sensitive Data Protection (SDP) Integration**:
    [https://cloud.google.com/sensitive-data-protection/docs/overview](https://cloud.google.com/sensitive-data-protection/docs/overview)
*   **Gemini Enterprise Agent Registry API Reference**:
    [https://cloud.google.com/vertex-ai/generative-ai/docs/agent-registry/overview](https://cloud.google.com/vertex-ai/generative-ai/docs/agent-registry/overview)

---

## 🤖 Coding Agent Guide (GEMINI.md)

This project contains a [GEMINI.md](file:///usr/local/google/home/elhadik/commerce_poc/GEMINI.md) file in the root directory.

### What it is & When it should be used

`GEMINI.md` is a **specialized rule guide and operational playbook** designed for AI coding assistants (such as Gemini, Antigravity, or Cursor) that pair program on this repository. It provides key operational constraints, development lifecycle commands, and guidelines for writing, testing, evaluating, and deploying code in this repository.

Whenever a new AI agent session is initialized, the agent should read `GEMINI.md` to align on coding standards and development workflows.

### Guide Content

#### Prerequisites
Install the CLI (one-time):
```bash
uv tool install google-agents-cli
```

#### Development Phases
*   **Phase 1: Understand Requirements**: Before writing any code, understand the project's requirements, constraints, and success criteria.
*   **Phase 2: Build and Implement**: Implement agent logic in `src/`. Use `agents-cli playground` for interactive testing. Iterate based on user feedback.
*   **Phase 3: The Evaluation Loop (Main Iteration Phase)**: Start with 1-2 eval cases, run `agents-cli eval generate`, then `agents-cli eval grade`, iterate by making changes and rerunning both commands until satisfied. Expect 5-10+ iterations. Once you have a baseline, reach for `agents-cli eval compare` (regression diffs), `agents-cli eval analyze` (cluster failure modes), and `agents-cli eval optimize` (auto-tune prompts).
*   **Phase 4: Pre-Deployment Tests**: Run `uv run pytest tests/unit tests/integration`. Fix issues until all tests pass.
*   **Phase 5: Deploy to Dev**: **Requires explicit human approval.** Run `agents-cli deploy` only after user confirms.
*   **Phase 6: Production Deployment**: Ask the user: Option A (simple single-project) or Option B (full CI/CD pipeline with `agents-cli infra cicd`).

#### Development Commands

| Command | Purpose |
|---------|---------|
| `agents-cli playground` | Interactive local testing |
| `uv run pytest tests/unit tests/integration` | Run unit and integration tests |
| `agents-cli eval dataset synthesize` | Synthesize multi-turn eval scenarios for your agent |
| `agents-cli eval generate` | Run agent on eval dataset, produce traces |
| `agents-cli eval grade` | Run agent evaluations on the traces |
| `agents-cli eval compare` | Compare two grade-results files (regression check) |
| `agents-cli eval analyze` | Cluster failure modes from grade results |
| `agents-cli eval metric list` | List built-in metrics available in the SDK |
| `agents-cli eval optimize` | Auto-tune agent prompts using eval data |
| `agents-cli lint` | Check code quality |
| `agents-cli infra single-project` | Set up project infrastructure (Terraform) |
| `agents-cli deploy` | Deploy to dev |
| `agents-cli scaffold enhance` | Add deployment target or CI/CD to project |
| `agents-cli scaffold upgrade` | Upgrade project to latest version |

#### Operational Guidelines for Coding Agents
*   **Code preservation**: Only modify code directly targeted by the user's request. Preserve all surrounding code, config values (e.g., `model`), comments, and formatting.
*   **NEVER change the model** unless explicitly asked.
*   **Model 404 errors**: Fix `GOOGLE_CLOUD_LOCATION` (e.g., `global` instead of `us-central1`), not the model name.
*   **ADK tool imports**: Import the tool instance, not the module: `from google.adk.tools.load_web_page import load_web_page`
*   **Run Python with `uv`**: `uv run python script.py`. Run `agents-cli install` first.
*   **Stop on repeated errors**: If the same error appears 3+ times, fix the root cause instead of retrying.
*   **Terraform conflicts** (Error 409): Use `terraform import` instead of retrying creation.
