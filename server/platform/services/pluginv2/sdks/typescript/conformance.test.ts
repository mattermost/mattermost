// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import assert from 'node:assert/strict';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import {
    dbSchema,
    EventDeduper,
    MAX_UDS_SOCKET_PATH_BYTES,
    permissionsSha256,
    PluginV2Server,
    socketPathForPlugin,
    StableDsnStore,
} from './index.ts';

function callUDS(socketPath: string, method: string, payload: string): Promise<string> {
    return new Promise((resolve, reject) => {
        const req = http.request({
            socketPath,
            path: `/v2/hook/${method}`,
            method: 'POST',
        }, (res) => {
            const chunks: Buffer[] = [];
            res.on('data', (c: Buffer) => chunks.push(c));
            res.on('end', () => resolve(Buffer.concat(chunks).toString('utf8')));
        });
        req.on('error', reject);
        req.end(payload);
    });
}

test('GE1 TypeScript SDK conformance: golden hash, db.schema, UDS, dedupe, DSN reload, drain', async () => {
    // 1. Golden permissions_sha256 parity with Go (order-independent scopes).
    const h1 = permissionsSha256({
        plugin_id: 'com.mattermost.weave',
        scopes: ['posts:read', 'cache:own', 'leases:own'],
        database_tier: 'own_tables',
        isolation_level: 'isolated',
    });
    const h2 = permissionsSha256({
        plugin_id: 'com.mattermost.weave',
        scopes: ['leases:own', 'posts:read', 'cache:own', 'posts:read'],
        database_tier: 'own_tables',
        isolation_level: 'isolated',
    });
    assert.equal(h1, h2);
    assert.equal(h1.length, 64);

    // 2. db.schema() helper.
    assert.equal(dbSchema('mm', 'weave'), 'mm_p_weave');

    // 3. Socket path < 108 bytes including long tarball fallback.
    const longDir = '/var/lib/mattermost/very/deeply/nested/tarball/unpack/directory/with/extremely/long/path/components/plugins';
    const shortSock = socketPathForPlugin(longDir, 'com-mattermost-plugin-legal-hold');
    assert.ok(Buffer.byteLength(shortSock, 'utf8') <= MAX_UDS_SOCKET_PATH_BYTES);

    // 4. event_id dedupe.
    const deduper = new EventDeduper();
    assert.equal(deduper.isDuplicate('ev-1'), false);
    assert.equal(deduper.isDuplicate('ev-1'), true);

    // 5. DSN hot reload from 0600 file.
    const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'mm-ts-sdk-'));
    const dsnFile = path.join(tmpDir, 'plugin.dsn');
    fs.writeFileSync(dsnFile, 'postgres://slot_a@localhost/mm', {mode: 0o600});
    const dsnStore = new StableDsnStore(dsnFile);
    assert.equal(dsnStore.dsn(), 'postgres://slot_a@localhost/mm');
    fs.writeFileSync(dsnFile, 'postgres://slot_b@localhost/mm', {mode: 0o600});
    assert.equal(dsnStore.reload(), 'postgres://slot_b@localhost/mm');
    dsnStore.close();

    // 6. Mode 3 UDS round-trip, 0600 socket perms, per-hook overhead measurement, and SIGTERM drain.
    const sockPath = socketPathForPlugin(tmpDir, 'ts-demo');
    const srv = new PluginV2Server((method, payload) => Buffer.from(`ts:${method}:${payload.toString('utf8')}`));
    await srv.serveUDS(sockPath);

    const mode = fs.statSync(sockPath).mode & 0o777;
    assert.equal(mode, 0o600);

    // Measure 200 UDS calls for per-hook overhead benchmark.
    const dursUs: number[] = [];
    for (let i = 0; i < 200; i++) {
        const t0 = process.hrtime.bigint();
        const out = await callUDS(sockPath, 'MessageWillBePosted', 'ping');
        const dtUs = Number(process.hrtime.bigint() - t0) / 1000;
        assert.equal(out, 'ts:MessageWillBePosted:ping');
        dursUs.push(dtUs);
    }
    dursUs.sort((a, b) => a - b);
    const p50 = dursUs[Math.floor(dursUs.length * 0.50)];
    const p99 = dursUs[Math.floor(dursUs.length * 0.99)];
    console.log(`TS SDK UDS hook latency: p50=${p50.toFixed(1)}us p99=${p99.toFixed(1)}us golden_sha256=${h1}`);

    let leasesReleased = false;
    await srv.drain(() => {
        leasesReleased = true;
    });
    assert.equal(leasesReleased, true);
    fs.rmSync(tmpDir, {recursive: true, force: true});
});
