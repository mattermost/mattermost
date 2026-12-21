# Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
# See LICENSE.txt for license information.

"""Minimal Python reference implementation for the Mattermost Plugin v2 gRPC contract.

This module is kept strictly as a minimal, zero-dependency reference showing how a
non-Go process aligns with the Plugin v2 protobuf/gRPC contract defined in
``server/platform/services/pluginv2/proto/v2/plugin_v2.proto``:

- Canonical ``mattermost.plugin.v2.PluginHooksService`` and ``grpc.health.v1.Health``
  method paths, protobuf wire framing, and ``grpc-status`` codes.
- Mode 3 Linux UDS trust: ``0600`` socket permissions, ``SO_PEERCRED`` peer UID/PID
  verification, ``<spawn_id>`` socket naming, and ``MM_PLUGIN_AUTH_FD`` /
  ``x-mm-spawn-token`` constant-time authentication.
- Lockstep readiness (``NOT_SERVING`` -> ``activate()`` -> ``SERVING`` -> ``drain()``
  -> ``NOT_SERVING``) and separation of ``drain()`` (SIGTERM) from ``OnDeactivate``.

For production plugins (including ``-tags requirefips``), use the Go SDK in
``server/platform/services/pluginv2/sdk/``.
"""

from __future__ import annotations

import hashlib
import hmac
import http.server
import json
import os
import socket
import socketserver
import struct
import sys
import tempfile
import threading
from typing import Any, Callable, Iterable, Optional

MAX_UDS_SOCKET_PATH_BYTES = 107

# Canonical gRPC service names matching proto/v2/plugin_v2.proto & grpc.health.v1.
PLUGIN_HOOKS_SERVICE = "mattermost.plugin.v2.PluginHooksService"
CORE_GATEWAY_SERVICE = "mattermost.plugin.v2.CoreGatewayService"
GRPC_HEALTH_SERVICE = "grpc.health.v1.Health"

# gRPC metadata keys & Mode 3 environment variables matching sdk/uds_trust.go.
SPAWN_TOKEN_METADATA_KEY = "x-mm-spawn-token"
ACTOR_TOKEN_METADATA_KEY = "x-mm-actor-token"
ENV_AUTH_FD = "MM_PLUGIN_AUTH_FD"

# grpc.health.v1.HealthCheckResponse.ServingStatus enum values.
HEALTH_UNKNOWN = 0
HEALTH_SERVING = 1
HEALTH_NOT_SERVING = 2

# Standard gRPC status codes.
GRPC_OK = 0
GRPC_INVALID_ARGUMENT = 3
GRPC_UNIMPLEMENTED = 12
GRPC_INTERNAL = 13
GRPC_UNAVAILABLE = 14
GRPC_UNAUTHENTICATED = 16


def grpc_method_path(service: str, method: str) -> str:
    return f"/{service}/{method}"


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
    """Compute canonical permissions_sha256 identical to Go's ManifestPermissions.PermissionsSHA256."""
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


def socket_path_for_plugin(base_dir: str, dns_slug: str) -> str:
    candidate = os.path.join(base_dir, f"p-{dns_slug}.sock")
    if len(candidate.encode("utf-8")) <= MAX_UDS_SOCKET_PATH_BYTES:
        return candidate
    h = hashlib.sha256(f"{base_dir}:{dns_slug}".encode("utf-8")).hexdigest()[:16]
    return os.path.join(tempfile.gettempdir(), f"mm-{h}.sock")


def socket_path_for_plugin_spawn(base_dir: str, dns_slug: str, spawn_id: str) -> str:
    """Construct a unique per-spawn UDS path matching Go's sdk.SocketPathForPluginSpawn."""
    if not spawn_id:
        return socket_path_for_plugin(base_dir, dns_slug)
    candidate = os.path.join(base_dir, f"p-{dns_slug}-{spawn_id}.sock")
    if len(candidate.encode("utf-8")) <= MAX_UDS_SOCKET_PATH_BYTES:
        return candidate
    h = hashlib.sha256(f"{base_dir}:{dns_slug}:{spawn_id}".encode("utf-8")).hexdigest()[:16]
    return os.path.join(tempfile.gettempdir(), f"mm-{h}-{spawn_id}.sock")


