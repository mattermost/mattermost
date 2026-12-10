// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {lazy} from 'react';
import type React from 'react';

import {LogLevel} from '@mattermost/types/client4';

import {Client4} from 'mattermost-redux/client';

export type ChunkLoadError = Error & {

    // Set by webpack and mini-css-extract-plugin to the URL of the file that failed to download
    request?: string;
};

const AUTO_RELOAD_STORAGE_KEY = 'chunk_load_error_auto_reload_at';
const AUTO_RELOAD_INTERVAL = 10 * 60 * 1000;

const retriedErrors = new WeakSet<Error>();

export function isChunkLoadError(error: unknown): error is ChunkLoadError {
    return error instanceof Error && error.name === 'ChunkLoadError';
}

export function randomDelay(min: number, max: number) {
    return min + (Math.random() * (max - min));
}

// React.lazy caches a rejected import and never calls the loader again, so the retry has to happen inside the loader.
export async function retryChunkLoad<T>(load: () => Promise<T>): Promise<T> {
    try {
        return await load();
    } catch (error) {
        if (!isChunkLoadError(error)) {
            throw error;
        }
    }

    await new Promise((resolve) => setTimeout(resolve, randomDelay(1000, 3000)));

    try {
        return await load();
    } catch (error) {
        if (isChunkLoadError(error)) {
            retriedErrors.add(error);
        }
        throw error;
    }
}

// Drop-in replacement for React.lazy that retries a failed chunk download once.
export function lazyWithRetry<T extends React.ComponentType<any>>(load: () => Promise<{default: T}>) {
    return lazy(() => retryChunkLoad(load));
}

// X-Version-Id is "<version>.<build number>.<client config hash>.<licensed>". The last two parts change with config and license.
export function getVersionAndBuild(versionId: string) {
    const parts = versionId.split('.');
    if (parts.length < 3) {
        return '';
    }

    return parts.slice(0, -2).join('.');
}

export async function fetchServerVersionAndBuild() {
    try {
        await Client4.ping();
        return getVersionAndBuild(Client4.getServerVersion());
    } catch {
        return '';
    }
}

// Records an automatic reload unless one happened in the last 10 minutes. Without sessionStorage, never allows one.
export function claimAutoReload(now = Date.now()) {
    try {
        const lastReload = Number(sessionStorage.getItem(AUTO_RELOAD_STORAGE_KEY));
        if (lastReload && now - lastReload < AUTO_RELOAD_INTERVAL) {
            return false;
        }

        sessionStorage.setItem(AUTO_RELOAD_STORAGE_KEY, String(now));
        return true;
    } catch {
        return false;
    }
}

export function reportChunkLoadError(error: ChunkLoadError, autoReload: boolean) {
    if (!Client4.enableLogging) {
        return;
    }

    const action = autoReload ? 'auto_reload' : 'reload_button';
    const retry = retriedErrors.has(error) ? 'failed' : 'not_attempted';
    const message = `chunk_load_failed url=${error.request ?? 'unknown'} action=${action} retry=${retry}`;

    Client4.logClientError(message, LogLevel.Error).catch(() => {});
}
