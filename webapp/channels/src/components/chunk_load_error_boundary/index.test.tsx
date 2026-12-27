// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {makeAsyncComponent} from 'components/async_load';
import InitialLoadingScreen from 'components/initial_loading_screen';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {reloadPage} from 'utils/browser_utils';
import {claimAutoReload} from 'utils/chunk_load';
import type {ChunkLoadError} from 'utils/chunk_load';

import ChunkLoadErrorScreen from './chunk_load_error_screen';
import PlainChunkLoadErrorScreen from './plain_chunk_load_error_screen';

import ChunkLoadErrorBoundary from '.';

jest.mock('utils/browser_utils', () => ({
    reloadPage: jest.fn(),
}));

jest.mock('components/initial_loading_screen', () => ({
    __esModule: true,
    default: {hide: jest.fn()},
}));

Client4.setUrl('http://localhost:8065');

const PAGE_VERSION_ID = '12.2.0.1000.0123456789abcdef.true';
const chunkUrl = 'http://localhost:8065/static/123.abcdef.js';
const errorTitle = "The app couldn't finish loading";

function makeChunkLoadError(): ChunkLoadError {
    const error: ChunkLoadError = new Error(`Loading chunk 123 failed.\n(error: ${chunkUrl})`);
    error.name = 'ChunkLoadError';
    error.request = chunkUrl;
    return error;
}

function mockServerVersion(versionId: string) {
    nock(Client4.getBaseRoute()).
        get('/system/ping').
        query(true).
        reply(200, {status: 'OK'}, {'X-Version-Id': versionId});
}

let loggedAt = 0;

// The error is logged right before the automatic reload is scheduled, so loggedAt is when the reload delay starts.
function captureLoggedMessages() {
    const messages: string[] = [];
    jest.spyOn(Client4, 'logClientError').mockImplementation((message) => {
        messages.push(message);
        loggedAt = Date.now();
        return Promise.resolve({message});
    });
    return messages;
}

function captureReloadTime() {
    const reload = {at: 0};
    jest.mocked(reloadPage).mockImplementationOnce(() => {
        reload.at = Date.now();
    });
    return reload;
}

async function advanceTimers(ms: number) {
    await act(() => jest.advanceTimersByTimeAsync(ms));
}

class OuterBoundary extends React.PureComponent<{children: React.ReactNode}, {error?: Error}> {
    state: {error?: Error} = {};

    static getDerivedStateFromError(error: Error) {
        return {error};
    }

    render() {
        return this.state.error ? <p>{`Outer boundary caught: ${this.state.error.message}`}</p> : this.props.children;
    }
}

