"""Log verification codes for the local Compose environment."""

import json
from http import HTTPStatus
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


class SMSGateway(BaseHTTPRequestHandler):
    token: str

    def do_GET(self):
        if self.path != "/healthz":
            self.send_error(HTTPStatus.NOT_FOUND)
            return
        self.respond(HTTPStatus.NO_CONTENT)

    def do_POST(self):
        if self.path != "/send":
            self.send_error(HTTPStatus.NOT_FOUND)
            return
        if self.headers.get("Authorization") != f"Bearer {self.token}":
            self.send_error(HTTPStatus.UNAUTHORIZED)
            return
        try:
            size = int(self.headers.get("Content-Length", "0"))
            if not 0 < size <= 4096:
                raise ValueError("invalid content length")
            message = json.loads(self.rfile.read(size))
            delivery = {key: message[key] for key in ("challenge_id", "purpose", "code")}
            if not all(isinstance(value, str) and value for value in delivery.values()):
                raise ValueError("invalid SMS payload")
        except (ValueError, KeyError, TypeError):
            self.send_error(HTTPStatus.BAD_REQUEST)
            return
        print(json.dumps(delivery))
        self.respond(HTTPStatus.ACCEPTED)

    def respond(self, status):
        self.send_response(status)
        self.send_header("Content-Length", "0")
        self.end_headers()


if __name__ == "__main__":
    SMSGateway.token = json.loads(Path(__file__).with_suffix(".json").read_text())["token"]
    with ThreadingHTTPServer(("0.0.0.0", 8091), SMSGateway) as server:
        server.serve_forever()
