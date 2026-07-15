import json
import subprocess
import requests

def test_query():
    # Get access token
    token = subprocess.check_output(["gcloud", "auth", "print-access-token"]).decode().strip()
    
    url = "https://us-central1-aiplatform.googleapis.com/v1/projects/shade-sandbox/locations/us-central1/reasoningEngines/6376180629414871040:query"
    
    headers = {
        "Authorization": f"Bearer {token}",
        "Content-Type": "application/json"
    }
    
    # Construct standard ADK on_message_send request payload
    payload = {
        "classMethod": "on_message_send",
        "input": {
            "request": {
                "message": {
                    "author": "user",
                    "content": {
                        "parts": [
                            {"text": "hello, do you have any outdoor chairs?"}
                        ]
                    }
                },
                "session": {
                    "id": "test-session-re-1",
                    "appName": "commerce_agent",
                    "userId": "test",
                    "events": []
                }
            },
            "context": {}
        }
    }
    
    print("Querying Reasoning Engine...")
    response = requests.post(url, headers=headers, json=payload)
    print(f"Status: {response.status_code}")
    try:
        print("Response Body:")
        print(json.dumps(response.json(), indent=2))
    except Exception as e:
        print(response.text)

if __name__ == "__main__":
    test_query()
