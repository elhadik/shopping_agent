# Commerce Agent (Go ADK)

A premium, conversational luxury commerce assistant powered by Gemini and built natively using the **Google Cloud Application Development Kit (ADK) for Go**. 

The application features a responsive, high-end split-screen glassmorphism dashboard. Users can ask the agent questions, search for items, view custom A2UI-rendered product lists via a horizontal scroller, explore detailed product profiles (including stars, reviews, inventory status, and colors), add products to a shopping cart, and manage their cart through a toggleable dropdown widget.

## 🎥 Video Demo

Below is an interactive demonstration of the conversational catalog search, detailed view transitions, and real-time shopping cart badge increments:

![Commerce Agent Demo](static/demo.webp)

---

## 📁 Repository Structure

```
├── src/
│   ├── main.go          # Core Conversational Agent (Go ADK registration and tools)
│   └── web_app.go       # Web Server (Local frontend host and console session manager)
├── static/
│   ├── index.html       # Sleek Glassmorphism Split-Screen HTML/CSS/JS frontend
│   ├── products.json    # Enriched product catalog with reviews, ratings, inventory, colors
│   └── demo.webp        # Browser recording demonstrating application flows
├── test/
│   └── parse_json.js    # Test scripts and helper utilities
├── go.mod               # Module configuration with Go ADK requirements
├── go.sum               # Dependency checksums
└── .gitignore           # Ignores local secret env files and compiled binaries
```

---

## 🛠️ Setup and Installation

### 1. Configure Secrets
Create a `.env` file in the root directory and specify your Google Cloud credentials and API target properties:
```env
GOOGLE_GENAI_USE_VERTEXAI=true
GEMINI_API_KEY=your-gemini-api-key
GEMINI_MODEL=gemini-3.5-flash
GOOGLE_CLOUD_PROJECT=shade-sandbox
GOOGLE_CLOUD_LOCATION=global
GEMINI_LOCATION=global
```

### 2. Compile Binaries
To compile the compiled Go ADK agent and the backing web server:
```bash
# Compile conversational agent
go build -o commerce_agent src/main.go

# Compile local web application server
go build -o web_server src/web_app.go
```

### 3. Run Locally
Start the server:
```bash
./web_server
```

Now, navigate to **[http://localhost:8081](http://localhost:8081)** in your browser to interact with the application.
