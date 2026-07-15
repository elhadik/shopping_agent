import os
from google import genai

# Load env variables from .env
with open('.env') as f:
    for line in f:
        if line.strip() and not line.startswith('#'):
            key, val = line.strip().split('=', 1)
            os.environ[key] = val

client = genai.Client()
engine = client.agent_engines.get(name='projects/shade-sandbox/locations/us-central1/agentEngines/6376180629414871040')
print("Engine Name:", engine.name)
print("Specification details:")
print(engine.spec)
