// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export enum LogLevel {
    Error = 'ERROR',
    Warning = 'WARNING',
    Info = 'INFO',
    Debug = 'DEBUG',
}

export type ClientResponse<T> = {
    response: Response;
    headers: Map<string, string>;
    data: T;
};

export type Options = {
    headers?: {[x: string]: string};
    method?: string;
    url?: string;
    credentials?: 'omit' | 'same-origin' | 'include';
    body?: any;
    signal?: RequestInit['signal'];
    cache?: RequestInit['cache']; /** Per-request fetch cache mode, e.g. 'reload' to bypass a stale ETag for a single request */
    keepalive?: RequestInit['keepalive']; /** Lets the request outlive the page, e.g. when sent while the tab is closing */
    ignoreStatus?: boolean; /** If true, status codes > 300 are ignored and don't cause an error */
    duplex?: 'half'; /** Optional, but required for node clients. Must be 'half' for half-duplex fetch; 'full' is reserved for future use. See https://fetch.spec.whatwg.org/#dom-requestinit-duplex */
};

export type OptsSignalExt = {signal?: AbortSignal};

export type StatusOK = {
    status: 'OK';
};

export const isStatusOK = (x: StatusOK | Record<string, unknown>): x is StatusOK => (x as StatusOK)?.status === 'OK';

export type FetchPaginatedThreadOptions = {
    fetchThreads?: boolean;
    collapsedThreads?: boolean;
    collapsedThreadsExtended?: boolean;
    updatesOnly?: boolean; // This indicates the API is meant to be used to only get delta updates.
    direction?: 'up' | 'down';
    fetchAll?: boolean;
    perPage?: number;
    fromCreateAt?: number;
    fromUpdateAt?: number;
    fromPost?: string;
    propertyGroup?: string;
};
