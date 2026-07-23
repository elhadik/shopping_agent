package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	modelarmor "cloud.google.com/go/modelarmor/apiv1"
	modelarmorpb "cloud.google.com/go/modelarmor/apiv1/modelarmorpb"
	"google.golang.org/api/option"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/full"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/plugin"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"
)

type ReviewInfo struct {
	Rating   float64  `json:"rating"`
	Count    int      `json:"count"`
	Comments []string `json:"comments"`
}

// Product represents a product from our catalog.
type Product struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Category    string     `json:"category"`
	Price       float64    `json:"price"`
	ImageURL    string     `json:"image_url"`
	Description string     `json:"description"`
	Color       string     `json:"color"`
	InStock     bool       `json:"in_stock"`
	StockCount  int        `json:"stock_count"`
	Reviews     ReviewInfo `json:"reviews"`
}

var products []Product

// loadProducts loads the 100 products from static/products.json.
func loadProducts() error {
	data, err := os.ReadFile("static/products.json")
	if err != nil {
		return err
	}
	return json.Unmarshal(data, &products)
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

// SearchArgs defines the arguments for search_products.
type SearchArgs struct {
	Query string `json:"query" jsonschema:"The keyword query to search for products (e.g. 'patio chair', 'laptop', 'sofa')."`
}

// SearchResult defines the return type of search_products.
type SearchResult struct {
	Products []Product `json:"products"`
}

func getMCPURL() string {
	url := os.Getenv("BIGCOMMERCE_MCP_URL")
	if url == "" {
		return "https://store-z55culidos-508241.mybigcommerce.com/api/mcp"
	}
	return url
}

func callBigCommerceMCP(toolName string, args interface{}) (json.RawMessage, error) {
	// 1. Initialize session
	initPayload := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{},
			"clientInfo":      map[string]string{"name": "go-adk-client", "version": "1.0"},
		},
	}
	initBytes, err := json.Marshal(initPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal init payload: %w", err)
	}

	req, err := http.NewRequest("POST", getMCPURL(), bytes.NewBuffer(initBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create init request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute init request: %w", err)
	}
	defer resp.Body.Close()

	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		return nil, fmt.Errorf("failed to get Mcp-Session-Id header from server response")
	}

	// 2. Call Tool
	callPayload := map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]interface{}{
			"name":      toolName,
			"arguments": args,
		},
	}
	callBytes, err := json.Marshal(callPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal call payload: %w", err)
	}

	callReq, err := http.NewRequest("POST", getMCPURL(), bytes.NewBuffer(callBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create call request: %w", err)
	}
	callReq.Header.Set("Content-Type", "application/json")
	callReq.Header.Set("Accept", "application/json, text/event-stream")
	callReq.Header.Set("Mcp-Session-Id", sessionID)

	callResp, err := client.Do(callReq)
	if err != nil {
		return nil, fmt.Errorf("failed to execute call request: %w", err)
	}
	defer callResp.Body.Close()

	if callResp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(callResp.Body)
		return nil, fmt.Errorf("tool call returned status code %d: %s", callResp.StatusCode, string(bodyBytes))
	}

	// Read EventStream data line
	scanner := bufio.NewScanner(callResp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "data:") {
			dataJSON := strings.TrimSpace(trimmed[5:])
			return json.RawMessage(dataJSON), nil
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading tool call response stream: %w", err)
	}

	return nil, fmt.Errorf("no data line found in tool call response stream")
}

type MCPContentResource struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

type MCPContent struct {
	Type     string             `json:"type"`
	Text     string             `json:"text"`
	Resource MCPContentResource `json:"resource"`
}

type MCPToolResult struct {
	Content []MCPContent `json:"content"`
	IsError bool         `json:"isError"`
}

type MCPJSONRPCResponse struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      int           `json:"id"`
	Result  MCPToolResult `json:"result"`
}

type BCProduct struct {
	EntityID       int      `json:"entityId"`
	Name           string   `json:"name"`
	Price          string   `json:"price"`
	Description    string   `json:"description"`
	ProductOptions []interface{} `json:"productOptions"`
}

type BCSearchProductsResult struct {
	Products []BCProduct `json:"products"`
	Success  bool        `json:"success"`
}

func parsePrice(priceStr string) float64 {
	parts := strings.Fields(priceStr)
	if len(parts) == 0 {
		return 0.0
	}
	val, err := strconv.ParseFloat(parts[0], 64)
	if err != nil {
		return 0.0
	}
	return val
}

