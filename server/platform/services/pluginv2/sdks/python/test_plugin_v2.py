# Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
# See LICENSE.txt for license information.

import concurrent.futures
import http.client
import os
import socket
import stat
import tempfile
import threading
import time
import unittest

from plugin_v2 import (
    MAX_UDS_SOCKET_PATH_BYTES,
    PluginV2Server,
    permissions_sha256,
    socket_path_for_plugin,
)

# Golden vector verified identical to Go's contract.ManifestPermissions.PermissionsSHA256.
GOLDEN_WEAVE_SHA256 = "fc204922f5dcfe530ba300b24ce02977ca0baf3dbf86bf40a838f48a44773614"


class _UnixHTTPConnection(http.client.HTTPConnection):
    def __init__(self, socket_path: str) -> None:
        super().__init__("localhost")
        self._socket_path = socket_path

    def connect(self) -> None:
        sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        sock.connect(self._socket_path)
        self.sock = sock


class TestPythonReferenceSDK(unittest.TestCase):
    def test_permissions_sha256_and_socket_path(self) -> None:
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

    def test_uds_roundtrip_and_handler_error(self) -> None:
        def _handler(method: str, payload: bytes) -> bytes:
            if method == "fail":
                raise RuntimeError("synthetic handler failure")
            return f"py:{method}:{payload.decode('utf-8')}".encode("utf-8")

        with tempfile.TemporaryDirectory(prefix="mm-py-sdk-") as tmpdir:
            sock_path = socket_path_for_plugin(tmpdir, "py-demo")
            srv = PluginV2Server(_handler)
            srv.serve_uds(sock_path)
            try:
                self.assertEqual(stat.S_IMODE(os.stat(sock_path).st_mode), 0o600)

                conn = _UnixHTTPConnection(sock_path)
                try:
                    conn.request("POST", "/v2/hook/MessageWillBePosted", body=b"ping")
                    resp = conn.getresponse()
                    self.assertEqual(resp.status, 200)
                    self.assertEqual(resp.read(), b"py:MessageWillBePosted:ping")

                    conn.request("POST", "/v2/hook/fail", body=b"bad")
                    r_err = conn.getresponse()
                    self.assertEqual(r_err.status, 500)
                    self.assertIn(b"synthetic handler failure", r_err.read())
                finally:
                    conn.close()
            finally:
                srv.drain()

    def test_drain_waits_for_in_flight_hook(self) -> None:
        started = threading.Event()
        finished = threading.Event()

        def _handler(method: str, payload: bytes) -> bytes:
            started.set()
            time.sleep(0.15)
            finished.set()
            return f"done:{method}:{payload.decode('utf-8')}".encode("utf-8")

        with tempfile.TemporaryDirectory(prefix="mm-py-drain-") as tmpdir:
            sock_path = socket_path_for_plugin(tmpdir, "py-drain")
            srv = PluginV2Server(_handler)
            srv.serve_uds(sock_path)

            def _call() -> tuple[int, bytes]:
                conn = _UnixHTTPConnection(sock_path)
                try:
                    conn.request("POST", "/v2/hook/SlowHook", body=b"inflight")
                    resp = conn.getresponse()
                    return resp.status, resp.read()
                finally:
                    conn.close()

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
                status, body = fut.result(timeout=2.0)
                self.assertEqual(status, 200)
                self.assertEqual(body, b"done:SlowHook:inflight")


if __name__ == "__main__":
    unittest.main()
