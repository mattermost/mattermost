// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createStore} from 'redux';
import type {AnyAction} from 'redux';

import type {ClientPluginManifest, PluginManifest} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';
import {getConfig} from 'mattermost-redux/selectors/entities/general';

import {unregisterAdminConsolePlugin} from 'actions/admin_actions';
import {unregisterPluginTranslationsSource} from 'actions/views/root';
import {registerPluginWebSocketEvent, unregisterAllPluginWebSocketEvents, unregisterPluginReconnectHandler} from 'actions/websocket_actions';
import pluginsReducer from 'reducers/plugins';
import store from 'stores/redux_store';

import type PluginRegistry from 'plugins/registry';
import {ActionTypes} from 'utils/constants';

import {logPluginLoadFailure, removeWebappPlugin} from './actions';

import {ensureAuthenticatedPluginsLoaded, loadPlugin, loadPluginsIfNecessary, removePlugin} from './index';

jest.mock('stores/redux_store', () => ({
    getState: jest.fn(() => ({})),
    dispatch: jest.fn(),
}));
jest.mock('mattermost-redux/selectors/entities/general', () => ({
    ...jest.requireActual('mattermost-redux/selectors/entities/general'),
    getConfig: jest.fn(() => ({PluginsEnabled: 'true'})),
    isPerformanceDebuggingEnabled: jest.fn(() => false),
}));
jest.mock('mattermost-redux/store/reducer_registry');
jest.mock('utils/popouts/popout_windows');
jest.mock('actions/admin_actions');
jest.mock('actions/views/root');
jest.mock('actions/websocket_actions');
jest.mock('./actions');

const pluginWindow = window as unknown as {
    registerPlugin: (id: string, plugin: {initialize?: (registry: PluginRegistry) => void | Promise<void>; uninitialize?: () => void; deinitialize?: () => void}) => void;
    plugins: Record<string, unknown>;
};