def read_spawn_token_from_env() -> str:
    """Read and close the Mode 3 spawn token from MM_PLUGIN_AUTH_FD (returns '' if unset)."""
    raw = os.environ.get(ENV_AUTH_FD, "").strip()
    if not raw:
        return ""
    try:
        fd = int(raw)
    except ValueError as exc:
        raise ValueError(f"invalid {ENV_AUTH_FD}={raw!r}") from exc
    if fd < 3:
        raise ValueError(f"invalid {ENV_AUTH_FD}={fd} (must be >= 3)")
    with os.fdopen(fd, "rb", closefd=True) as fh:
        data = fh.read(512)
    token = data.decode("utf-8").strip()
    if not token:
        raise ValueError(f"empty spawn token read from {ENV_AUTH_FD} (fd={fd})")
    return token


def validate_spawn_token(received: Optional[str], expected: str) -> bool:
    """Constant-time spawn token verification matching sdk.ValidateSpawnToken."""
    if not expected:
        return True
    if not received:
        return False
    return hmac.compare_digest(received.encode("utf-8"), expected.encode("utf-8"))


def verify_uds_peer_cred(
    sock: socket.socket,
    expected_uid: Optional[int] = None,
    expected_pid: int = 0,
) -> tuple[int, int, int]:
    """Verify Linux SO_PEERCRED (pid, uid, gid) on a connected AF_UNIX socket."""
    want_uid = os.getuid() if expected_uid is None else expected_uid
    if sys.platform != "linux" or not hasattr(socket, "SO_PEERCRED"):
        return (0, want_uid, 0)
    raw = sock.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, struct.calcsize("3i"))
    pid, uid, gid = struct.unpack("3i", raw)
    if uid != want_uid:
        raise PermissionError(f"uds peer uid mismatch: got {uid}, want {want_uid}")
    if expected_pid > 0 and pid != expected_pid:
        raise PermissionError(f"uds peer pid mismatch: got {pid}, want {expected_pid}")
    return (pid, uid, gid)


# ============================================================================
# Minimal stdlib protobuf wire & gRPC length-prefixed framing helpers
# ============================================================================

def encode_grpc_frame(payload: bytes) -> bytes:
    """Wrap raw protobuf bytes in a 5-byte uncompressed gRPC length-prefixed frame."""
    return b"\x00" + struct.pack(">I", len(payload)) + payload


def decode_grpc_frame(frame: bytes) -> bytes:
    """Unwrap an uncompressed 5-byte gRPC length-prefixed frame."""
    if len(frame) < 5:
        raise ValueError("truncated gRPC frame header")
    compressed = frame[0]
    if compressed != 0:
        raise ValueError("compressed gRPC frames are not supported by reference SDK")
    length = struct.unpack(">I", frame[1:5])[0]
    if len(frame) < 5 + length:
        raise ValueError("truncated gRPC frame payload")
    return frame[5 : 5 + length]


def _encode_varint(value: int) -> bytes:
    out = bytearray()
    v = value
    while True:
        b = v & 0x7F
        v >>= 7
        if v:
            out.append(b | 0x80)
        else:
            out.append(b)
            break
    return bytes(out)


def _decode_varint(buf: bytes, pos: int) -> tuple[int, int]:
    shift = 0
    result = 0
    while pos < len(buf):
        b = buf[pos]
        pos += 1
        result |= (b & 0x7F) << shift
        if not (b & 0x80):
            return result, pos
        shift += 7
    raise ValueError("truncated protobuf varint")


def _encode_bytes_field(field_num: int, data: bytes) -> bytes:
    if not data:
        return b""
    tag = (field_num << 3) | 2
    return _encode_varint(tag) + _encode_varint(len(data)) + data


def _encode_varint_field(field_num: int, value: int) -> bytes:
    if value == 0:
        return b""
    tag = (field_num << 3) | 0
    return _encode_varint(tag) + _encode_varint(value)


def _decode_fields(buf: bytes) -> list[tuple[int, int, Any]]:
    pos = 0
    fields: list[tuple[int, int, Any]] = []
    while pos < len(buf):
        tag, pos = _decode_varint(buf, pos)
        field_num = tag >> 3
        wire_type = tag & 0x07
        if wire_type == 0:
            val, pos = _decode_varint(buf, pos)
            fields.append((field_num, wire_type, val))
        elif wire_type == 2:
            length, pos = _decode_varint(buf, pos)
            if pos + length > len(buf):
                raise ValueError("truncated protobuf length-delimited field")
            fields.append((field_num, wire_type, buf[pos : pos + length]))
            pos += length
        elif wire_type == 5:
            pos += 4
        elif wire_type == 1:
            pos += 8
        else:
            raise ValueError(f"unsupported protobuf wire type {wire_type}")
    return fields


