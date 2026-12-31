// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {hostServerHost} from '../host';
import {forkMockServer, mockServerPath, type MockServer} from '../launcher';

import {test} from '@/test_fixture';

/**
 * Starts a server that serves files from ./asset. When run from the monorepo, this will serve files from
 * e2e-tests/asset.
 *
 * The server will be started automatically by beforeAll and then cleaned up by afterAll.
 *
 * @returns A promise that resolves to the URL of the file server
 */
export function setupFileServer(): Promise<string> {
    return new Promise((resolve, reject) => {
        let server: MockServer | undefined;

        test.beforeAll(async () => {
            try {
                server = await forkMockServer('mock file server', mockServerPath('file_server', 'server.js'), {
                    ASSET_DIR: path.join(process.cwd(), 'asset'),
                });
                resolve(`http://${hostServerHost()}:${server.port}`);
            } catch (err) {
                reject(err);
            }
        });

        test.afterAll(() => {
            server?.stop();
        });
    });
}