describe('loadPlugin', () => {
    let manifest: PluginManifest;
    let pluginNumber = 0;

    function getScript() {
        return document.getElementById('plugin_' + manifest.id) as HTMLScriptElement;
    }

    beforeEach(() => {
        // Failed IDs remain disabled for the page lifetime, so each test uses a new plugin.
        manifest = {
            id: `startup-test-${pluginNumber++}`,
            version: '1.0.0',
            webapp: {bundle_path: '/static/plugins/startup-test/main.js'},
        } as PluginManifest;
        jest.useFakeTimers();
        jest.spyOn(console, 'log').mockImplementation(() => {});
        jest.spyOn(console, 'error').mockImplementation(() => {});
    });

    afterEach(() => {
        removePlugin(manifest);
        delete pluginWindow.plugins[manifest.id];
        jest.useRealTimers();
        jest.restoreAllMocks();
    });

    test('resolves when plugins are disabled', async () => {
        jest.mocked(getConfig).mockReturnValueOnce({PluginsEnabled: 'false'});
        await expect(loadPlugin(manifest)).resolves.toBeUndefined();
        expect(getScript()).toBeNull();
    });

    test('waits for asynchronous registration after the script loads', async () => {
        const initialize = jest.fn();
        const result = loadPlugin(manifest);
        getScript().dispatchEvent(new Event('load'));
        jest.advanceTimersByTime(1000);
        pluginWindow.registerPlugin(manifest.id, {initialize});

        await expect(result).resolves.toBeUndefined();
        expect(initialize).toHaveBeenCalledTimes(1);
        expect(jest.getTimerCount()).toBe(0);
    });

    test.each(['error', 'execution', 'timeout'])('keeps a plugin disabled after a %s failure', async (failure) => {
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toThrow(manifest.id);
        const script = getScript();

        if (failure === 'error') {
            script.dispatchEvent(new Event('error'));
        } else if (failure === 'execution') {
            window.dispatchEvent(new ErrorEvent('error', {filename: script.src, error: new Error('ReactCurrentOwner')}));
        } else {
            script.dispatchEvent(new Event('load'));
            jest.advanceTimersByTime(30000);
        }

        await rejected;
        expect(logPluginLoadFailure).toHaveBeenCalledWith(manifest, failure === 'error' ? 'load' : failure, expect.any(Error));
        expect(getScript()).toBeNull();
        expect(jest.getTimerCount()).toBe(0);

        removePlugin(manifest);
        await expect(loadPlugin(manifest)).resolves.toBeUndefined();
        await expect(loadPlugin({...manifest, version: '2.0.0', webapp: {bundle_path: '/static/plugins/startup-test/new.js'}})).resolves.toBeUndefined();
        const initialize = jest.fn();
        pluginWindow.registerPlugin(manifest.id, {initialize});
        expect(initialize).not.toHaveBeenCalled();
        expect(pluginWindow.plugins[manifest.id]).toBeUndefined();
        expect(getScript()).toBeNull();
        expect(jest.getTimerCount()).toBe(0);
        expect(logPluginLoadFailure).toHaveBeenCalledTimes(1);
    });

    test('ignores errors from other scripts', async () => {
        const result = loadPlugin(manifest);
        window.dispatchEvent(new ErrorEvent('error', {filename: 'http://localhost:8065/another.js'}));
        pluginWindow.registerPlugin(manifest.id, {});
        await expect(result).resolves.toBeUndefined();
    });

    test('a superseded load cannot remove the replacement plugin', async () => {
        const first = loadPlugin(manifest);
        const firstScript = getScript();
        const replacement = {...manifest, version: '2.0.0', webapp: {bundle_path: '/static/plugins/startup-test/new.js'}};
        const second = loadPlugin(replacement);
        firstScript.dispatchEvent(new Event('error'));
        await expect(first).resolves.toBeUndefined();

        const initialize = jest.fn();
        pluginWindow.registerPlugin(manifest.id, {initialize});
        await expect(second).resolves.toBeUndefined();
        expect(initialize).toHaveBeenCalledTimes(1);
        expect(getScript()).not.toBeNull();
        expect(logPluginLoadFailure).not.toHaveBeenCalled();
    });

    test('a superseded initializer cannot register handlers after its replacement loads', async () => {
        let resume!: () => void;
        const paused = new Promise<void>((resolve) => {
            resume = resolve;
        });
        const first = loadPlugin(manifest);
        const firstScript = getScript();
        pluginWindow.registerPlugin(manifest.id, {
            initialize: async (registry) => {
                await paused;
                registry.registerWebSocketEventHandler('stale', jest.fn());
            },
        });

        const replacement = {...manifest, version: '2.0.0', webapp: {bundle_path: '/static/plugins/startup-test/new.js'}};
        const second = loadPlugin(replacement);
        expect(firstScript.isConnected).toBe(false);
        pluginWindow.registerPlugin(manifest.id, {
            initialize: (registry) => registry.registerWebSocketEventHandler('current', jest.fn()),
        });
        await second;
        resume();
        await first;

        expect(registerPluginWebSocketEvent).toHaveBeenCalledTimes(1);
        expect(registerPluginWebSocketEvent).toHaveBeenCalledWith(manifest.id, 'current', expect.any(Function));
        expect(document.querySelectorAll(`[id="plugin_${manifest.id}"]`)).toHaveLength(1);
    });

    test('logging dispatch failures cannot leave startup pending', async () => {
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toThrow(manifest.id);
        jest.mocked(store.dispatch).mockImplementationOnce(() => {
            throw new Error('Dispatch failed');
        });
        getScript().dispatchEvent(new Event('error'));
        await rejected;
    });

    test('a queued error cannot remove a successfully initialized plugin', async () => {
        const result = loadPlugin(manifest);
        const script = getScript();
        const onError = script.onerror!;
        pluginWindow.registerPlugin(manifest.id, {});
        await result;
        onError.call(script, new Event('error'));
        expect(getScript()).toBe(script);
        expect(logPluginLoadFailure).not.toHaveBeenCalled();
    });

    test('rejects initialization errors and removes partial registrations', async () => {
        const error = new Error('Plugin initialization failed');
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toMatchObject({cause: error});
        pluginWindow.registerPlugin(manifest.id, {
            initialize: () => {
                throw error;
            },
        });

        await rejected;
        expect(removeWebappPlugin).toHaveBeenCalledWith(manifest);
        expect(logPluginLoadFailure).toHaveBeenCalledWith(manifest, 'initialization', error);
        expect(getScript()).toBeNull();
        expect(pluginWindow.plugins[manifest.id]).toBeUndefined();
        await expect(loadPlugin(manifest)).resolves.toBeUndefined();
        expect(getScript()).toBeNull();
    });

    test('catches asynchronous initialization failures', async () => {
        const error = new Error('Async initialization failed');
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toMatchObject({cause: error});
        pluginWindow.registerPlugin(manifest.id, {initialize: async () => {
            throw error;
        }});
        await rejected;
        expect(logPluginLoadFailure).toHaveBeenCalledWith(manifest, 'initialization', error);
        await expect(loadPlugin(manifest)).resolves.toBeUndefined();
        expect(getScript()).toBeNull();
    });

    test('a timed-out initializer cannot register components or handlers', async () => {
        const pluginStore = createStore(pluginsReducer);
        jest.mocked(store.dispatch).mockImplementation((action: any) => {
            if (action?.type) {
                return pluginStore.dispatch(action);
            }
            return undefined;
        });
        let resume!: () => void;
        const paused = new Promise<void>((resolve) => {
            resume = resolve;
        });
        let initialization!: Promise<void>;
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toThrow('Timed out');
        pluginWindow.registerPlugin(manifest.id, {
            initialize: (registry) => {
                const registerComponent = registry.registerRootComponent;
                initialization = paused.then(() => {
                    registry.registerWebSocketEventHandler('late', jest.fn());
                    registerComponent(() => null);
                });
                return initialization;
            },
        });

        jest.advanceTimersByTime(30000);
        await rejected;
        expect(getScript()).toBeNull();
        expect(pluginWindow.plugins[manifest.id]).toBeUndefined();

        resume();
        await expect(initialization).resolves.toBeUndefined();

        expect(pluginStore.getState().components.Root).toEqual([]);
        expect(registerPluginWebSocketEvent).not.toHaveBeenCalled();
        expect(getScript()).toBeNull();
    });

    test('a callback outside the initialization promise is harmless after timeout', async () => {
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toThrow('Timed out');
        const callback = jest.fn();
        pluginWindow.registerPlugin(manifest.id, {
            initialize: (registry) => {
                const registerComponent = registry.registerRootComponent;
                setTimeout(() => {
                    callback(registerComponent(() => null));
                    registry.registerWebSocketEventHandler('late', jest.fn());
                }, 31000);
                return new Promise(() => {});
            },
        });
        jest.advanceTimersByTime(30000);
        await rejected;
        jest.mocked(store.dispatch).mockClear();

        expect(() => jest.advanceTimersByTime(1000)).not.toThrow();
        expect(callback).toHaveBeenCalledWith(expect.any(String));
        expect(store.dispatch).not.toHaveBeenCalled();
        expect(registerPluginWebSocketEvent).not.toHaveBeenCalled();
    });

    test.each(['uninitialize', 'deinitialize'] as const)('cleans up host handlers when %s throws after initialization fails', async (cleanupMethod) => {
        const error = new Error('Initialization failed');
        const result = loadPlugin(manifest);
        const rejected = expect(result).rejects.toMatchObject({cause: error});
        pluginWindow.registerPlugin(manifest.id, {
            initialize: (registry) => {
                registry.registerWebSocketEventHandler('test', jest.fn());
                throw error;
            },
            [cleanupMethod]: () => {
                throw new Error('Cleanup failed');
            },
        });
        await rejected;

        expect(unregisterAllPluginWebSocketEvents).toHaveBeenCalledWith(manifest.id);
        expect(unregisterPluginReconnectHandler).toHaveBeenCalledWith(manifest.id);
        expect(unregisterAdminConsolePlugin).toHaveBeenCalledWith(manifest.id);
        expect(unregisterPluginTranslationsSource).toHaveBeenCalledWith(manifest.id);
        expect(getScript()).toBeNull();
        expect(pluginWindow.plugins[manifest.id]).toBeUndefined();
    });

    test('a successful plugin can use its registry after initialization and during unload', async () => {
        let registry!: PluginRegistry;
        const result = loadPlugin(manifest);
        const uninitialize = jest.fn(() => registry.unregisterReconnectHandler());
        pluginWindow.registerPlugin(manifest.id, {
            initialize: (pluginRegistry) => {
                registry = pluginRegistry;
            },
            uninitialize,
        });
        await result;

        registry.registerWebSocketEventHandler('later', jest.fn());
        expect(registerPluginWebSocketEvent).toHaveBeenCalledWith(manifest.id, 'later', expect.any(Function));
        expect(() => removePlugin(manifest)).not.toThrow();
        expect(uninitialize).toHaveBeenCalledTimes(1);
        expect(unregisterPluginReconnectHandler).toHaveBeenCalledTimes(2);

        jest.mocked(registerPluginWebSocketEvent).mockClear();
        registry.registerWebSocketEventHandler('after unload', jest.fn());
        expect(registerPluginWebSocketEvent).not.toHaveBeenCalled();
    });
});

