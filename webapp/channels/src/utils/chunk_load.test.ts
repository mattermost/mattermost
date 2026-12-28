// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {Client4} from 'mattermost-redux/client';

import {waitFor} from 'tests/react_testing_utils';

import {
    claimAutoReload,
    fetchServerVersionAndBuild,
    getVersionAndBuild,
    reportChunkLoadError,
    retryChunkLoad,
} from './chunk_load';
import type {ChunkLoadError} from './chunk_load';

Client4.setUrl('http://localhost:8065');

const chunkUrl = 'http://localhost:8065/static/123.abcdef.js';

function makeChunkLoadError(): ChunkLoadError {
    const error: ChunkLoadError = new Error(`Loading chunk 123 failed.\n(error: ${chunkUrl})`);
    error.name = 'ChunkLoadError';
    error.request = chunkUrl;
    return error;
}

function expectLoggedMessage() {
    let message = '';
    const scope = nock(Client4.getBaseRoute()).
        post('/logs', (body) => {
            message = body.message;
            return true;
        }).
        reply(200, {});

    return async () => {
        await waitFor(() => expect(scope.isDone()).toBe(true));
        return message;
    };
}

describe('retryChunkLoad', () => {
    beforeEach(() => {
        jest.useFakeTimers();
        jest.spyOn(Math, 'random').mockReturnValue(0.5);
    });

    afterEach(() => {
        jest.useRealTimers();
        jest.restoreAllMocks();
    });

    test('resolves without waiting when the first download succeeds', async () => {
        const load = jest.fn().mockResolvedValue('module');

        await expect(retryChunkLoad(load)).resolves.toBe('module');
        expect(load).toHaveBeenCalledTimes(1);
    });

    test('retries a failed download once after a delay between 1 and 3 seconds', async () => {
        const load = jest.fn().
            mockRejectedValueOnce(makeChunkLoadError()).
            mockResolvedValueOnce('module');

        const result = retryChunkLoad(load);

        await jest.advanceTimersByTimeAsync(1999);
        expect(load).toHaveBeenCalledTimes(1);

        await jest.advanceTimersByTimeAsync(1);
        await expect(result).resolves.toBe('module');
        expect(load).toHaveBeenCalledTimes(2);
    });

    test('waits no longer than 3 seconds before retrying', async () => {
        jest.spyOn(Math, 'random').mockReturnValue(0.9999);
        const load = jest.fn().
            mockRejectedValueOnce(makeChunkLoadError()).
            mockResolvedValueOnce('module');

        const result = retryChunkLoad(load);

        await jest.advanceTimersByTimeAsync(2990);
        expect(load).toHaveBeenCalledTimes(1);

        await jest.advanceTimersByTimeAsync(10);
        await expect(result).resolves.toBe('module');
    });

    test('gives up after the retry fails', async () => {
        const retryError = makeChunkLoadError();
        const load = jest.fn().
            mockRejectedValueOnce(makeChunkLoadError()).
            mockRejectedValueOnce(retryError).
            mockResolvedValue('module');

        const assertion = expect(retryChunkLoad(load)).rejects.toBe(retryError);
        await jest.advanceTimersByTimeAsync(3000);
        await assertion;

        await jest.advanceTimersByTimeAsync(10000);
        expect(load).toHaveBeenCalledTimes(2);
    });

    test('does not retry errors that are not download failures', async () => {
        const error = new TypeError('module failed to evaluate');
        const load = jest.fn().mockRejectedValue(error);

        await expect(retryChunkLoad(load)).rejects.toBe(error);
        expect(load).toHaveBeenCalledTimes(1);
    });
});

describe('getVersionAndBuild', () => {
    test('keeps the version and build number and drops the config hash and license flag', () => {
        expect(getVersionAndBuild('12.2.0.5678.0123456789abcdef.true')).toBe('12.2.0.5678');
        expect(getVersionAndBuild('12.2.0.5678.fedcba9876543210.false')).toBe('12.2.0.5678');
    });

    test('returns an empty string when the header is missing or malformed', () => {
        expect(getVersionAndBuild('')).toBe('');
        expect(getVersionAndBuild('test-version')).toBe('');
    });
});

describe('fetchServerVersionAndBuild', () => {
    afterEach(() => {
        nock.cleanAll();
    });

    test('reads the version and build number from the ping response', async () => {
        nock(Client4.getBaseRoute()).
            get('/system/ping').
            query(true).
            reply(200, {status: 'OK'}, {'X-Version-Id': '12.3.0.9999.0123456789abcdef.true'});

        await expect(fetchServerVersionAndBuild()).resolves.toBe('12.3.0.9999');
    });

    test('returns an empty string when a proxy answers without the version header', async () => {
        nock(Client4.getBaseRoute()).
            get('/system/ping').
            query(true).
            reply(502, 'Bad Gateway');

        await expect(fetchServerVersionAndBuild()).resolves.toBe('');
    });

    test('returns an empty string when the server cannot be reached', async () => {
        nock(Client4.getBaseRoute()).
            get('/system/ping').
            query(true).
            replyWithError('connection refused');

        await expect(fetchServerVersionAndBuild()).resolves.toBe('');
    });
});

describe('claimAutoReload', () => {
    const now = 1_700_000_000_000;

    beforeEach(() => {
        sessionStorage.clear();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('allows one automatic reload per 10 minutes', () => {
        expect(claimAutoReload(now)).toBe(true);
        expect(claimAutoReload(now + (9 * 60 * 1000))).toBe(false);
        expect(claimAutoReload(now + (10 * 60 * 1000))).toBe(true);
    });

    test('never allows an automatic reload when sessionStorage is unavailable', () => {
        jest.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
            throw new DOMException('The operation is insecure.', 'SecurityError');
        });

        expect(claimAutoReload(now)).toBe(false);
    });

    test('never allows an automatic reload when the timestamp cannot be saved', () => {
        jest.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
            throw new DOMException('Quota exceeded', 'QuotaExceededError');
        });

        expect(claimAutoReload(now)).toBe(false);
    });
});

describe('reportChunkLoadError', () => {
    beforeEach(() => {
        Client4.setEnableLogging(true);
        jest.useFakeTimers();
    });

    afterEach(() => {
        Client4.setEnableLogging(false);
        jest.useRealTimers();
        nock.cleanAll();
    });

    test('reports the failed file, the action taken and that the retry failed', async () => {
        const load = jest.fn().mockRejectedValue(makeChunkLoadError());
        let error: ChunkLoadError | undefined;
        const failed = retryChunkLoad(load).catch((e) => {
            error = e;
        });
        await jest.advanceTimersByTimeAsync(3000);
        await failed;
        jest.useRealTimers();

        const loggedMessage = expectLoggedMessage();
        reportChunkLoadError(error!, true);

        expect(await loggedMessage()).toBe(`chunk_load_failed url=${chunkUrl} action=auto_reload retry=failed`);
    });

    test('sends nothing when client logging is disabled', async () => {
        jest.useRealTimers();
        Client4.setEnableLogging(false);
        const scope = nock(Client4.getBaseRoute()).post('/logs').reply(200, {});

        reportChunkLoadError(makeChunkLoadError(), false);
        await new Promise((resolve) => setTimeout(resolve, 50));

        expect(scope.isDone()).toBe(false);
    });

    test('reports when no retry was attempted', async () => {
        jest.useRealTimers();

        const loggedMessage = expectLoggedMessage();
        reportChunkLoadError(makeChunkLoadError(), false);

        expect(await loggedMessage()).toBe(`chunk_load_failed url=${chunkUrl} action=reload_button retry=not_attempted`);
    });
});
