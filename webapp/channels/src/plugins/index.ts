// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import regeneratorRuntime from 'regenerator-runtime';

import type {PluginManifest, ClientPluginManifest} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';
import {Preferences} from 'mattermost-redux/constants';
import {getConfig, isPerformanceDebuggingEnabled} from 'mattermost-redux/selectors/entities/general';
import {getBool} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {unregisterAdminConsolePlugin} from 'actions/admin_actions';
import {unregisterPluginTranslationsSource} from 'actions/views/root';
import {unregisterAllPluginWebSocketEvents, unregisterPluginReconnectHandler} from 'actions/websocket_actions';
import store from 'stores/redux_store';

import PluginRegistry from 'plugins/registry';
import {ActionTypes} from 'utils/constants';
import {getSiteURL} from 'utils/url';

import type {GlobalState, ActionFuncAsync} from 'types/store';

import {logPluginLoadFailure, removeWebappPlugin} from './actions';

// Including the fullscreen modal css to make it available to the plugins
// (without lazy loading). This should be removed in the future whenever we
// have all plugins migrated to common components that can be reused there.
import 'components/widgets/modals/full_screen_modal.scss';

const PLUGIN_LOAD_TIMEOUT_MS = 30000;

// Removing a script doesn't cancel its asynchronous work. Keep failed plugins
// disabled until reload so delayed registrations cannot reactivate them.
const failedPlugins = new Set<string>();
const pluginRegisteredHandlers = new Map<string, () => void>();

interface Plugin {
    initialize?: (registry: PluginRegistry, store: any) => void | Promise<void>;
    uninitialize?: () => void;

    /**
     * @deprecated Define an uninitialize method instead.
     */
    deinitialize?: () => void;
}

interface WindowWithPlugins extends Window {
    plugins: {
        [key: string]: Plugin;
    };
    registerPlugin: (id: string, plugin: Plugin) => void;
    regeneratorRuntime: typeof regeneratorRuntime;
}

declare let window: WindowWithPlugins;

// Plugins may have been compiled with the regenerator runtime. Ensure this remains available
// as a global export even though the webapp does not depend on same.
window.regeneratorRuntime = regeneratorRuntime;

// plugins records all active web app plugins by id.
window.plugins = {};

// registerPlugin, on the global window object, should be invoked by a plugin's web app bundle as
// it is loaded.
//
// During the beta, plugins manipulated the global window.plugins data structure directly. This
// remains possible, but is officially deprecated and may be removed in a future release.
function registerPlugin(id: string, plugin: Plugin): void {
    if (failedPlugins.has(id)) {
        return;
    }

    const oldPlugin = window.plugins[id];
    if (oldPlugin && oldPlugin.uninitialize) {
        oldPlugin.uninitialize();
    }

    window.plugins[id] = plugin;

    const listener = pluginRegisteredHandlers.get(id);
    if (listener) {
        pluginRegisteredHandlers.delete(id);
        listener();
    } else {
        // eslint-disable-next-line no-console
        console.error('A plugin was registered, but no listener has been registered for it. It won\'t be loaded correctly.');
    }
}
window.registerPlugin = registerPlugin;

function arePluginsEnabled(state: GlobalState): boolean {
    if (getConfig(state).PluginsEnabled !== 'true') {
        return false;
    }

    if (
        isPerformanceDebuggingEnabled(state) &&
        getBool(state, Preferences.CATEGORY_PERFORMANCE_DEBUGGING, Preferences.NAME_DISABLE_CLIENT_PLUGINS)
    ) {
        return false;
    }

    return true;
}

// trackPluginLoads marks plugin loading as in progress while fn runs, so views can hold decisions that
// depend on plugin registrations. Passing syncSession also records the user whose session the plugin
// list was synchronized for, mirroring lastFetchedForUserId. That lets views wait for an authenticated
// synchronization that ensureAuthenticatedPluginsLoaded starts only after they have mounted. A client
// that never fetches plugins records nothing, because ensureAuthenticatedPluginsLoaded would never run.
// A syncSession fn that resolves false or throws failed to fetch the plugin list, so views keep waiting
// rather than treating the session as synchronized.
async function trackPluginLoads(fn: () => Promise<boolean | void>, syncSession = false): Promise<void> {
    const state = store.getState();
    const recordSession = syncSession && (arePluginsEnabled(state) || state.plugins?.loadStatus?.syncedUserId !== undefined);
    const syncedUserId = recordSession ? getCurrentUserId(state) || '' : undefined;

    store.dispatch({type: ActionTypes.PLUGIN_LOADS_STARTED});
    let synchronized = false;
    try {
        synchronized = (await fn()) !== false;
    } finally {
        const syncFailed = syncSession && !synchronized;
        store.dispatch({type: ActionTypes.PLUGIN_LOADS_FINISHED, data: {syncedUserId, syncFailed: syncFailed || undefined}});
    }
}

