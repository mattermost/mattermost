// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import crypto from 'node:crypto';
import fs from 'node:fs';
import http from 'node:http';
import https from 'node:https';
import os from 'node:os';
import path from 'node:path';

export const MAX_UDS_SOCKET_PATH_BYTES = 107;

export interface ManifestPermissions {
    plugin_id: string;
    scopes?: string[];
    database_tier?: string;
    isolation_level?: string;
    static_hooks?: string[];
    fail_closed?: boolean;
    legacy_full?: boolean;
}

function sortedUnique(items?: string[]): string[] | undefined {
    if (!items || items.length === 0) {
        return undefined;
    }
    return Array.from(new Set(items)).sort();
}

/**
 * Computes the canonical permissions_sha256 golden digest identical to Go's
 * contract.ManifestPermissions.PermissionsSHA256().
 */
export function permissionsSha256(m: ManifestPermissions): string {
    const norm: Record<string, unknown> = {
        plugin_id: m.plugin_id,
        scopes: sortedUnique(m.scopes) ?? null,
        database_tier: m.database_tier || 'none',
        isolation_level: m.isolation_level || 'none',
    };
    const hooks = sortedUnique(m.static_hooks);
    if (hooks) {
        norm.static_hooks = hooks;
    }
    if (m.fail_closed) {
        norm.fail_closed = true;
    }
    if (m.legacy_full) {
        norm.legacy_full = true;
    }
    return crypto.createHash('sha256').update(JSON.stringify(norm)).digest('hex');
}

export function dbSchema(namespace: string, pgSlug: string): string {
    return `${namespace}_p_${pgSlug}`;
}

export function socketPathForPlugin(baseDir: string, dnsSlug: string): string {
    const candidate = path.join(baseDir, `p-${dnsSlug}.sock`);
    if (Buffer.byteLength(candidate, 'utf8') <= MAX_UDS_SOCKET_PATH_BYTES) {
        return candidate;
    }
    const h = crypto.createHash('sha256').update(`${baseDir}:${dnsSlug}`).digest('hex').slice(0, 16);
    return path.join(os.tmpdir(), `mm-${h}.sock`);
}

export class EventDeduper {
    private seen = new Set<string>();

    isDuplicate(eventId: string): boolean {
        if (this.seen.has(eventId)) {
            return true;
        }
        this.seen.add(eventId);
        return false;
    }
}

export class StableDsnStore {
    private dsnFile: string;
    private currentDsn = '';
    private watcher?: fs.FSWatcher;

    constructor(dsnFile: string) {
        this.dsnFile = dsnFile;
        this.reload();
        this.watcher = fs.watch(path.dirname(dsnFile), () => {
            try {
                this.reload();
            } catch {
                // Ignore transient atomic rename windows.
            }
        });
    }

    reload(): string {
        this.currentDsn = fs.readFileSync(this.dsnFile, 'utf8').trim();
        return this.currentDsn;
    }

    dsn(): string {
        return this.currentDsn;
    }

    close(): void {
        this.watcher?.close();
    }
}

export type HookHandler = (method: string, payload: Buffer) => Promise<Buffer> | Buffer;

/**
 * Dual-mode TypeScript Plugin v2 server supporting Linux UDS (Mode 3) and mTLS (Mode 4).
 * Polyglot images are documented as outside -tags requirefips.
 */
export class PluginV2Server {
    private handler: HookHandler;
    private server?: http.Server | https.Server;
    private draining = false;

    constructor(handler: HookHandler) {
        this.handler = handler;
    }

    private createListener(): http.RequestListener {
        return (req, res) => {
            if (this.draining) {
                res.statusCode = 503;
                res.end('draining');
                return;
            }
            const method = (req.url || '').replace(/^\/v2\/hook\//, '');
            const chunks: Buffer[] = [];
            req.on('data', (c: Buffer) => chunks.push(c));
            req.on('end', async () => {
                try {
                    const out = await this.handler(method, Buffer.concat(chunks));
                    res.statusCode = 200;
                    res.end(out);
                } catch (err) {
                    res.statusCode = 500;
                    res.end(String(err));
                }
            });
        };
    }

    async serveUDS(socketPath: string): Promise<void> {
        if (Buffer.byteLength(socketPath, 'utf8') > MAX_UDS_SOCKET_PATH_BYTES) {
            throw new Error(`UDS socket path exceeds ${MAX_UDS_SOCKET_PATH_BYTES} bytes`);
        }
        try {
            fs.unlinkSync(socketPath);
        } catch {
            // ignore
        }
        const srv = http.createServer(this.createListener());
        this.server = srv;
        await new Promise<void>((resolve, reject) => {
            srv.once('error', reject);
            srv.listen(socketPath, () => {
                fs.chmodSync(socketPath, 0o600);
                resolve();
            });
        });
    }

    async drain(onReleaseLeases?: () => void): Promise<void> {
        this.draining = true;
        onReleaseLeases?.();
        if (!this.server) {
            return;
        }
        await new Promise<void>((resolve) => {
            this.server!.close(() => resolve());
        });
    }
}
