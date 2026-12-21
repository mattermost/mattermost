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
    EventDeduper,
    MAX_UDS_SOCKET_PATH_BYTES,
    PluginV2Server,
    StableDsnStore,
    db_schema,
    permissions_sha256,
    socket_path_for_plugin,
)

# Exact golden vector verified identical across Go, TypeScript, and Python.
GOLDEN_WEAVE_SHA256 = "fc204922f5dcfe530ba300b24ce02977ca0baf3dbf86bf40a838f48a44773614"


class _UnixHTTPConnection(http.client.HTTPConnection):
    def __init__(self, socket_path: str) -> None:
        super().__init__("localhost")
        self._socket_path = socket_path

    def connect(self) -> None:
        sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        sock.connect(self._socket_path)
        self.sock = sock


class TestPythonSDKConformance(unittest.TestCase):
    def test_ge1_conformance_and_uds_overhead(self) -> None:
        # 1. Golden permissions_sha256 matches Go & TypeScript byte-for-byte.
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

        # 2. db_schema helper & < 108-byte socket path.
        self.assertEqual(db_schema("mm", "weave"), "mm_p_weave")
        long_dir = "/var/lib/mattermost/very/deeply/nested/tarball/unpack/directory/with/extremely/long/path/components/plugins"
        self.assertLessEqual(
            len(socket_path_for_plugin(long_dir, "com-mattermost-plugin-legal-hold").encode("utf-8")),
            MAX_UDS_SOCKET_PATH_BYTES,
        )

        # 3. event_id dedupe.
        deduper = EventDeduper()
        self.assertFalse(deduper.is_duplicate("ev-1"))
        self.assertTrue(deduper.is_duplicate("ev-1"))

        with tempfile.TemporaryDirectory(prefix="mm-py-sdk-") as tmpdir:
            # 4. 0600 DSN hot reload.
            dsn_file = os.path.join(tmpdir, "plugin.dsn")
            with open(dsn_file, "w", encoding="utf-8") as f:
                f.write("postgres://slot_a@localhost/mm")
            os.chmod(dsn_file, 0o600)
            store = StableDsnStore(dsn_file)
            self.assertEqual(store.dsn, "postgres://slot_a@localhost/mm")
            with open(dsn_file, "w", encoding="utf-8") as f:
                f.write("postgres://slot_b@localhost/mm")
            self.assertEqual(store.reload(), "postgres://slot_b@localhost/mm")

            # 5. Mode 3 UDS server, 0600 perms, 200-call latency benchmark, and SIGTERM drain.
            sock_path = socket_path_for_plugin(tmpdir, "py-demo")
            srv = PluginV2Server(lambda method, payload: f"py:{method}:{payload.decode('utf-8')}".encode("utf-8"))
            srv.serve_uds(sock_path)
            self.assertEqual(stat.S_IMODE(os.stat(sock_path).st_mode), 0o600)

            durs_us: list[float] = []
            for _ in range(200):
                t0 = time.perf_counter_ns()
                conn = _UnixHTTPConnection(sock_path)
                conn.request("POST", "/v2/hook/MessageWillBePosted", body=b"ping")
                resp = conn.getresponse()
                body = resp.read()
                conn.close()
                durs_us.append((time.perf_counter_ns() - t0) / 1000.0)
                self.assertEqual(resp.status, 200)
                self.assertEqual(body, b"py:MessageWillBePosted:ping")

            durs_us.sort()
            p50 = durs_us[len(durs_us) // 2]
            p99 = durs_us[int((len(durs_us) - 1) * 0.99)]
            print(f"Python SDK UDS hook latency: p50={p50:.1f}us p99={p99:.1f}us golden_sha256={h1}")

            released = False

            def _release() -> None:
                nonlocal released
                released = True

            srv.drain(on_release_leases=_release)
            self.assertTrue(released)

    def test_concurrent_requests_keepalive_and_handler_exception(self) -> None:
        def _handler(method: str, payload: bytes) -> bytes:
            if method == "fail":
                raise RuntimeError("synthetic handler failure")
            if method == "slow":
                time.sleep(0.03)
            return f"ok:{method}:{payload.decode('utf-8')}".encode("utf-8")

        with tempfile.TemporaryDirectory(prefix="mm-py-conc-") as tmpdir:
            sock_path = socket_path_for_plugin(tmpdir, "py-conc")
            srv = PluginV2Server(_handler)
            srv.serve_uds(sock_path)
            try:
                # 1. 32 concurrent requests each sleeping 30ms must execute concurrently (<< 0.96s serial).
                def _call(idx: int) -> tuple[int, bytes]:
                    conn = _UnixHTTPConnection(sock_path)
                    try:
                        conn.request("POST", "/v2/hook/slow", body=f"req-{idx}".encode("utf-8"))
                        resp = conn.getresponse()
                        return resp.status, resp.read()
                    finally:
                        conn.close()

                t0 = time.perf_counter()
                with concurrent.futures.ThreadPoolExecutor(max_workers=32) as pool:
                    results = list(pool.map(_call, range(32)))
                elapsed = time.perf_counter() - t0
                self.assertLess(elapsed, 0.5, f"expected concurrent execution, took {elapsed:.3f}s")
                for idx, (status, body) in enumerate(results):
                    self.assertEqual(status, 200)
                    self.assertEqual(body, f"ok:slow:req-{idx}".encode("utf-8"))

                # 2. Handler exception returns HTTP 500 without dropping the HTTP/1.1 keep-alive connection.
                conn = _UnixHTTPConnection(sock_path)
                try:
                    conn.request("POST", "/v2/hook/fail", body=b"bad")
                    r1 = conn.getresponse()
                    b1 = r1.read()
                    self.assertEqual(r1.status, 500)
                    self.assertIn(b"synthetic handler failure", b1)

                    # Reuse the exact same keep-alive socket for a subsequent healthy call.
                    conn.request("POST", "/v2/hook/echo", body=b"still-alive")
                    r2 = conn.getresponse()
                    b2 = r2.read()
                    self.assertEqual(r2.status, 200)
                    self.assertEqual(b2, b"ok:echo:still-alive")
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

            with concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
                fut = pool.submit(_call)
                self.assertTrue(started.wait(timeout=2.0), "handler did not start in time")
                srv.drain()
                self.assertTrue(finished.is_set(), "drain returned before in-flight hook finished")
                status, body = fut.result(timeout=2.0)
                self.assertEqual(status, 200)
                self.assertEqual(body, b"done:SlowHook:inflight")


if __name__ == "__main__":
    unittest.main()
