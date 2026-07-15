import requests
import json

def test_chat():
    url = "http://localhost:8081/api/chat"
    payload = {
        "message": "Show me outdoor patio furniture",
        "sessionId": "test-session-stream-2",
        "userId": "test"
    }
    print("Querying /api/chat stream for tool call...")
    response = requests.post(url, json=payload, stream=True)
    print(f"Status: {response.status_code}")
    print("Headers:", response.headers)
    for line in response.iter_lines():
        if line:
            print("Line:", line.decode("utf-8"))

if __name__ == "__main__":
    test_chat()
