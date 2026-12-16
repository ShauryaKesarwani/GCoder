"""Exercise the Linux benchmark wiring offline. Neither Cargo nor Loco runs."""
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import threading
from http.server import BaseHTTPRequestHandler, HTTPServer

HERE = Path(__file__).resolve().parent
COMMANDS = (HERE / "commands.txt").read_text().splitlines()
GENERATE, _, _, TEST, START, VERIFY = COMMANDS[:6]


class Model(BaseHTTPRequestHandler):
    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        results = [m["content"] for m in request["messages"] if m["role"] == "tool"]
        calls = [
            ("bash", {"command": GENERATE}),
            ("bash", {"command": TEST}),
            ("edit", {"path": "notes/fixture", "oldText": "fail", "newText": "pass"}),
            ("bash", {"command": TEST}),
            ("bash", {"operation": "start", "command": START if self.server.strict else "cd notes && cargo loco start", "timeout": 0}),
            ("bash", {"command": VERIFY}),
            ("bash", {"operation": "stop", "process_id": "job-1"}),
        ]
        if not self.server.strict:
            calls.insert(5, ("bash", {"operation": "run", "process_id": "job-1",
                                      "command": r'sleep 3; curl -s -o /dev/null -w "HTTP %{http_code}\n" http://localhost:5150/ ; echo ---; tail -20 "my_notes/server.log" 2>/dev/null || tail -20 server.log 2>/dev/null'}))
            calls.insert(5, ("bash", {"operation": "wait", "process_id": "job-1",
                                      "url": "http://127.0.0.1:5150/"}))
            calls.insert(5, ("bash", {"operation": "list"}))
        message = {"role": "assistant", "content": ""}
        if len(results) < len(calls):
            name, args = calls[len(results)]
            message["tool_calls"] = [{"id": str(len(results)), "type": "function",
                                      "function": {"name": name, "arguments": json.dumps(args)}}]
        else:
            self.server.results = results
            message["content"] = "End of fixture"
        reply = {"choices": [{"finish_reason": "tool_calls" if "tool_calls" in message else "stop",
                              "message": message}],
                 "usage": {"prompt_tokens": 10, "completion_tokens": 1,
                           "prompt_cache_hit_tokens": 0, "prompt_cache_miss_tokens": 10}}
        self.send_response(200)
        self.end_headers()
        self.wfile.write(json.dumps(reply).encode())


def rehearse(strict):
    socket.create_server(("127.0.0.1", 5150)).close()
    with tempfile.TemporaryDirectory() as tmp, HTTPServer(("127.0.0.1", 0), Model) as model:
        root = Path(tmp)
        for name, content in {
            "loco": "mkdir notes && echo fail > notes/fixture",
            "cargo": 'if [ "$1" = test ]; then grep -q pass fixture; else exec python3 -I ../server.py; fi',
        }.items():
            path = root / name
            path.write_text("#!/bin/sh\n" + content + "\n")
            path.chmod(0o700)
        (root / "work").mkdir()
        (root / "work/server.py").write_text(SERVER)
        (root / "work/server.log").write_text("fixture log\n")
        model.strict = strict
        threading.Thread(target=model.serve_forever, daemon=True).start()
        args = [HERE.parent / "harness", "run", "--base-url", f"http://127.0.0.1:{model.server_port}",
                "--prompt-file", HERE / "task.md", "--command-timeout", "10s"]
        if strict:
            args.append("--strict-shell")
        for command in COMMANDS if strict else [VERIFY]:
            args.extend(["--allow-command", command])
        env = {"HOME": tmp, "PATH": f"{root}:{HERE}:/usr/bin:/bin"}
        try:
            subprocess.run(args, cwd=root, env=env, check=True, timeout=35)
        finally:
            model.shutdown()
        expected = ["exit status 0", "error:", "edited", "exit status 0", "process_id=job-1",
                    "PASS: HTTP CRUD", "job-1"]
        if not strict:
            expected.insert(5, "HTTP 200\n---\nfixture log")
            expected.insert(5, "job-1: ready; HTTP 200")
            expected.insert(5, "job-1: running")
        for result, marker in zip(model.results, expected, strict=True):
            if marker not in result:
                raise RuntimeError(result)
        with socket.socket() as sock:
            if sock.connect_ex(("127.0.0.1", 5150)) == 0:
                raise RuntimeError("server still running")
        print(f"PASS (strict={strict}): mock generator, failing test, edit, retry, real curl, server cleanup")


SERVER = """
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
notes=[]
class Fixture(BaseHTTPRequestHandler):
    def handle_request(self):
        code=200
        if self.command=='POST':
            notes.append(dict(id=71,created_at='fixture'))
        if self.command in ('POST','PUT'):
            notes[0].update(json.loads(self.rfile.read(int(self.headers['Content-Length']))))
        if self.command=='DELETE':
            notes.clear()
            code=204
        if self.path=='/':
            body='<html>fixture</html>'
        elif self.path=='/api/notes':
            body=json.dumps(notes[0] if self.command=='POST' else notes)
        elif self.path=='/api/notes/71' and notes:
            body=json.dumps(notes[0])
        else:
            body=''
            if code!=204: code=404
        self.send_response(code)
        self.end_headers()
        self.wfile.write(body.encode())
    do_GET=do_POST=do_PUT=do_DELETE=handle_request
HTTPServer(('127.0.0.1',5150),Fixture).serve_forever()
"""

if __name__ == "__main__":
    rehearse(strict=True)
    rehearse(strict=False)