func mapBCProductsToProducts(bcProducts []BCProduct, contents []MCPContent) []Product {
	var results []Product
	for _, bcp := range bcProducts {
		idStr := strconv.Itoa(bcp.EntityID)
		
		// Find matching image resource from the resources list
		imageURL := ""
		productPath := fmt.Sprintf("/products/%d/", bcp.EntityID)
		for _, c := range contents {
			if c.Type == "resource" && strings.Contains(c.Resource.URI, productPath) {
				imageURL = c.Resource.URI
				break
			}
		}
		
		results = append(results, Product{
			ID:          idStr,
			Name:        bcp.Name,
			Price:       parsePrice(bcp.Price),
			ImageURL:    imageURL,
			Description: bcp.Description,
			Category:    "Apparel",
			InStock:     true,
			StockCount:  99,
		})
	}
	return results
}

func searchProductsTool(ctx agent.Context, args SearchArgs) (SearchResult, error) {
	mcpArgs := map[string]interface{}{
		"term": args.Query,
	}
	
	rawJSON, err := callBigCommerceMCP("search_products", mcpArgs)
	if err != nil {
		log.Printf("MCP Search Products error: %v", err)
		return SearchResult{Products: nil}, err
	}
	
	var rpcResp MCPJSONRPCResponse
	if err := json.Unmarshal(rawJSON, &rpcResp); err != nil {
		return SearchResult{Products: nil}, fmt.Errorf("failed to unmarshal JSON-RPC response: %w", err)
	}
	
	if rpcResp.Result.IsError {
		errMsg := "unknown MCP tool error"
		if len(rpcResp.Result.Content) > 0 {
			errMsg = rpcResp.Result.Content[0].Text
		}
		return SearchResult{Products: nil}, fmt.Errorf("MCP tool error: %s", errMsg)
	}
	
	if len(rpcResp.Result.Content) == 0 {
		return SearchResult{Products: nil}, nil
	}
	
	var searchRes BCSearchProductsResult
	if err := json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &searchRes); err != nil {
		return SearchResult{Products: nil}, fmt.Errorf("failed to unmarshal BC search result: %w", err)
	}
	
	mappedProducts := mapBCProductsToProducts(searchRes.Products, rpcResp.Result.Content)
	return SearchResult{Products: mappedProducts}, nil
}

// DetailsArgs defines the arguments for get_product_details.
type DetailsArgs struct {
	ProductID string `json:"product_id" jsonschema:"The ID of the product (e.g. 'PROD-001')."`
}

// getProductDetailsTool returns details of a single product.
func getProductDetailsTool(ctx agent.Context, args DetailsArgs) (Product, error) {
	entityID, err := strconv.Atoi(args.ProductID)
	if err != nil {
		return Product{}, fmt.Errorf("invalid product ID: %s", args.ProductID)
	}
	
	mcpArgs := map[string]interface{}{
		"id":            entityID,
		"option_values": []interface{}{},
	}
	
	rawJSON, err := callBigCommerceMCP("get_product_details", mcpArgs)
	if err != nil {
		log.Printf("MCP Get Product Details error: %v", err)
		return Product{}, err
	}
	
	var rpcResp MCPJSONRPCResponse
	if err := json.Unmarshal(rawJSON, &rpcResp); err != nil {
		return Product{}, fmt.Errorf("failed to unmarshal JSON-RPC response: %w", err)
	}
	
	if rpcResp.Result.IsError {
		errMsg := "unknown MCP tool error"
		if len(rpcResp.Result.Content) > 0 {
			errMsg = rpcResp.Result.Content[0].Text
		}
		return Product{}, fmt.Errorf("MCP tool error: %s", errMsg)
	}
	
	if len(rpcResp.Result.Content) == 0 {
		return Product{}, fmt.Errorf("product not found: %s", args.ProductID)
	}
	
	type BCProductDetails struct {
		Images   []string `json:"images"`
		Variants []struct {
			EntityID int `json:"entityId"`
		} `json:"variants"`
	}
	
	type BCGetProductDetailsResult struct {
		Product BCProductDetails `json:"product"`
		Success bool             `json:"success"`
	}
	
	var detailsRes BCGetProductDetailsResult
	if err := json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &detailsRes); err != nil {
		return Product{}, fmt.Errorf("failed to unmarshal BC details result: %w", err)
	}
	
	imageURL := ""
	if len(detailsRes.Product.Images) > 0 {
		imageURL = detailsRes.Product.Images[0]
	}
	
	return Product{
		ID:       args.ProductID,
		ImageURL: imageURL,
		InStock:  true,
	}, nil
}

