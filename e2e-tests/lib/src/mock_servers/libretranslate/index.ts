// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {hostServerHost} from '../host';
import {forkMockServer, mockServerPath, type MockServer} from '../launcher';

import {test} from '@/test_fixture';

/**
 * Starts a mock of the LibreTranslate API (the translation provider of the autotranslation feature) on the host, for
 * a server that runs in a container. Set the result as the provider URL in the server's AutoTranslationSettings.
 *
 * The server will be started automatically by beforeAll and then cleaned up by afterAll.
 *
 * @returns A promise that resolves to the URL the Mattermost server reaches the mock at
 */
export function setupLibreTranslateMockServer(): Promise<string> {
    return new Promise((resolve, reject) => {
        let server: MockServer | undefined;

        test.beforeAll(async () => {
            try {
                server = await forkMockServer('LibreTranslate mock', mockServerPath('libretranslate', 'server.js'));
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