describe('plugin synchronization', () => {
    let state: {entities: {users: {currentUserId: string}}; plugins: {plugins: Record<string, PluginManifest>}};

    function setCurrentUserId(currentUserId: string) {
        state = {...state, entities: {users: {currentUserId}}};
    }

    beforeEach(() => {
        state = {entities: {users: {currentUserId: ''}}, plugins: {plugins: {}}};
        jest.mocked(store.getState).mockImplementation(() => state as any);
        jest.mocked(store.dispatch).mockImplementation((action: any) => {
            if (typeof action === 'function') {
                return action(store.dispatch, store.getState);
            }
            if (action?.type === ActionTypes.RECEIVED_WEBAPP_PLUGINS) {
                const plugins = Object.fromEntries((action.data as PluginManifest[]).map((m) => [m.id, m]));
                state = {...state, plugins: {plugins}};
            }
            return action;
        });
        jest.spyOn(console, 'log').mockImplementation(() => {});
        jest.spyOn(console, 'error').mockImplementation(() => {});
    });

    afterEach(() => {
        jest.restoreAllMocks();
        jest.mocked(store.getState).mockImplementation(() => ({}) as any);
        jest.mocked(store.dispatch).mockReset();
    });

    test('loadPluginsIfNecessary waits for newly listed plugins to finish loading', async () => {
        const manifest = {
            id: 'sync-test-plugin',
            version: '1.0.0',
            webapp: {bundle_path: '/static/plugins/sync-test-plugin/main.js'},
        } as PluginManifest;
        jest.spyOn(Client4, 'getWebappPlugins').mockResolvedValue([manifest as ClientPluginManifest]);

        let resolved = false;
        const result = loadPluginsIfNecessary().then(() => {
            resolved = true;
        });

        await new Promise((resolve) => setTimeout(resolve, 0));
        expect(document.getElementById('plugin_' + manifest.id)).not.toBeNull();
        expect(resolved).toBe(false);

        const initialize = jest.fn();
        pluginWindow.registerPlugin(manifest.id, {initialize});
        await result;

        expect(initialize).toHaveBeenCalledTimes(1);

        removePlugin(manifest);
        delete pluginWindow.plugins[manifest.id];
    });

    test('ensureAuthenticatedPluginsLoaded only re-synchronizes when the list was fetched for another session', async () => {
        const getWebappPlugins = jest.spyOn(Client4, 'getWebappPlugins').mockResolvedValue([]);

        // Fetched while logged out, as on the login page.
        await loadPluginsIfNecessary();
        expect(getWebappPlugins).toHaveBeenCalledTimes(1);

        await ensureAuthenticatedPluginsLoaded();
        expect(getWebappPlugins).toHaveBeenCalledTimes(1);

        setCurrentUserId('user1');
        await ensureAuthenticatedPluginsLoaded();
        expect(getWebappPlugins).toHaveBeenCalledTimes(2);

        await ensureAuthenticatedPluginsLoaded();
        expect(getWebappPlugins).toHaveBeenCalledTimes(2);

        setCurrentUserId('user2');
        await ensureAuthenticatedPluginsLoaded();
        expect(getWebappPlugins).toHaveBeenCalledTimes(3);
    });

    test('ensureAuthenticatedPluginsLoaded re-synchronizes after a failed fetch for the same session', async () => {
        const getWebappPlugins = jest.spyOn(Client4, 'getWebappPlugins').
            mockRejectedValueOnce(new Error('network error')).
            mockResolvedValue([]);

        // The fetch made right after login fails.
        setCurrentUserId('user3');
        await loadPluginsIfNecessary();
        expect(getWebappPlugins).toHaveBeenCalledTimes(1);

        await ensureAuthenticatedPluginsLoaded();
        expect(getWebappPlugins).toHaveBeenCalledTimes(2);

        await ensureAuthenticatedPluginsLoaded();
        expect(getWebappPlugins).toHaveBeenCalledTimes(2);
    });

    describe('load status tracking', () => {
        const loadStatusActions = () => jest.mocked(store.dispatch).mock.calls.
            map(([action]) => action as unknown as {type: string; data?: {syncedUserId?: string; syncFailed?: boolean}}).
            filter((action) => action?.type === ActionTypes.PLUGIN_LOADS_STARTED || action?.type === ActionTypes.PLUGIN_LOADS_FINISHED);

        const reducedLoadStatus = () => loadStatusActions().reduce<{inFlight: number; syncedUserId?: string; syncFailed?: boolean}>(
            (loadStatus, action) => pluginsReducer({loadStatus} as Parameters<typeof pluginsReducer>[0], action as AnyAction).loadStatus,
            {inFlight: 0},
        );

        afterEach(() => {
            jest.mocked(getConfig).mockImplementation(() => ({PluginsEnabled: 'true'}) as any);
        });

        test('loadPluginsIfNecessary brackets the synchronization and records the session user', async () => {
            jest.spyOn(Client4, 'getWebappPlugins').mockResolvedValue([]);
            setCurrentUserId('user1');

            await loadPluginsIfNecessary();

            expect(loadStatusActions()).toEqual([
                {type: ActionTypes.PLUGIN_LOADS_STARTED},
                {type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId: 'user1'}},
            ]);
        });

        test('records the logged out session as an empty user id', async () => {
            jest.spyOn(Client4, 'getWebappPlugins').mockResolvedValue([]);

            await loadPluginsIfNecessary();

            expect(loadStatusActions().at(-1)).toEqual({type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId: ''}});
        });

        test('finishes and flags the synchronization as failed when the plugin list cannot be fetched', async () => {
            jest.spyOn(Client4, 'getWebappPlugins').mockRejectedValue(new Error('network error'));
            setCurrentUserId('user1');

            await loadPluginsIfNecessary();

            expect(loadStatusActions()).toEqual([
                {type: ActionTypes.PLUGIN_LOADS_STARTED},
                {type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId: 'user1', syncFailed: true}},
            ]);
        });

        test('a failed fetch leaves the reducer load status flagged as failed until a later fetch succeeds', async () => {
            jest.spyOn(Client4, 'getWebappPlugins').
                mockRejectedValueOnce(new Error('network error')).
                mockResolvedValue([]);
            setCurrentUserId('user1');

            await loadPluginsIfNecessary();

            expect(reducedLoadStatus()).toEqual({inFlight: 0, syncedUserId: 'user1', syncFailed: true});

            await loadPluginsIfNecessary();

            const loadStatus = reducedLoadStatus();
            expect(loadStatus.inFlight).toBe(0);
            expect(loadStatus.syncedUserId).toBe('user1');
            expect(loadStatus.syncFailed).toBeFalsy();
        });

        test('a successful empty plugin list records the synchronized user in the reducer load status', async () => {
            jest.spyOn(Client4, 'getWebappPlugins').mockResolvedValue([]);
            setCurrentUserId('user1');

            await loadPluginsIfNecessary();

            const loadStatus = reducedLoadStatus();
            expect(loadStatus).toEqual({inFlight: 0, syncedUserId: 'user1'});
        });

        test('does not record a session when plugins are disabled and none were fetched before', async () => {
            jest.mocked(getConfig).mockImplementation(() => ({PluginsEnabled: 'false'}) as any);

            await loadPluginsIfNecessary();

            expect(loadStatusActions()).toEqual([
                {type: ActionTypes.PLUGIN_LOADS_STARTED},
                {type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId: undefined}},
            ]);
        });

        test('records the session when plugins became disabled after an earlier synchronization', async () => {
            state = {...state, plugins: {...state.plugins, loadStatus: {inFlight: 0, syncedUserId: ''}}} as typeof state;
            jest.mocked(getConfig).mockImplementation(() => ({PluginsEnabled: 'false'}) as any);
            setCurrentUserId('user1');

            await loadPluginsIfNecessary();

            expect(loadStatusActions().at(-1)).toEqual({type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId: 'user1'}});
        });

        test('loadPlugin marks the load in progress without recording a session', async () => {
            jest.mocked(getConfig).mockImplementation(() => ({PluginsEnabled: 'false'}) as any);

            await loadPlugin({id: 'status-test', version: '1.0.0', webapp: {bundle_path: '/x.js'}} as PluginManifest);

            expect(loadStatusActions()).toEqual([
                {type: ActionTypes.PLUGIN_LOADS_STARTED},
                {type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId: undefined}},
            ]);
        });
    });
});