// AddToCartArgs defines the arguments for add_to_cart.
type AddToCartArgs struct {
	ProductID string `json:"product_id" jsonschema:"The ID of the product to add to the cart (e.g. 'PROD-001')."`
	Quantity  int    `json:"quantity" jsonschema:"The quantity to add (defaults to 1)."`
}

// AddToCartResult defines the return type of add_to_cart.
type AddToCartResult struct {
	Message string  `json:"message"`
	Total   float64 `json:"total"`
}

// addToCartTool simulates adding an item to the shopping cart.
func addToCartTool(ctx agent.Context, args AddToCartArgs) (AddToCartResult, error) {
	entityID, err := strconv.Atoi(args.ProductID)
	if err != nil {
		return AddToCartResult{}, fmt.Errorf("invalid product ID: %s", args.ProductID)
	}
	
	variantID := 0
	detailsArgs := map[string]interface{}{
		"id":            entityID,
		"option_values": []interface{}{},
	}
	detailsRaw, err := callBigCommerceMCP("get_product_details", detailsArgs)
	if err == nil {
		var rpcResp MCPJSONRPCResponse
		if json.Unmarshal(detailsRaw, &rpcResp) == nil && len(rpcResp.Result.Content) > 0 {
			type BCProductDetails struct {
				Variants []struct {
					EntityID int `json:"entityId"`
				} `json:"variants"`
			}
			type BCGetProductDetailsResult struct {
				Product BCProductDetails `json:"product"`
			}
			var detailsRes BCGetProductDetailsResult
			if json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &detailsRes) == nil {
				if len(detailsRes.Product.Variants) > 0 {
					variantID = detailsRes.Product.Variants[0].EntityID
				}
			}
		}
	}

	mcpArgs := map[string]interface{}{
		"item": map[string]interface{}{
			"quantity":        args.Quantity,
			"productEntityId": entityID,
			"variantEntityId": variantID,
			"selectedOptions": map[string]interface{}{
				"checkboxes":          []interface{}{},
				"dateFields":          []interface{}{},
				"multiLineTextFields": []interface{}{},
				"multipleChoices":     []interface{}{},
				"numberFields":        []interface{}{},
				"textFields":          []interface{}{},
			},
		},
	}
	
	rawJSON, err := callBigCommerceMCP("add_item_to_cart", mcpArgs)
	if err != nil {
		log.Printf("MCP Add to Cart error: %v", err)
		return AddToCartResult{}, err
	}
	
	var rpcResp MCPJSONRPCResponse
	if err := json.Unmarshal(rawJSON, &rpcResp); err != nil {
		return AddToCartResult{}, fmt.Errorf("failed to unmarshal JSON-RPC response: %w", err)
	}
	
	if rpcResp.Result.IsError {
		errMsg := "unknown MCP tool error"
		if len(rpcResp.Result.Content) > 0 {
			errMsg = rpcResp.Result.Content[0].Text
		}
		return AddToCartResult{}, fmt.Errorf("MCP tool error: %s", errMsg)
	}
	
	type BCCartResponse struct {
		Cart struct {
			Amount struct {
				Value float64 `json:"value"`
			} `json:"amount"`
		} `json:"cart"`
	}
	
	var cartRes BCCartResponse
	if err := json.Unmarshal([]byte(rpcResp.Result.Content[0].Text), &cartRes); err != nil {
		return AddToCartResult{}, fmt.Errorf("failed to unmarshal BC cart response: %w", err)
	}
	
	return AddToCartResult{
		Message: fmt.Sprintf("Successfully added item to your BigCommerce cart!"),
		Total:   cartRes.Cart.Amount.Value,
	}, nil
}

// RenderArgs defines the arguments for render_catalog_ui.
type RenderArgs struct {
	Products []Product `json:"products" jsonschema:"The list of products to render in the UI."`
	Title    string    `json:"title" jsonschema:"The title of the product catalog or list (e.g. 'Outdoor Patio Search Results')."`
}

const htmlTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>{{.Title}}</title>
    <link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;600;700&display=swap" rel="stylesheet">
    <style>
        :root {
            --bg-primary: #0b0f19;
            --bg-secondary: #161f30;
            --accent: #6366f1;
            --accent-hover: #4f46e5;
            --text-primary: #f3f4f6;
            --text-secondary: #9ca3af;
            --price-color: #34d399;
            --card-border: rgba(99, 102, 241, 0.15);
            --card-glow: rgba(99, 102, 241, 0.05);
        }

        body {
            font-family: 'Outfit', sans-serif;
            background-color: var(--bg-primary);
            color: var(--text-primary);
            padding: 10px 12px;
            margin: 0;
            overflow: hidden;
            display: flex;
            flex-direction: column;
        }

        .container {
            width: 100%;
        }

        .product-grid {
            display: flex;
            flex-direction: row;
            gap: 16px;
            overflow-x: auto;
            overflow-y: hidden;
            padding-bottom: 8px;
            width: 100%;
            scroll-behavior: smooth;
            -webkit-overflow-scrolling: touch;
            cursor: grab;
            user-select: none;
        }
        .product-grid:active {
            cursor: grabbing;
        }

        /* Custom scrollbar */
        .product-grid::-webkit-scrollbar {
            height: 5px;
        }
        .product-grid::-webkit-scrollbar-track {
            background: rgba(255, 255, 255, 0.03);
            border-radius: 3px;
        }
        .product-grid::-webkit-scrollbar-thumb {
            background: var(--accent);
            border-radius: 3px;
        }

        .product-card {
            min-width: 180px;
            max-width: 180px;
            flex-shrink: 0;
            background-color: var(--bg-secondary);
            border: 1px solid var(--card-border);
            border-radius: 12px;
            overflow: hidden;
            display: flex;
            flex-direction: column;
            transition: all 0.3s cubic-bezier(0.4, 0, 0.2, 1);
            box-shadow: 0 4px 6px -1px rgba(0, 0, 0, 0.1);
            height: 235px;
            position: relative;
        }

        .product-card:hover {
            transform: translateY(-5px);
            box-shadow: 0 12px 20px -3px rgba(99, 102, 241, 0.2), 0 4px 12px -2px rgba(99, 102, 241, 0.1);
            border-color: var(--accent);
        }

        .img-container {
            width: 100%;
            height: 160px;
            overflow: hidden;
            position: relative;
            background-color: #111;
        }

        .product-img {
            width: 100%;
            height: 100%;
            object-fit: cover;
            transition: transform 0.5s ease;
        }

        .product-card:hover .product-img {
            transform: scale(1.08);
        }

        .product-info {
            padding: 12px;
            display: flex;
            flex-direction: column;
            flex-grow: 1;
        }

        .product-name {
            font-size: 16px;
            font-weight: 600;
            margin: 0 0 6px 0;
            color: var(--text-primary);
            line-height: 1.4;
            cursor: pointer;
            display: -webkit-box;
            -webkit-line-clamp: 2;
            -webkit-box-orient: vertical;
            overflow: hidden;
            text-overflow: ellipsis;
            height: 38px;
        }

        .product-name:hover {
            color: var(--accent);
        }

        .card-footer {
            display: flex;
            justify-content: space-between;
            align-items: center;
            margin-top: auto;
        }

        .product-price {
            font-size: 17px;
            font-weight: 700;
            color: var(--price-color);
        }

        .btn-add {
            background-color: var(--accent);
            color: white;
            border: none;
            padding: 5px 10px;
            border-radius: 6px;
            font-weight: 600;
            font-size: 13px;
            cursor: pointer;
            transition: all 0.2s ease;
        }

        .btn-add:hover {
            background-color: var(--accent-hover);
        }

        .toast {
            position: fixed;
            bottom: 12px;
            left: 50%;
            transform: translate(-50%, 100px);
            background: rgba(16, 185, 129, 0.95);
            color: white;
            padding: 8px 16px;
            border-radius: 6px;
            font-weight: 600;
            font-size: 14px;
            box-shadow: 0 4px 6px rgba(0, 0, 0, 0.2);
            opacity: 0;
            transition: all 0.3s ease;
            z-index: 1000;
            backdrop-filter: blur(4px);
        }

        .toast.show {
            transform: translate(-50%, 0);
            opacity: 1;
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="product-grid">
            {{range .Products}}
            <div class="product-card" id="card-{{.ID}}"
                 data-id="{{.ID}}"
                 data-name="{{.Name}}"
                 data-image-url="{{.ImageURL}}"
                 data-category="{{.Category}}"
                 data-price="{{.Price}}"
                 data-description="{{.Description}}"
                 data-color="{{.Color}}"
                 data-instock="{{.InStock}}">
                <div class="img-container" onclick="viewDetail('{{.ID}}')">
                    <img class="product-img" src="{{.ImageURL}}" alt="{{.Name}}">
                </div>
                <div class="product-info">
                    <h3 class="product-name" onclick="viewDetail('{{.ID}}')">${{.Name}}</h3>
                    <div class="card-footer">
                        <span class="product-price">${{printf "%.2f" .Price}}</span>
                        <button class="btn-add" onclick="addToCart('{{.ID}}', '{{.Name}}')">Add to Cart</button>
                    </div>
                </div>
            </div>
            {{end}}
        </div>
    </div>

    <div class="toast" id="toast">Added to Cart!</div>

    <script>
        let cartItems = 0;
        function addToCart(id, name) {
            cartItems++;
            
            const toast = document.getElementById('toast');
            toast.textContent = "Added " + name + " to cart!";
            toast.classList.add('show');
            
            setTimeout(() => {
                toast.classList.remove('show');
            }, 2000);

            console.log("[UI Action] Added to cart: " + id + " (" + name + ")");
            
            const card = document.getElementById('card-' + id);
            const product = {
                id: card.getAttribute('data-id'),
                name: card.getAttribute('data-name'),
                image_url: card.getAttribute('data-image-url'),
                category: card.getAttribute('data-category'),
                price: parseFloat(card.getAttribute('data-price') || '0'),
                description: card.getAttribute('data-description'),
                color: card.getAttribute('data-color'),
                in_stock: card.getAttribute('data-instock') === 'true',
                stock_count: 5
            };
            
            // Notify parent page to increment cart count
            window.parent.postMessage({ type: 'add_to_cart', productId: id, productName: name, product: product }, '*');
        }

        function viewDetail(id) {
            const card = document.getElementById('card-' + id);
            const product = {
                id: card.getAttribute('data-id'),
                name: card.getAttribute('data-name'),
                image_url: card.getAttribute('data-image-url'),
                category: card.getAttribute('data-category'),
                price: parseFloat(card.getAttribute('data-price') || '0'),
                description: card.getAttribute('data-description'),
                color: card.getAttribute('data-color'),
                in_stock: card.getAttribute('data-instock') === 'true',
                stock_count: 5
            };
            window.parent.postMessage({ type: 'view_detail', productId: id, product: product }, '*');
        }

        // Click-to-drag-to-scroll logic for horizontal scrolling row
        const slider = document.querySelector('.product-grid');
        let isDown = false;
        let startX;
        let scrollLeft;
        let dragged = false;

        slider.addEventListener('mousedown', (e) => {
            isDown = true;
            dragged = false;
            startX = e.pageX - slider.offsetLeft;
            scrollLeft = slider.scrollLeft;
        });

        slider.addEventListener('mouseleave', () => {
            isDown = false;
        });

        slider.addEventListener('mouseup', () => {
            isDown = false;
        });

        slider.addEventListener('mousemove', (e) => {
            if (!isDown) return;
            const x = e.pageX - slider.offsetLeft;
            const walk = (x - startX) * 1.5; // Scroll speed factor
            if (Math.abs(x - startX) > 5) {
                dragged = true;
            }
            slider.scrollLeft = scrollLeft - walk;
        });

        // Prevent click triggers from firing if a drag action occurred
        slider.addEventListener('click', (e) => {
            if (dragged) {
                e.preventDefault();
                e.stopPropagation();
            }
        }, true);
    </script>
</body>
</html>`

// renderCatalogUITool compiles the products into a custom A2UI JSON payload wrapper.
func renderCatalogUITool(ctx agent.Context, args RenderArgs) (string, error) {
	tmpl, err := template.New("catalog").Parse(htmlTemplate)
	if err != nil {
		return "", fmt.Errorf("failed to parse template: %w", err)
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, args); err != nil {
		return "", fmt.Errorf("failed to execute template: %w", err)
	}

	htmlContent := buf.String()

	// Build A2UI payload mapping to custom HTML iframe
	a2uiPayload := []map[string]interface{}{
		{
			"beginRendering": map[string]interface{}{
				"surfaceId": "commerce-catalog",
				"root":      "details-root",
			},
		},
		{
			"surfaceUpdate": map[string]interface{}{
				"surfaceId": "commerce-catalog",
				"components": []map[string]interface{}{
					{
						"webFrameSrcdoc": map[string]interface{}{
							"htmlContent": map[string]interface{}{
								"literalString": htmlContent,
							},
							"height": 290,
						},
					},
				},
			},
		},
	}

	var jsonBuf bytes.Buffer
	enc := json.NewEncoder(&jsonBuf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(a2uiPayload); err != nil {
		return "", fmt.Errorf("failed to marshal A2UI payload: %w", err)
	}
	payloadJSON := jsonBuf.String()

	return fmt.Sprintf("<a2ui-json>\n%s\n</a2ui-json>", payloadJSON), nil
}

func main() {
	// 1. Load environment variables
	loadEnv()

	// 2. Load mock product catalog
	if err := loadProducts(); err != nil {
		log.Fatalf("Failed to load products.json: %v", err)
	}
	fmt.Printf("Loaded %d products successfully.\n", len(products))

	ctx := context.Background()

	// 3. Create the model
	modelName := os.Getenv("GEMINI_MODEL")
	if modelName == "" {
		modelName = "gemini-1.5-flash"
	}

	var clientConfig *genai.ClientConfig
	if os.Getenv("GOOGLE_GENAI_USE_VERTEXAI") == "true" {
		os.Unsetenv("GEMINI_API_KEY")
		clientConfig = &genai.ClientConfig{}
		log.Println("Initializing model client for Vertex AI backend...")
	} else {
		apiKey := os.Getenv("GEMINI_API_KEY")
		if apiKey == "" {
			log.Fatalf("GEMINI_API_KEY is not set in environment or .env file")
		}
		clientConfig = &genai.ClientConfig{
			APIKey: apiKey,
		}
		log.Println("Initializing model client for Developer Mode (API Studio)...")
	}

	model, err := gemini.NewModel(ctx, modelName, clientConfig)
	if err != nil {
		log.Fatalf("Failed to create model: %v", err)
	}

	// 4. Create function tools
	searchTool, err := functiontool.New[SearchArgs, SearchResult](functiontool.Config{
		Name:        "search_products",
		Description: "Searches for products from the catalog matching a query.",
	}, searchProductsTool)
	if err != nil {
		log.Fatalf("Failed to create search tool: %v", err)
	}

	detailsTool, err := functiontool.New[DetailsArgs, Product](functiontool.Config{
		Name:        "get_product_details",
		Description: "Retrieves details of a product by ID.",
	}, getProductDetailsTool)
	if err != nil {
		log.Fatalf("Failed to create details tool: %v", err)
	}

	cartTool, err := functiontool.New[AddToCartArgs, AddToCartResult](functiontool.Config{
		Name:        "add_to_cart",
		Description: "Adds a specified product to the shopping cart.",
	}, addToCartTool)
	if err != nil {
		log.Fatalf("Failed to create cart tool: %v", err)
	}

	uiTool, err := functiontool.New[RenderArgs, string](functiontool.Config{
		Name:        "render_catalog_ui",
		Description: "Constructs and returns the custom A2UI JSON presentation block for a list of products. ALWAYS use this to show products visually.",
	}, renderCatalogUITool)
	if err != nil {
		log.Fatalf("Failed to create UI tool: %v", err)
	}

	// 5. Initialize the Agent
	instruction := `You are a multimodal, elite Commerce Assistant. You help users find and shop for products (Apparel, Clothing, and Accessories).
You can accept text, image, and voice inputs.

CRITICAL REQUIREMENT FOR PRODUCT PRESENTATION:
Whenever you present, list, recommend, or refer to any products in your response (even if it is just a single product or search result):
1. You MUST first call the 'search_products' tool to retrieve the products.
2. You MUST then ALWAYS call the 'render_catalog_ui' tool with that list of products to generate the structured A2UI JSON payload.
3. You MUST include the exact output returned by 'render_catalog_ui' (enclosed in '<a2ui-json>...</a2ui-json>') directly inside your reply message.
4. Do NOT simply list the products in plain text or markdown lists. The visual carousel MUST always be rendered.

If the user wants details on a product, call 'get_product_details'.
If the user wants to add a product to their cart, call 'add_to_cart'.`

	commerceAgent, err := llmagent.New(llmagent.Config{
		Name:        "commerce_agent",
		Model:       model,
		Description: "A smart commerce agent that searches catalog and renders visual products.",
		Instruction: instruction,
		Tools:       []tool.Tool{searchTool, detailsTool, cartTool, uiTool},
	})
	if err != nil {
		log.Fatalf("Failed to create agent: %v", err)
	}

	// 6. Setup and run launcher
	config := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(commerceAgent),
	}

	// 6.5 Integrate Model Armor plugin if enabled
	maPlugin, err := createModelArmorPlugin(ctx)
	if err != nil {
		log.Fatalf("Failed to initialize Model Armor plugin: %v", err)
	}
	if maPlugin != nil {
		config.PluginConfig = runner.PluginConfig{
			Plugins: []*plugin.Plugin{maPlugin},
		}
	}

	l := full.NewLauncher()
	if err := l.Execute(ctx, config, os.Args[1:]); err != nil {
		log.Fatalf("Run failed: %v\n\n%s", err, l.CommandLineSyntax())
	}
}

func createModelArmorPlugin(ctx context.Context) (*plugin.Plugin, error) {
	if os.Getenv("MODEL_ARMOR_ENABLED") != "true" {
		return nil, nil
	}

	templateName := os.Getenv("MODEL_ARMOR_TEMPLATE")
	if templateName == "" {
		return nil, fmt.Errorf("MODEL_ARMOR_TEMPLATE env var is not set")
	}

	// Extract project and location from template path to determine endpoint
	parts := strings.Split(templateName, "/")
	if len(parts) != 6 || parts[0] != "projects" || parts[2] != "locations" || parts[4] != "templates" {
		return nil, fmt.Errorf("invalid MODEL_ARMOR_TEMPLATE format: %s", templateName)
	}
	location := parts[3]

	var endpoint string
	if location == "global" {
		endpoint = "modelarmor.googleapis.com:443"
	} else {
		endpoint = fmt.Sprintf("modelarmor.%s.rep.googleapis.com:443", location)
	}

	log.Println("[Model Armor Plugin] Initializing Model Armor client using Application Default Credentials...")
	client, err := modelarmor.NewClient(ctx, option.WithEndpoint(endpoint))
	if err != nil {
		return nil, fmt.Errorf("failed to create Model Armor client: %w", err)
	}

	return plugin.New(plugin.Config{
		Name: "model-armor-filter",
		OnUserMessageCallback: func(invCtx agent.InvocationContext, content *genai.Content) (*genai.Content, error) {
			if content == nil {
				return content, nil
			}

			// Gather user text parts
			var promptBuilder strings.Builder
			for _, part := range content.Parts {
				if part.Text != "" {
					promptBuilder.WriteString(part.Text)
				}
			}
			promptText := promptBuilder.String()
			if promptText == "" {
				return content, nil
			}

			log.Printf("[Model Armor Plugin] Sanitizing user prompt: %q\n", promptText)
			req := &modelarmorpb.SanitizeUserPromptRequest{
				Name: templateName,
				UserPromptData: &modelarmorpb.DataItem{
					DataItem: &modelarmorpb.DataItem_Text{
						Text: promptText,
					},
				},
			}

			resp, err := client.SanitizeUserPrompt(invCtx, req)
			if err != nil {
				return nil, fmt.Errorf("model armor sanitize call failed: %w", err)
			}

			result := resp.GetSanitizationResult()
			if result == nil {
				return nil, fmt.Errorf("empty sanitization result from model armor")
			}

			if result.GetFilterMatchState() == modelarmorpb.FilterMatchState_MATCH_FOUND {
				log.Printf("[Model Armor Plugin] Blocked prompt: matched safety/security filters\n")
				return nil, fmt.Errorf("security policy violation: prompt matched safety/security filters")
			}

			// If prompt text was modified/sanitized by Model Armor, update the parts
			metadata := result.GetSanitizationMetadata()
			if metadata != nil {
				processedChunk := metadata.GetStreamChunkProcessed()
				if processedChunk != nil && processedChunk.GetText() != "" {
					sanitizedText := processedChunk.GetText()
					if sanitizedText != promptText {
						log.Printf("[Model Armor Plugin] Sanitized prompt from %q to %q\n", promptText, sanitizedText)
						content.Parts = []*genai.Part{
							&genai.Part{
								Text: sanitizedText,
							},
						}
					}
				}
			}

			return content, nil
		},
		CloseFunc: func() error {
			log.Println("[Model Armor Plugin] Closing Model Armor client")
			return client.Close()
		},
	})
}
