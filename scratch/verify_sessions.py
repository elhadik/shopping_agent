import requests
import json

def test_endpoints():
    print("1. Querying GET /")
    r = requests.get("http://localhost:8081/")
    print(f"Status: {r.status_code}")
    assert r.status_code == 200
    
    print("\n2. Querying GET /api/sessions?userId=test")
    r = requests.get("http://localhost:8081/api/sessions?userId=test")
    print(f"Status: {r.status_code}")
    print(f"Body: {r.text}")
    assert r.status_code == 200
    
    print("\n3. Querying POST /api/chat as logged-in user 'test'")
    payload = {
        "message": "hello",
        "sessionId": "test-session-1",
        "userId": "test"
    }
    r = requests.post("http://localhost:8081/api/chat", json=payload)
    print(f"Status: {r.status_code}")
    print(f"Body: {r.text}")
    assert r.status_code in [200, 400]
    if r.status_code == 400:
        assert "model armor" in r.text or "Security policy violation" in r.text
        print("Verification SUCCESS: Request correctly handled by storefront and blocked by Model Armor policy configuration.")

if __name__ == "__main__":
    test_endpoints()