// initializePlugins queries the server for all enabled plugins and loads each in turn.
export function initializePlugins(): Promise<void> {
    return trackPluginLoads(fetchAndLoadPlugins, true);
}

async function fetchAndLoadPlugins(): Promise<boolean> {
    if (!arePluginsEnabled(store.getState())) {
        return true;
    }

    const {data, error} = await store.dispatch(getPlugins());
    if (error) {
        console.error(error); //eslint-disable-line no-console
        return false;
    }

    if (data == null || data.length === 0) {
        return true;
    }

    await Promise.all(data.map(async (m: ClientPluginManifest) => {
        return loadPlugin(m as PluginManifest).catch((loadErr: Error) => {
            console.error(loadErr.message); //eslint-disable-line no-console
        });
    }));
    return true;
}

// lastFetchedForUserId records the user, or '' when logged out, whose session was used to last fetch
// the plugin list. Logged out clients may only receive pre-auth plugins from the server.
let lastFetchedForUserId: string | undefined;

// getPlugins queries the server for all enabled plugins
export function getPlugins(): ActionFuncAsync<ClientPluginManifest[]> {
    return async (dispatch, getState) => {
        const userId = getCurrentUserId(getState()) || '';

        let plugins;
        try {
            plugins = await Client4.getWebappPlugins();
        } catch (error) {
            // An unknown session makes ensureAuthenticatedPluginsLoaded fetch again.
            lastFetchedForUserId = '';
            return {error};
        }

        lastFetchedForUserId = userId;
        dispatch({type: ActionTypes.RECEIVED_WEBAPP_PLUGINS, data: plugins});

        return {data: plugins};
    };
}

// loadedPlugins tracks which plugins have been added as script tags to the page
const loadedPlugins: {[key: string]: PluginManifest} = {};

// describePlugin takes a manifest and spits out a string suitable for console.log messages.
const describePlugin = (manifest: PluginManifest): string => (
    'plugin ' + manifest.id + ', version ' + manifest.version
);

// loadPlugin fetches the web app bundle described by the given manifest, waits for the bundle to
// load, and then ensures the plugin has been initialized.
export function loadPlugin(manifest: PluginManifest): Promise<void> {
    return trackPluginLoads(() => loadPluginBundle(manifest));
}

function loadPluginBundle(manifest: PluginManifest): Promise<void> {
    return new Promise((resolve, reject) => {
        if (!arePluginsEnabled(store.getState()) || failedPlugins.has(manifest.id)) {
            resolve();
            return;
        }

        // Don't load it again if previously loaded
        const oldManifest = loadedPlugins[manifest.id];
        if (oldManifest && oldManifest.webapp?.bundle_path === manifest.webapp?.bundle_path) {
            resolve();
            return;
        }

        if (oldManifest) {
            // upgrading, perform cleanup
            store.dispatch(removeWebappPlugin(manifest));
            document.getElementById('plugin_' + manifest.id)?.remove();
        }

        let settled = false;

        function cleanup() {
            clearTimeout(timeout);
            script.onerror = null;
            window.removeEventListener('error', onScriptError);
            if (pluginRegisteredHandlers.get(manifest.id) === onLoad) {
                pluginRegisteredHandlers.delete(manifest.id);
            }
        }

        function fail(reason: Parameters<typeof logPluginLoadFailure>[1], error: Error) {
            if (settled) {
                return;
            }
            settled = true;
            cleanup();
            if (loadedPlugins[manifest.id] !== manifest) {
                script.remove();
                resolve();
                return;
            }
            failedPlugins.add(manifest.id);
            try {
                store.dispatch(logPluginLoadFailure(manifest, reason, error.cause || error));
            } catch {
                // Telemetry must not interrupt recovery.
            }
            try {
                removePlugin(manifest);
            } catch (cleanupError) {
                console.error(cleanupError); //eslint-disable-line no-console
            }
            script.remove();
            delete window.plugins[manifest.id];
            reject(error);
        }

        async function onLoad() {
            if (settled) {
                return;
            }
            try {
                const registry = new PluginRegistry(
                    manifest.id,
                    () => script.isConnected && document.getElementById(script.id) === script,
                );
                await window.plugins[manifest.id]?.initialize?.(registry, store);
            } catch (error) {
                fail('initialization', new Error('Unable to initialize ' + describePlugin(manifest), {cause: error}));
                return;
            }
            if (settled) {
                return;
            }
            settled = true;
            cleanup();
            console.log('Loaded ' + describePlugin(manifest)); //eslint-disable-line no-console
            resolve();
        }

        function onScriptError(event: ErrorEvent) {
            if (event.filename === script.src) {
                fail('execution', new Error('Unable to execute bundle for ' + describePlugin(manifest), {cause: event.error}));
            }
        }

        // Backwards compatibility for old plugins
        let bundlePath = manifest.webapp?.bundle_path;
        if (bundlePath && bundlePath.includes('/static/') && !bundlePath.includes('/static/plugins/')) {
            bundlePath = bundlePath.replace('/static/', '/static/plugins/');
        }

        pluginRegisteredHandlers.set(manifest.id, onLoad);

        console.log('Loading ' + describePlugin(manifest)); //eslint-disable-line no-console

        const script = document.createElement('script');
        script.id = 'plugin_' + manifest.id;
        script.dataset.pluginVersion = manifest.version;
        script.type = 'text/javascript';
        script.src = getSiteURL() + bundlePath;
        script.defer = true;
        script.onerror = () => fail('load', new Error('Unable to load bundle for ' + describePlugin(manifest)));

        // Some plugins register after an asynchronous import, so script.onload is not sufficient.
        const timeout = setTimeout(() => {
            fail('timeout', new Error('Timed out waiting for ' + describePlugin(manifest) + ' to initialize'));
        }, PLUGIN_LOAD_TIMEOUT_MS);
        window.addEventListener('error', onScriptError);

        loadedPlugins[manifest.id] = manifest;
        document.getElementsByTagName('head')[0].appendChild(script);
    });
}