def encode_health_check_request(service: str = "") -> bytes:
    return _encode_bytes_field(1, service.encode("utf-8"))


def decode_health_check_request(buf: bytes) -> str:
    for fnum, wtype, val in _decode_fields(buf):
        if fnum == 1 and wtype == 2:
            return val.decode("utf-8")
    return ""


def encode_health_check_response(status: int) -> bytes:
    return _encode_varint_field(1, status)


def decode_health_check_response(buf: bytes) -> int:
    for fnum, wtype, val in _decode_fields(buf):
        if fnum == 1 and wtype == 0:
            return int(val)
    return HEALTH_UNKNOWN


def encode_raw_hook_request(method: str, payload: bytes) -> bytes:
    return _encode_bytes_field(1, method.encode("utf-8")) + _encode_bytes_field(2, payload)


def decode_raw_hook_request(buf: bytes) -> tuple[str, bytes]:
    method = ""
    payload = b""
    for fnum, wtype, val in _decode_fields(buf):
        if fnum == 1 and wtype == 2:
            method = val.decode("utf-8")
        elif fnum == 2 and wtype == 2:
            payload = val
    return method, payload


def encode_raw_hook_response(payload: bytes) -> bytes:
    return _encode_bytes_field(1, payload)


def decode_raw_hook_response(buf: bytes) -> bytes:
    for fnum, wtype, val in _decode_fields(buf):
        if fnum == 1 and wtype == 2:
            return val
    return b""


def encode_implemented_response(hooks: Iterable[str]) -> bytes:
    return b"".join(_encode_bytes_field(1, h.encode("utf-8")) for h in sorted(set(hooks)))


def decode_implemented_response(buf: bytes) -> list[str]:
    return [val.decode("utf-8") for fnum, wtype, val in _decode_fields(buf) if fnum == 1 and wtype == 2]


def encode_message_hook_request(
    post_id: str = "",
    channel_id: str = "",
    team_id: str = "",
    user_id: str = "",
    message: str = "",
) -> bytes:
    return (
        _encode_bytes_field(1, post_id.encode("utf-8"))
        + _encode_bytes_field(2, channel_id.encode("utf-8"))
        + _encode_bytes_field(3, team_id.encode("utf-8"))
        + _encode_bytes_field(4, user_id.encode("utf-8"))
        + _encode_bytes_field(5, message.encode("utf-8"))
    )


def decode_message_hook_request(buf: bytes) -> dict[str, str]:
    out = {"post_id": "", "channel_id": "", "team_id": "", "user_id": "", "message": ""}
    mapping = {1: "post_id", 2: "channel_id", 3: "team_id", 4: "user_id", 5: "message"}
    for fnum, wtype, val in _decode_fields(buf):
        if fnum in mapping and wtype == 2:
            out[mapping[fnum]] = val.decode("utf-8")
    return out


def encode_message_hook_response(modified_message: str = "", reject_reason: str = "") -> bytes:
    return (
        _encode_bytes_field(1, modified_message.encode("utf-8"))
        + _encode_bytes_field(2, reject_reason.encode("utf-8"))
    )


def decode_message_hook_response(buf: bytes) -> dict[str, str]:
    out = {"modified_message": "", "reject_reason": ""}
    for fnum, wtype, val in _decode_fields(buf):
        if fnum == 1 and wtype == 2:
            out["modified_message"] = val.decode("utf-8")
        elif fnum == 2 and wtype == 2:
            out["reject_reason"] = val.decode("utf-8")
    return out


def encode_lifecycle_response(error_message: str = "") -> bytes:
    return _encode_bytes_field(1, error_message.encode("utf-8"))


# ============================================================================
# Reference UDS Server aligned to PluginHooksService + grpc.health.v1.Health
# ============================================================================