describe('ChunkLoadErrorBoundary', () => {
    const originalConsoleError = console.error;

    beforeEach(() => {
        console.error = jest.fn();
        jest.useFakeTimers();

        // Retry after 1 second, reload automatically after 5 seconds
        jest.spyOn(Math, 'random').mockReturnValue(0);

        Client4.serverVersion = PAGE_VERSION_ID;
        Client4.setEnableLogging(true);
        sessionStorage.clear();
    });

    afterEach(() => {
        console.error = originalConsoleError;
        jest.useRealTimers();
        jest.restoreAllMocks();
        jest.mocked(reloadPage).mockClear();
        jest.mocked(InitialLoadingScreen.hide).mockClear();
        Client4.serverVersion = '';
        Client4.setEnableLogging(false);
        nock.cleanAll();
    });

    function renderAsyncComponent(load: () => Promise<{default: React.ComponentType}>) {
        const AsyncComponent = makeAsyncComponent('AsyncComponent', load);

        return renderWithContext(
            <OuterBoundary>
                <ChunkLoadErrorBoundary fallback={<ChunkLoadErrorScreen/>}>
                    <AsyncComponent/>
                </ChunkLoadErrorBoundary>
            </OuterBoundary>,
        );
    }

    test('renders the component when its code downloads after one failure', async () => {
        const load = jest.fn().
            mockRejectedValueOnce(makeChunkLoadError()).
            mockResolvedValueOnce({default: () => <p>{'Loaded component'}</p>});

        renderAsyncComponent(load);
        await advanceTimers(1000);

        expect(await screen.findByText('Loaded component')).toBeVisible();
        expect(screen.queryByText(errorTitle)).not.toBeInTheDocument();
        expect(load).toHaveBeenCalledTimes(2);
    });

    test('shows a Reload button that reloads the page when the download keeps failing', async () => {
        mockServerVersion(PAGE_VERSION_ID);
        const messages = captureLoggedMessages();

        renderAsyncComponent(() => Promise.reject(makeChunkLoadError()));
        await advanceTimers(1000);

        expect(await screen.findByRole('heading', {name: errorTitle})).toBeVisible();
        expect(screen.getByRole('alert')).toHaveTextContent('Part of the app failed to download. Reload the page to try again.');
        expect(InitialLoadingScreen.hide).toHaveBeenCalled();

        await waitFor(() => expect(messages).toEqual([`chunk_load_failed url=${chunkUrl} action=reload_button retry=failed`]));

        await advanceTimers(60000);
        expect(reloadPage).not.toHaveBeenCalled();

        await userEvent.setup({advanceTimers: jest.advanceTimersByTime}).click(screen.getByRole('button', {name: 'Reload'}));
        expect(reloadPage).toHaveBeenCalledTimes(1);
    });

    test('shows the plain screen it is given, which needs no translations', async () => {
        mockServerVersion(PAGE_VERSION_ID);
        captureLoggedMessages();
        const AsyncComponent = makeAsyncComponent<object>('AsyncComponent', () => Promise.reject(makeChunkLoadError()));

        renderWithContext(
            <ChunkLoadErrorBoundary fallback={<PlainChunkLoadErrorScreen/>}>
                <AsyncComponent/>
            </ChunkLoadErrorBoundary>,
        );
        await advanceTimers(1000);

        expect(await screen.findByRole('heading', {name: errorTitle})).toBeVisible();
        await userEvent.setup({advanceTimers: jest.advanceTimersByTime}).click(screen.getByRole('button', {name: 'Reload'}));
        expect(reloadPage).toHaveBeenCalledTimes(1);
    });

    test('does not reload automatically when it unmounts before the server version is known', async () => {
        let resolvePing: () => void = () => {};
        jest.spyOn(Client4, 'ping').mockReturnValue(new Promise((resolve) => {
            resolvePing = () => resolve({status: 'OK'} as Awaited<ReturnType<typeof Client4.ping>>);
        }));
        const messages = captureLoggedMessages();

        const {unmount} = renderAsyncComponent(() => Promise.reject(makeChunkLoadError()));
        await advanceTimers(1000);
        expect(await screen.findByRole('heading', {name: errorTitle})).toBeVisible();

        unmount();
        Client4.serverVersion = '12.3.0.1001.0123456789abcdef.true';
        await act(async () => resolvePing());
        await advanceTimers(60000);

        expect(reloadPage).not.toHaveBeenCalled();
        expect(messages).toEqual([]);
        expect(claimAutoReload()).toBe(true);
    });

    test('lets other errors through to the next error boundary', async () => {
        renderAsyncComponent(() => Promise.reject(new TypeError('Cannot read properties of undefined')));

        expect(await screen.findByText('Outer boundary caught: Cannot read properties of undefined')).toBeVisible();
        expect(InitialLoadingScreen.hide).not.toHaveBeenCalled();
        expect(screen.queryByText(errorTitle)).not.toBeInTheDocument();
    });

    test('reloads automatically after a delay when the server was upgraded since the page loaded', async () => {
        mockServerVersion('12.3.0.1001.0123456789abcdef.true');
        const messages = captureLoggedMessages();
        const reload = captureReloadTime();

        renderAsyncComponent(() => Promise.reject(makeChunkLoadError()));
        await advanceTimers(1000);

        expect(await screen.findByRole('heading', {name: errorTitle})).toBeVisible();
        await waitFor(() => expect(messages).toEqual([`chunk_load_failed url=${chunkUrl} action=auto_reload retry=failed`]));
        expect(reloadPage).not.toHaveBeenCalled();

        await advanceTimers(60000);
        expect(reloadPage).toHaveBeenCalledTimes(1);
        expect(reload.at - loggedAt).toBe(5000);
    });

    test('reloads automatically no later than 30 seconds after the failure', async () => {
        jest.spyOn(Math, 'random').mockReturnValue(0.9999);
        mockServerVersion('12.3.0.1001.0123456789abcdef.true');
        const messages = captureLoggedMessages();
        const reload = captureReloadTime();

        renderAsyncComponent(() => Promise.reject(makeChunkLoadError()));
        await advanceTimers(3000);

        expect(await screen.findByRole('heading', {name: errorTitle})).toBeVisible();
        await waitFor(() => expect(messages).toHaveLength(1));

        await advanceTimers(60000);
        expect(reloadPage).toHaveBeenCalledTimes(1);
        expect(reload.at - loggedAt).toBeGreaterThan(29900);
        expect(reload.at - loggedAt).toBeLessThanOrEqual(30000);
    });

    test.each([
        ['the server version cannot be read', () => {
            nock(Client4.getBaseRoute()).
                get('/system/ping').
                query(true).
                reply(502, 'Bad Gateway');
        }],
        ['the version at page load is unknown', () => {
            Client4.serverVersion = '';
            mockServerVersion('12.3.0.1001.0123456789abcdef.true');
        }],
        ['only the config or license changed', () => {
            mockServerVersion('12.2.0.1000.fedcba9876543210.false');
        }],
        ['it already reloaded automatically within 10 minutes', () => {
            claimAutoReload(Date.now() - (9 * 60 * 1000));
            mockServerVersion('12.3.0.1001.0123456789abcdef.true');
        }],
    ])('does not reload automatically when %s', async (_, setup) => {
        setup();
        const messages = captureLoggedMessages();

        renderAsyncComponent(() => Promise.reject(makeChunkLoadError()));
        await advanceTimers(1000);

        await waitFor(() => expect(messages).toEqual([`chunk_load_failed url=${chunkUrl} action=reload_button retry=failed`]));
        await advanceTimers(60000);

        expect(reloadPage).not.toHaveBeenCalled();
        expect(screen.getByRole('button', {name: 'Reload'})).toBeVisible();
    });
});