// removePlugin triggers any uninitialize callback on the registered plugin, unregisters any
// event handlers, and removes the plugin script from the DOM entirely. The plugin is responsible
// for removing any of its registered components.
export function removePlugin(manifest: PluginManifest): void {
    if (!loadedPlugins[manifest.id]) {
        return;
    }
    console.log('Removing ' + describePlugin(manifest)); //eslint-disable-line no-console

    delete loadedPlugins[manifest.id];

    store.dispatch(removeWebappPlugin(manifest));

    try {
        const plugin = window.plugins[manifest.id];
        if (plugin && plugin.uninitialize) {
            plugin.uninitialize();

            // Support the deprecated deinitialize callback from the plugins beta.
        } else if (plugin && plugin.deinitialize) {
            plugin.deinitialize();
        }
    } finally {
        unregisterAllPluginWebSocketEvents(manifest.id);
        unregisterPluginReconnectHandler(manifest.id);
        store.dispatch(unregisterAdminConsolePlugin(manifest.id));
        unregisterPluginTranslationsSource(manifest.id);
        document.getElementById('plugin_' + manifest.id)?.remove();
    }
    console.log('Removed ' + describePlugin(manifest)); //eslint-disable-line no-console
}

// loadPluginsIfNecessary synchronizes the current state of loaded plugins with that of the server,
// loading any newly added plugins and unloading any removed ones.
export function loadPluginsIfNecessary(): Promise<void> {
    return trackPluginLoads(synchronizePlugins, true);
}

async function synchronizePlugins(): Promise<boolean> {
    if (!arePluginsEnabled(store.getState())) {
        return true;
    }

    const oldManifests = store.getState().plugins.plugins as {[key: string]: PluginManifest};

    const {error} = await store.dispatch(getPlugins());
    if (error) {
        console.error(error); //eslint-disable-line no-console
        return false;
    }

    const newManifests = store.getState().plugins.plugins as {[key: string]: PluginManifest};

    // Get new plugins and update existing plugins if version changed
    const loads: Array<Promise<void>> = [];
    Object.values(newManifests).forEach((newManifest: PluginManifest) => {
        const oldManifest = oldManifests[newManifest.id];
        if (!oldManifest || oldManifest.version !== newManifest.version) {
            loads.push(loadPlugin(newManifest).catch((loadErr: Error) => {
                console.error(loadErr.message); //eslint-disable-line no-console
            }));
        }
    });

    // Remove old plugins
    Object.keys(oldManifests).forEach((id: string) => {
        if (!Object.hasOwn(newManifests, id)) {
            const oldManifest = oldManifests[id];
            removePlugin(oldManifest);
        }
    });

    await Promise.all(loads);
    return true;
}

// ensureAuthenticatedPluginsLoaded re-synchronizes plugins when the plugin list was last fetched
// for a different session, such as on the login page before the user logged in.
export async function ensureAuthenticatedPluginsLoaded(): Promise<void> {
    const currentUserId = getCurrentUserId(store.getState());
    if (!currentUserId || lastFetchedForUserId === undefined || lastFetchedForUserId === currentUserId) {
        return;
    }

    await loadPluginsIfNecessary();
}