class _PeerCredUnixHTTPServer(socketserver.ThreadingUnixStreamServer):
    allow_reuse_address = True
    daemon_threads = True
    request_queue_size = 128

    def __init__(
        self,
        server_address: str,
        handler_cls: type[http.server.BaseHTTPRequestHandler],
        expected_uid: int,
        expected_pid: int,
        on_reject: Callable[[], None],
    ) -> None:
        self._expected_uid = expected_uid
        self._expected_pid = expected_pid
        self._on_reject = on_reject
        super().__init__(server_address, handler_cls)

    def verify_request(self, request: Any, client_address: Any) -> bool:
        try:
            verify_uds_peer_cred(request, self._expected_uid, self._expected_pid)
            return True
        except PermissionError:
            self._on_reject()
            return False


class PluginV2Server:
    """Minimal Linux UDS (Mode 3) Plugin v2 reference server aligned to the gRPC contract."""

    def __init__(
        self,
        handler: Callable[[str, bytes], bytes],
        *,
        spawn_token: str = "",
        expected_peer_pid: int = 0,
        implemented_hooks: Optional[Iterable[str]] = None,
        on_message_will_be_posted: Optional[Callable[[dict[str, str]], dict[str, str]]] = None,
        on_deactivate: Optional[Callable[[], None]] = None,
    ) -> None:
        self._handler = handler
        self._spawn_token = spawn_token
        self._expected_peer_pid = expected_peer_pid
        self._implemented_hooks = sorted(set(implemented_hooks or []))
        self._on_message_will_be_posted = on_message_will_be_posted
        self._on_deactivate = on_deactivate

        self._server: Optional[_PeerCredUnixHTTPServer] = None
        self._thread: Optional[threading.Thread] = None
        self._ready = False
        self._draining = False
        self._in_flight_cond = threading.Condition()
        self._in_flight = 0
        self._peer_cred_rejected = 0

    @property
    def peer_cred_rejected_count(self) -> int:
        with self._in_flight_cond:
            return self._peer_cred_rejected

    def _inc_peer_rejected(self) -> None:
        with self._in_flight_cond:
            self._peer_cred_rejected += 1

    def activate(self) -> None:
        """Mark the server ready so grpc.health.v1.Health/Check reports SERVING."""
        with self._in_flight_cond:
            if not self._draining:
                self._ready = True

    def health_status(self) -> int:
        with self._in_flight_cond:
            return HEALTH_SERVING if (self._ready and not self._draining) else HEALTH_NOT_SERVING

    def dispatch_grpc(
        self,
        full_method: str,
        req_bytes: bytes,
        spawn_token: Optional[str] = None,
    ) -> tuple[int, bytes, str]:
        """Dispatch one gRPC unary RPC and return (grpc_status, proto_response_bytes, message)."""
        if not validate_spawn_token(spawn_token, self._spawn_token):
            return GRPC_UNAUTHENTICATED, b"", "pluginv2: invalid or missing spawn token"

        if full_method == grpc_method_path(GRPC_HEALTH_SERVICE, "Check"):
            return GRPC_OK, encode_health_check_response(self.health_status()), ""

        with self._in_flight_cond:
            if self._draining:
                return GRPC_UNAVAILABLE, b"", "server draining"
            self._in_flight += 1

        try:
            if full_method == grpc_method_path(PLUGIN_HOOKS_SERVICE, "GetImplemented"):
                hooks = list(self._implemented_hooks)
                if self._on_message_will_be_posted is not None and "MessageWillBePosted" not in hooks:
                    hooks.append("MessageWillBePosted")
                if self._on_deactivate is not None and "OnDeactivate" not in hooks:
                    hooks.append("OnDeactivate")
                return GRPC_OK, encode_implemented_response(hooks), ""

            if full_method == grpc_method_path(PLUGIN_HOOKS_SERVICE, "InvokeRawHook"):
                try:
                    method, payload = decode_raw_hook_request(req_bytes)
                except ValueError as exc:
                    return GRPC_INVALID_ARGUMENT, b"", str(exc)
                try:
                    out = self._handler(method, payload)
                except Exception as exc:  # noqa: BLE001
                    return GRPC_INTERNAL, b"", f"handler error: {exc}"
                return GRPC_OK, encode_raw_hook_response(out), ""

            if full_method == grpc_method_path(PLUGIN_HOOKS_SERVICE, "MessageWillBePosted"):
                try:
                    msg_req = decode_message_hook_request(req_bytes)
                except ValueError as exc:
                    return GRPC_INVALID_ARGUMENT, b"", str(exc)
                if self._on_message_will_be_posted is not None:
                    try:
                        resp = self._on_message_will_be_posted(msg_req) or {}
                    except Exception as exc:  # noqa: BLE001
                        return GRPC_INTERNAL, b"", f"handler error: {exc}"
                    return (
                        GRPC_OK,
                        encode_message_hook_response(
                            modified_message=resp.get("modified_message", ""),
                            reject_reason=resp.get("reject_reason", ""),
                        ),
                        "",
                    )
                try:
                    out = self._handler("MessageWillBePosted", json.dumps(msg_req).encode("utf-8"))
                    parsed = json.loads(out.decode("utf-8")) if out else {}
                except Exception as exc:  # noqa: BLE001
                    return GRPC_INTERNAL, b"", f"handler error: {exc}"
                return (
                    GRPC_OK,
                    encode_message_hook_response(
                        modified_message=parsed.get("modified_message", ""),
                        reject_reason=parsed.get("reject_reason", ""),
                    ),
                    "",
                )

            if full_method == grpc_method_path(PLUGIN_HOOKS_SERVICE, "OnDeactivate"):
                if self._on_deactivate is not None:
                    try:
                        self._on_deactivate()
                    except Exception as exc:  # noqa: BLE001
                        return GRPC_INTERNAL, encode_lifecycle_response(str(exc)), str(exc)
                return GRPC_OK, encode_lifecycle_response(), ""

            return GRPC_UNIMPLEMENTED, b"", f"unknown gRPC method {full_method}"
        finally:
            with self._in_flight_cond:
                self._in_flight -= 1
                if self._in_flight == 0:
                    self._in_flight_cond.notify_all()

    def serve_uds(self, socket_path: str) -> None:
        if len(socket_path.encode("utf-8")) > MAX_UDS_SOCKET_PATH_BYTES:
            raise ValueError(f"UDS socket path exceeds {MAX_UDS_SOCKET_PATH_BYTES} bytes")
        if os.path.exists(socket_path):
            os.unlink(socket_path)

        parent = self

        class _GRPCFrameHandler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def do_POST(self) -> None:  # noqa: N802
                length = int(self.headers.get("Content-Length", "0"))
                raw_body = self.rfile.read(length) if length > 0 else b""
                token = self.headers.get(SPAWN_TOKEN_METADATA_KEY)
                try:
                    req_proto = decode_grpc_frame(raw_body) if raw_body else b""
                except ValueError as exc:
                    self._write_grpc(GRPC_INVALID_ARGUMENT, b"", str(exc))
                    return

                code, resp_proto, msg = parent.dispatch_grpc(self.path, req_proto, spawn_token=token)
                self._write_grpc(code, resp_proto, msg)

            def _write_grpc(self, code: int, resp_proto: bytes, msg: str) -> None:
                framed = encode_grpc_frame(resp_proto) if code == GRPC_OK else b""
                self.send_response(200)
                self.send_header("Content-Type", "application/grpc+proto")
                self.send_header("grpc-status", str(code))
                if msg:
                    self.send_header("grpc-message", msg)
                self.send_header("Content-Length", str(len(framed)))
                if parent._draining:
                    self.send_header("Connection", "close")
                    self.close_connection = True
                self.end_headers()
                if framed:
                    self.wfile.write(framed)

            def log_message(self, format: str, *args: object) -> None:  # noqa: A002
                return

        srv = _PeerCredUnixHTTPServer(
            socket_path,
            _GRPCFrameHandler,
            expected_uid=os.getuid(),
            expected_pid=self._expected_peer_pid,
            on_reject=self._inc_peer_rejected,
        )
        os.chmod(socket_path, 0o600)
        self._server = srv
        self._thread = threading.Thread(target=srv.serve_forever, daemon=True)
        self._thread.start()

    def drain(
        self,
        on_release_leases: Optional[Callable[[], None]] = None,
        timeout: float = 5.0,
    ) -> None:
        """Gracefully drain in-flight RPCs on SIGTERM without calling OnDeactivate."""
        with self._in_flight_cond:
            self._draining = True
            self._ready = False
        if on_release_leases is not None:
            on_release_leases()
        if self._server is not None:
            self._server.shutdown()
            self._server.server_close()
        if self._thread is not None:
            self._thread.join(timeout=2.0)
        with self._in_flight_cond:
            self._in_flight_cond.wait_for(lambda: self._in_flight == 0, timeout=timeout)
