# Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
# See LICENSE.txt for license information.

import concurrent.futures
import http.client
import os
import socket
import stat
import sys
import tempfile
import threading
import time
import unittest

from plugin_v2 import (
    ENV_AUTH_FD,
    GRPC_HEALTH_SERVICE,
    GRPC_INTERNAL,
    GRPC_OK,
    GRPC_UNAUTHENTICATED,
    GRPC_UNIMPLEMENTED,
    HEALTH_NOT_SERVING,
    HEALTH_SERVING,
    MAX_UDS_SOCKET_PATH_BYTES,
    PLUGIN_HOOKS_SERVICE,
    SPAWN_TOKEN_METADATA_KEY,
    PluginV2Server,
    decode_grpc_frame,
    decode_health_check_response,
    decode_implemented_response,
    decode_message_hook_response,
    decode_raw_hook_response,
    encode_grpc_frame,
    encode_health_check_request,
    encode_message_hook_request,
    encode_raw_hook_request,
    grpc_method_path,
    permissions_sha256,
    read_spawn_token_from_env,
    socket_path_for_plugin,
    socket_path_for_plugin_spawn,
)

# Golden vector verified identical to Go's contract.ManifestPermissions.PermissionsSHA256.
GOLDEN_WEAVE_SHA256 = "fc204922f5dcfe530ba300b24ce02977ca0baf3dbf86bf40a838f48a44773614"


class _UnixGRPCClient:
    def __init__(self, socket_path: str, spawn_token: str = "") -> None:
        self._socket_path = socket_path
        self._spawn_token = spawn_token

    def call(
        self,
        service: str,
        method: str,
        req_proto: bytes = b"",
        spawn_token: str | None = None,
    ) -> tuple[int, bytes, str]:
        conn = http.client.HTTPConnection("localhost")
        sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        sock.connect(self._socket_path)
        conn.sock = sock
        try:
            headers = {"Content-Type": "application/grpc+proto"}
            tok = self._spawn_token if spawn_token is None else spawn_token
            if tok:
                headers[SPAWN_TOKEN_METADATA_KEY] = tok
            conn.request(
                "POST",
                grpc_method_path(service, method),
                body=encode_grpc_frame(req_proto),
                headers=headers,
            )
            resp = conn.getresponse()
            raw = resp.read()
            status = int(resp.getheader("grpc-status", "13"))
            msg = resp.getheader("grpc-message", "")
            payload = decode_grpc_frame(raw) if raw else b""
            return status, payload, msg
        finally:
            conn.close()


