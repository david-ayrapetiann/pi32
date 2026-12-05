"""Fake OpenAI-compatible endpoint for smoke-testing pi32.

Turn 1: streams a write tool call that creates out/hello.txt.
Turn 2: streams the final answer.
Also answers /v1/models so the agent has something to point at.
"""
import json
from http.server import BaseHTTPRequestHandler, HTTPServer

TOOL_TURN = [
    {"choices": [{"delta": {"content": "writing file"}}]},
    {"choices": [{"delta": {"tool_calls": [{"index": 0, "id": "call_1", "type": "function",
                                            "function": {"name": "write",
                                                         "arguments": "{\"path\":\"out/hello.txt\","}}]}}]},
    {"choices": [{"delta": {"tool_calls": [{"index": 0,
                                            "function": {"arguments": "\"content\":\"hi from pi32\"}"}}]}}]},
]
DONE_TURN = [{"choices": [{"delta": {"content": "done: wrote out/hello.txt"}}]}]


class H(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or b"{}")
        seen_tool = any(m.get("role") == "tool" for m in body.get("messages", []))
        chunks = DONE_TURN if seen_tool else TOOL_TURN
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        for c in chunks:
            self.wfile.write(b"data: " + json.dumps(c).encode() + b"\n\n")
            self.wfile.flush()
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()

    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps({"data": [{"id": "stub"}]}).encode())


if __name__ == "__main__":
    HTTPServer(("127.0.0.1", 8765), H).serve_forever()
