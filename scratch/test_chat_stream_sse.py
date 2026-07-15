import json
import requests

def test_stream():
    url = "http://localhost:8081/api/chat"
    payload = {
        "message": "Show me outdoor patio furniture",
        "sessionId": "test-session-stream-final-1",
        "userId": "storefront-user"
    }
    
    print("Sending POST request to /api/chat...")
    headers = {"Content-Type": "application/json", "Accept": "text/event-stream"}
    
    try:
        response = requests.post(url, json=payload, headers=headers, stream=True, timeout=120)
        print(f"Response Status Code: {response.status_code}")
        print(f"Response Headers: {dict(response.headers)}")
        
        if response.status_code != 200:
            print(f"Error: {response.text}")
            return
            
        for line in response.iter_lines():
            if line:
                decoded_line = line.decode('utf-8')
                print(f"Received Line: {decoded_line}")
                if decoded_line.startswith("data:"):
                    data_str = decoded_line[5:].strip()
                    if data_str == "[DONE]":
                        print("Stream Finished ([DONE] received)")
                        break
                    try:
                        event = json.loads(data_str)
                        text = event.get("text", "")
                        a2ui = event.get("a2ui", "")
                        print(f"  -> Text length so far: {len(text)}")
                        if a2ui:
                            print(f"  -> A2UI Payload Found! Length: {len(a2ui)}")
                            print(f"     Payload preview: {a2ui[:100]}...")
                    except Exception as ex:
                        print(f"  -> Failed to parse JSON data: {ex}")
    except Exception as e:
        print(f"Request failed: {e}")

if __name__ == "__main__":
    test_stream()
