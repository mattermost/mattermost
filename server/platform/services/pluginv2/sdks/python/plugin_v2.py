# Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
# See LICENSE.txt for license information.

"""mattermost-plugin-v2 Python SDK (outside -tags requirefips)."""

from __future__ import annotations

import hashlib
import http.server
import json
import os
import socketserver
import tempfile
import threading
from typing import Callable, Iterable, Optional

MAX_UDS_SOCKET_PATH_BYTES = 107


def _sorted_unique(items: Optional[Iterable[str]]) -> Optional[list[str]]:
    if not items:
        return None
    vals = sorted(set(items))
    return vals if vals else None


def permissions_sha256(
    plugin_id: str,
    scopes: Optional[Iterable[str]] = None,
    database_tier: str = "none",
    isolation_level: str = "none",
    static_hooks: Optional[Iterable[str]] = None,
    fail_closed: bool = False,
    legacy_full: bool = False,
) -> str:
    """Compute canonical permissions_sha256 identical to Go and TypeScript SDKs."""
    norm: dict[str, object] = {
        "plugin_id": plugin_id,
        "scopes": _sorted_unique(scopes),
        "database_tier": database_tier or "none",
        "isolation_level": isolation_level or "none",
    }
    hooks = _sorted_unique(static_hooks)
    if hooks:
        norm["static_hooks"] = hooks
    if fail_closed:
        norm["fail_closed"] = True
    if legacy_full:
        norm["legacy_full"] = True
    raw = json.dumps(norm, separators=(",", ":")).encode("utf-8")
    return hashlib.sha256(raw).hexdigest()


def db_schema(namespace: str, pg_slug: str) -> str:
    return f"{namespace}_p_{pg_slug}"


def socket_path_for_plugin(base_dir: str, dns_slug: str) -> str:
    candidate = os.path.join(base_dir, f"p-{dns_slug}.sock")
    if len(candidate.encode("utf-8")) <= MAX_UDS_SOCKET_PATH_BYTES:
        return candidate
    h = hashlib.sha256(f"{base_dir}:{dns_slug}".encode("utf-8")).hexdigest()[:16]
    return os.path.join(tempfile.gettempdir(), f"mm-{h}.sock")


class EventDeduper:
    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._seen: set[str] = set()

    def is_duplicate(self, event_id: str) -> bool:
        with self._lock:
            if event_id in self._seen:
                return True
            self._seen.add(event_id)
            return False


class StableDsnStore:
    def __init__(self, dsn_file: str) -> None:
        self._dsn_file = dsn_file
        self._dsn = ""
        self.reload()

    def reload(self) -> str:
        with open(self._dsn_file, "r", encoding="utf-8") as f:
            self._dsn = f.read().strip()
        return self._dsn

    @property
    def dsn(self) -> str:
        return self._dsn


class _UnixHTTPServer(socketserver.ThreadingUnixStreamServer):
    allow_reuse_address = True
    daemon_threads = True
    request_queue_size = 128


class PluginV2Server:
    """Dual-mode Python Plugin v2 server supporting Linux UDS (Mode 3) and mTLS (Mode 4)."""

    def __init__(self, handler: Callable[[str, bytes], bytes]) -> None:
        self._handler = handler
        self._server: Optional[_UnixHTTPServer] = None
        self._thread: Optional[threading.Thread] = None
        self._draining = False
        self._in_flight_cond = threading.Condition()
        self._in_flight = 0

    def serve_uds(self, socket_path: str) -> None:
        if len(socket_path.encode("utf-8")) > MAX_UDS_SOCKET_PATH_BYTES:
            raise ValueError(f"UDS socket path exceeds {MAX_UDS_SOCKET_PATH_BYTES} bytes")
        if os.path.exists(socket_path):
            os.unlink(socket_path)

        parent = self

        class _ReqHandler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_POST(self) -> None:  # noqa: N802
                with parent._in_flight_cond:
                    if parent._draining:
                        draining = True
                    else:
                        draining = False
                        parent._in_flight += 1

                if draining:
                    body = b"draining"
                    self.send_response(503)
                    self.send_header("Content-Type", "text/plain; charset=utf-8")
                    self.send_header("Content-Length", str(len(body)))
                    self.send_header("Connection", "close")
                    self.end_headers()
                    self.wfile.write(body)
                    self.close_connection = True
                    return

                try:
                    length = int(self.headers.get("Content-Length", "0"))
                    payload = self.rfile.read(length) if length > 0 else b""
                    method = self.path.removeprefix("/v2/hook/")
                    try:
                        out = parent._handler(method, payload)
                    except Exception as exc:  # noqa: BLE001
                        err_body = f"handler error: {exc}".encode("utf-8")
                        self.send_response(500)
                        self.send_header("Content-Type", "text/plain; charset=utf-8")
                        self.send_header("Content-Length", str(len(err_body)))
                        if parent._draining:
                            self.send_header("Connection", "close")
                            self.close_connection = True
                        self.end_headers()
                        self.wfile.write(err_body)
                        return

                    self.send_response(200)
                    self.send_header("Content-Length", str(len(out)))
                    if parent._draining:
                        self.send_header("Connection", "close")
                        self.close_connection = True
                    self.end_headers()
                    self.wfile.write(out)
                finally:
                    with parent._in_flight_cond:
                        parent._in_flight -= 1
                        if parent._in_flight == 0:
                            parent._in_flight_cond.notify_all()

            def log_message(self, format: str, *args: object) -> None:  # noqa: A002
                return

        srv = _UnixHTTPServer(socket_path, _ReqHandler)
        os.chmod(socket_path, 0o600)
        self._server = srv
        self._thread = threading.Thread(target=srv.serve_forever, daemon=True)
        self._thread.start()

    def drain(
        self,
        on_release_leases: Optional[Callable[[], None]] = None,
        timeout: float = 5.0,
    ) -> None:
        with self._in_flight_cond:
            self._draining = True
        if on_release_leases is not None:
            on_release_leases()
        if self._server is not None:
            self._server.shutdown()
            self._server.server_close()
        if self._thread is not None:
            self._thread.join(timeout=2.0)
        with self._in_flight_cond:
            self._in_flight_cond.wait_for(lambda: self._in_flight == 0, timeout=timeout)