class TestPythonReferenceSDK(unittest.TestCase):
    def test_permissions_sha256_and_spawn_socket_paths(self) -> None:
        h1 = permissions_sha256(
            plugin_id="com.mattermost.weave",
            scopes=["posts:read", "cache:own", "leases:own"],
            database_tier="own_tables",
            isolation_level="isolated",
        )
        h2 = permissions_sha256(
            plugin_id="com.mattermost.weave",
            scopes=["leases:own", "posts:read", "cache:own", "posts:read"],
            database_tier="own_tables",
            isolation_level="isolated",
        )
        self.assertEqual(h1, GOLDEN_WEAVE_SHA256)
        self.assertEqual(h1, h2)

        long_dir = "/var/lib/mattermost/very/deeply/nested/tarball/unpack/directory/with/extremely/long/path/components/plugins"
        self.assertLessEqual(
            len(socket_path_for_plugin(long_dir, "com-mattermost-plugin-legal-hold").encode("utf-8")),
            MAX_UDS_SOCKET_PATH_BYTES,
        )
        p1 = socket_path_for_plugin_spawn(long_dir, "com-mattermost-plugin-legal-hold", "deadbeef")
        p2 = socket_path_for_plugin_spawn(long_dir, "com-mattermost-plugin-legal-hold", "cafebabe")
        self.assertNotEqual(p1, p2)
        self.assertLessEqual(len(p1.encode("utf-8")), MAX_UDS_SOCKET_PATH_BYTES)

    def test_read_spawn_token_from_env_pipe(self) -> None:
        r_fd, w_fd = os.pipe()
        os.write(w_fd, b"a1b2c3d4e5f6\n")
        os.close(w_fd)
        prev = os.environ.get(ENV_AUTH_FD)
        os.environ[ENV_AUTH_FD] = str(r_fd)
        try:
            self.assertEqual(read_spawn_token_from_env(), "a1b2c3d4e5f6")
        finally:
            if prev is None:
                os.environ.pop(ENV_AUTH_FD, None)
            else:
                os.environ[ENV_AUTH_FD] = prev

    def test_grpc_contract_health_hooks_spawn_token_and_deactivate(self) -> None:
        deactivated = False

        def _handler(method: str, payload: bytes) -> bytes:
            if method == "fail":
                raise RuntimeError("synthetic handler failure")
            return f"py:{method}:{payload.decode('utf-8')}".encode("utf-8")

        def _msg_hook(req: dict[str, str]) -> dict[str, str]:
            if "block" in req["message"]:
                return {"reject_reason": "blocked"}
            return {"modified_message": f"[py] {req['message']}"}

        def _on_deactivate() -> None:
            nonlocal deactivated
            deactivated = True

        token = "0123456789abcdef" * 4
        with tempfile.TemporaryDirectory(prefix="mm-py-grpc-") as tmpdir:
            sock_path = socket_path_for_plugin_spawn(tmpdir, "py-demo", "11223344")
            srv = PluginV2Server(
                _handler,
                spawn_token=token,
                implemented_hooks=["InvokeRawHook"],
                on_message_will_be_posted=_msg_hook,
                on_deactivate=_on_deactivate,
            )
            srv.serve_uds(sock_path)
            try:
                self.assertEqual(stat.S_IMODE(os.stat(sock_path).st_mode), 0o600)
                client = _UnixGRPCClient(sock_path, spawn_token=token)

                # Missing or wrong spawn token rejected on Health/Check and hooks.
                st, _, _ = client.call(GRPC_HEALTH_SERVICE, "Check", encode_health_check_request(), spawn_token="")
                self.assertEqual(st, GRPC_UNAUTHENTICATED)
                st, _, _ = client.call(GRPC_HEALTH_SERVICE, "Check", encode_health_check_request(), spawn_token="wrong")
                self.assertEqual(st, GRPC_UNAUTHENTICATED)

                # Health is NOT_SERVING before activate(), SERVING after.
                st, payload, _ = client.call(GRPC_HEALTH_SERVICE, "Check", encode_health_check_request(PLUGIN_HOOKS_SERVICE))
                self.assertEqual(st, GRPC_OK)
                self.assertEqual(decode_health_check_response(payload), HEALTH_NOT_SERVING)

                srv.activate()
                st, payload, _ = client.call(GRPC_HEALTH_SERVICE, "Check", encode_health_check_request(PLUGIN_HOOKS_SERVICE))
                self.assertEqual(st, GRPC_OK)
                self.assertEqual(decode_health_check_response(payload), HEALTH_SERVING)

                # GetImplemented lists registered hooks.
                st, payload, _ = client.call(PLUGIN_HOOKS_SERVICE, "GetImplemented")
                self.assertEqual(st, GRPC_OK)
                hooks = decode_implemented_response(payload)
                self.assertIn("MessageWillBePosted", hooks)
                self.assertIn("OnDeactivate", hooks)

                # Typed MessageWillBePosted protobuf round-trip.
                req_proto = encode_message_hook_request(post_id="p1", channel_id="c1", message="hello")
                st, payload, _ = client.call(PLUGIN_HOOKS_SERVICE, "MessageWillBePosted", req_proto)
                self.assertEqual(st, GRPC_OK)
                self.assertEqual(decode_message_hook_response(payload)["modified_message"], "[py] hello")

                # InvokeRawHook success + error.
                st, payload, _ = client.call(
                    PLUGIN_HOOKS_SERVICE,
                    "InvokeRawHook",
                    encode_raw_hook_request("CustomHook", b"ping"),
                )
                self.assertEqual(st, GRPC_OK)
                self.assertEqual(decode_raw_hook_response(payload), b"py:CustomHook:ping")

                st, _, msg = client.call(
                    PLUGIN_HOOKS_SERVICE,
                    "InvokeRawHook",
                    encode_raw_hook_request("fail", b"bad"),
                )
                self.assertEqual(st, GRPC_INTERNAL)
                self.assertIn("synthetic handler failure", msg)

                # Unknown method -> UNIMPLEMENTED.
                st, _, _ = client.call(PLUGIN_HOOKS_SERVICE, "NoSuchRPC")
                self.assertEqual(st, GRPC_UNIMPLEMENTED)

                # Explicit OnDeactivate invokes callback.
                st, _, _ = client.call(PLUGIN_HOOKS_SERVICE, "OnDeactivate")
                self.assertEqual(st, GRPC_OK)
                self.assertTrue(deactivated)
            finally:
                srv.drain()

    @unittest.skipUnless(sys.platform == "linux", "SO_PEERCRED is Linux-only")
    def test_so_peercred_rejects_mismatched_pid(self) -> None:
        with tempfile.TemporaryDirectory(prefix="mm-py-cred-") as tmpdir:
            sock_path = socket_path_for_plugin_spawn(tmpdir, "py-cred", "aabbccdd")
            srv = PluginV2Server(lambda m, p: p, expected_peer_pid=os.getpid() + 100000)
            srv.serve_uds(sock_path)
            try:
                client = _UnixGRPCClient(sock_path)
                with self.assertRaises(Exception):
                    client.call(GRPC_HEALTH_SERVICE, "Check", encode_health_check_request())
                self.assertGreaterEqual(srv.peer_cred_rejected_count, 1)
            finally:
                srv.drain()

    def test_drain_waits_for_in_flight_hook_without_deactivating(self) -> None:
        started = threading.Event()
        finished = threading.Event()
        deactivated = False

        def _handler(method: str, payload: bytes) -> bytes:
            started.set()
            time.sleep(0.15)
            finished.set()
            return f"done:{method}:{payload.decode('utf-8')}".encode("utf-8")

        def _on_deactivate() -> None:
            nonlocal deactivated
            deactivated = True

        with tempfile.TemporaryDirectory(prefix="mm-py-drain-") as tmpdir:
            sock_path = socket_path_for_plugin_spawn(tmpdir, "py-drain", "55667788")
            srv = PluginV2Server(_handler, on_deactivate=_on_deactivate)
            srv.serve_uds(sock_path)
            srv.activate()

            client = _UnixGRPCClient(sock_path)

            def _call() -> tuple[int, bytes, str]:
                return client.call(
                    PLUGIN_HOOKS_SERVICE,
                    "InvokeRawHook",
                    encode_raw_hook_request("SlowHook", b"inflight"),
                )

            released = False

            def _release() -> None:
                nonlocal released
                released = True

            with concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
                fut = pool.submit(_call)
                self.assertTrue(started.wait(timeout=2.0), "handler did not start in time")
                srv.drain(on_release_leases=_release)
                self.assertTrue(released)
                self.assertTrue(finished.is_set(), "drain returned before in-flight hook finished")
                self.assertFalse(deactivated, "drain must NOT invoke OnDeactivate")
                self.assertEqual(srv.health_status(), HEALTH_NOT_SERVING)
                st, payload, _ = fut.result(timeout=2.0)
                self.assertEqual(st, GRPC_OK)
                self.assertEqual(decode_raw_hook_response(payload), b"done:SlowHook:inflight")


if __name__ == "__main__":
    unittest.main()
