// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fork} from 'node:child_process';
import path from 'node:path';

import {duration} from '@/util';

export type MockServer = {
    /** The port the server listens on. */
    port: number;
    /** Stops the server. */
    stop: () => void;
};

/**
 * Path of a mock server script. Resolved from this module, not the caller's working directory, so it keeps working
 * once the package is installed from npm: the scripts are copied next to the compiled output in `dist`. `__dirname`
 * rather than `import.meta.url` for the reason given in containers/paths.ts.
 */
export function mockServerPath(...segments: string[]): string {
    return path.join(__dirname, ...segments);
}

/**
 * Starts a mock server script as a child process of the test process and resolves once it reports the port it listens
 * on. The script reads `PORT` (0 picks a free one) and, when forked with an IPC channel, posts a
 * `{type: 'listening', port}` message once it is ready. Every mock server in this folder starts this way.
 */
export async function forkMockServer(name: string, script: string, env: NodeJS.ProcessEnv = {}): Promise<MockServer> {
    const child = fork(script, [name], {
        env: {...process.env, PORT: '0', ...env},
        stdio: ['ignore', 'inherit', 'inherit', 'ipc'],
    });

    const port = await new Promise<number>((resolve, reject) => {
        const timeout = setTimeout(
            () => reject(new Error(`Timed out waiting for the ${name} to start`)),
            duration.ten_sec,
        );
        child.once('message', (message: {type?: string; port?: number}) => {
            if (message?.type === 'listening' && message.port) {
                clearTimeout(timeout);
                resolve(message.port);
            }
        });
        child.once('error', (err) => {
            clearTimeout(timeout);
            reject(err);
        });
        child.once('exit', (code) => {
            clearTimeout(timeout);
            reject(new Error(`The ${name} exited with code ${code} before it started`));
        });
    }).catch((err) => {
        child.kill();
        throw err;
    });

    return {port, stop: () => child.kill()};
}
