#!/usr/bin/env python3
"""Check whether Gemini, via OpenRouter, can extract a recipe from a bare YouTube URL.

Usage:
    test-youtube-url.py [URL] [--model MODEL] [--dry-run]

The API key is read from the OPENROUTER_API_KEY environment variable, or else
from the .env file in the repo root.
"""

import argparse
import json
import os
import re
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

API_URL = "https://openrouter.ai/api/v1/chat/completions"
REPO_ROOT = Path(__file__).resolve().parents[3]
ENV_FILE = REPO_ROOT / ".env"
LLM_GO = REPO_ROOT / "src/extraction/llm.go"


def load_key():
    key = os.environ.get("OPENROUTER_API_KEY", "").strip()
    if not key and ENV_FILE.exists():
        match = re.search(r"^(?:export )?OPENROUTER_API_KEY=(.*)$", ENV_FILE.read_text(), re.M)
        if match:
            key = match.group(1).strip().strip("\"'")
    if not key:
        sys.exit(f"No API key: set OPENROUTER_API_KEY in the environment or in {ENV_FILE}")
    return key


def load_app_prompt():
    """Reuse the app's media prompt so results are comparable to production."""
    match = re.search(r"func buildMediaPrompt\(.*?Sprintf\(`(.*?)`", LLM_GO.read_text(), re.S)
    if not match:
        sys.exit(f"Could not find the buildMediaPrompt prompt in {LLM_GO}")
    prompt = match.group(1).replace("%s", "cooking video. Watch and listen")
    return prompt + "\n\nIf you cannot access the video, return {\"error\": \"no video access\"} instead of guessing."


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    parser.add_argument("url", nargs="?", default="https://www.youtube.com/watch?v=6AIaz9VfBoE")
    parser.add_argument("--model", default="google/gemini-2.5-flash-lite")
    parser.add_argument("--dry-run", action="store_true", help="print the request without sending it")
    args = parser.parse_args()

    payload = {
        "model": args.model,
        # Vertex AI, the other Gemini provider, does not accept YouTube URLs.
        "provider": {"only": ["google-ai-studio"]},
        "messages": [{
            "role": "user",
            "content": [
                {"type": "text", "text": load_app_prompt()},
                {"type": "video_url", "video_url": {"url": args.url}},
            ],
        }],
    }

    if args.dry_run:
        print(json.dumps(payload, indent=2, ensure_ascii=False))
        return

    request = urllib.request.Request(
        API_URL,
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json", "Authorization": f"Bearer {load_key()}"},
    )

    start = time.monotonic()
    try:
        with urllib.request.urlopen(request, timeout=300) as response:
            body = json.load(response)
    except urllib.error.HTTPError as err:
        sys.exit(f"HTTP {err.code}: {err.read().decode(errors='replace')}")
    except OSError as err:
        sys.exit(f"Request failed: {err}")
    elapsed = time.monotonic() - start

    if body.get("error") or not body.get("choices"):
        sys.exit(f"API error: {json.dumps(body, indent=2)}")

    print(body["choices"][0]["message"]["content"])
    print(f"\n--- {body.get('provider')} / {body.get('model')}, {elapsed:.1f}s", file=sys.stderr)
    print(json.dumps(body.get("usage"), indent=2), file=sys.stderr)


if __name__ == "__main__":
    main()
