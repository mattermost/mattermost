// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Client4} from 'mattermost-redux/client';

import type {ChannelOption} from './types';

function apiV4Base(): string {
    return Client4.getBaseRoute();
}

export function workloadApiBase(): string {
    return `${apiV4Base()}/workload_identities`;
}

export const WORKLOAD_API_BASE = '/api/v4/workload_identities';

export class ApiError extends Error {
    status: number;
    field?: string;

    constructor(message: string, status: number, field?: string) {
        super(message);
        this.status = status;
        this.field = field;
    }
}

function getCsrfToken(): string {
    if (typeof document === 'undefined' || !document.cookie) {
        return '';
    }
    const match = document.cookie.match(/(?:^|;\s*)MMCSRF=([^;]*)/);
    return match ? decodeURIComponent(match[1]) : '';
}

export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
    const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
    };
    if (method !== 'GET' && method !== 'HEAD') {
        const csrf = getCsrfToken();
        if (csrf) {
            headers['X-CSRF-Token'] = csrf;
        }
    }
    const res = await fetch(`${workloadApiBase()}${path}`, {
        method,
        credentials: 'same-origin',
        headers,
        body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (res.status === 204) {
        return undefined as T;
    }
    const data = await res.json().catch(() => ({}));
    if (!res.ok) {
        throw new ApiError(data.error || data.message || `Request failed (${res.status})`, res.status, typeof data.field === 'string' ? data.field : undefined);
    }
    return data as T;
}

export const get = <T>(path: string) => api<T>('GET', path);
export const post = <T>(path: string, body?: unknown) => api<T>('POST', path, body ?? {});
export const put = <T>(path: string, body: unknown) => api<T>('PUT', path, body);
export const del = (path: string) => api<void>('DELETE', path);

export async function listTeamChannels(teamId: string): Promise<ChannelOption[]> {
    const res = await fetch(`${apiV4Base()}/users/me/teams/${encodeURIComponent(teamId)}/channels`, {
        method: 'GET',
        credentials: 'same-origin',
        headers: {'X-Requested-With': 'XMLHttpRequest'},
    });
    if (!res.ok) {
        return [];
    }
    const channels = (await res.json().catch(() => [])) as ChannelOption[];
    return channels.filter((c) => c.type === 'O' || c.type === 'P');
}

export interface UserOption {
    id: string;
    username: string;
    first_name?: string;
    last_name?: string;
    is_bot?: boolean;
    delete_at?: number;
}

export async function searchUsersAutocomplete(term: string): Promise<UserOption[]> {
    const q = term.trim().replace(/^@/, '');
    if (!q) {
        return [];
    }
    const res = await fetch(`${apiV4Base()}/users/autocomplete?name=${encodeURIComponent(q)}&limit=10`, {
        method: 'GET',
        credentials: 'same-origin',
        headers: {'X-Requested-With': 'XMLHttpRequest'},
    });
    if (!res.ok) {
        return [];
    }
    const data = (await res.json().catch(() => ({}))) as {users?: UserOption[]};
    return (data.users || []).filter((u) => !u.is_bot && (!u.delete_at || u.delete_at === 0));
}

export interface TeamOption {
    id: string;
    name: string;
    display_name: string;
}

export async function uploadBotAvatar(userId: string, file: File): Promise<void> {
    const form = new FormData();
    form.append('image', file);
    const headers: Record<string, string> = {'X-Requested-With': 'XMLHttpRequest'};
    const csrf = getCsrfToken();
    if (csrf) {
        headers['X-CSRF-Token'] = csrf;
    }
    const res = await fetch(`${apiV4Base()}/users/${encodeURIComponent(userId)}/image`, {
        method: 'POST',
        credentials: 'same-origin',
        headers,
        body: form,
    });
    if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new ApiError(data.message || `Avatar upload failed (${res.status})`, res.status);
    }
}

export async function listMyTeams(): Promise<TeamOption[]> {
    const res = await fetch(`${apiV4Base()}/users/me/teams`, {
        method: 'GET',
        credentials: 'same-origin',
        headers: {'X-Requested-With': 'XMLHttpRequest'},
    });
    if (!res.ok) {
        return [];
    }
    return (await res.json().catch(() => [])) as TeamOption[];
}

export async function listBotTeams(userId: string): Promise<TeamOption[]> {
    const res = await fetch(`${apiV4Base()}/users/${encodeURIComponent(userId)}/teams`, {
        method: 'GET',
        credentials: 'same-origin',
        headers: {'X-Requested-With': 'XMLHttpRequest'},
    });
    if (!res.ok) {
        return [];
    }
    return (await res.json().catch(() => [])) as TeamOption[];
}

export async function listBotChannelsInTeam(userId: string, teamId: string): Promise<ChannelOption[]> {
    const res = await fetch(`${apiV4Base()}/users/${encodeURIComponent(userId)}/teams/${encodeURIComponent(teamId)}/channels`, {
        method: 'GET',
        credentials: 'same-origin',
        headers: {'X-Requested-With': 'XMLHttpRequest'},
    });
    if (!res.ok) {
        return [];
    }
    const channels = (await res.json().catch(() => [])) as ChannelOption[];
    return channels.filter((c) => c.type === 'O' || c.type === 'P');
}

export async function addBotToTeam(teamId: string, userId: string): Promise<void> {
    const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
    };
    const csrf = getCsrfToken();
    if (csrf) {
        headers['X-CSRF-Token'] = csrf;
    }
    const res = await fetch(`${apiV4Base()}/teams/${encodeURIComponent(teamId)}/members`, {
        method: 'POST',
        credentials: 'same-origin',
        headers,
        body: JSON.stringify({team_id: teamId, user_id: userId}),
    });
    if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new ApiError(data.message || `Failed to add bot to team (${res.status})`, res.status);
    }
}

export async function addBotToChannel(channelId: string, userId: string): Promise<void> {
    const headers: Record<string, string> = {
        'Content-Type': 'application/json',
        'X-Requested-With': 'XMLHttpRequest',
    };
    const csrf = getCsrfToken();
    if (csrf) {
        headers['X-CSRF-Token'] = csrf;
    }
    const res = await fetch(`${apiV4Base()}/channels/${encodeURIComponent(channelId)}/members`, {
        method: 'POST',
        credentials: 'same-origin',
        headers,
        body: JSON.stringify({user_id: userId}),
    });
    if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new ApiError(data.message || `Failed to add bot to channel (${res.status})`, res.status);
    }
}

export async function removeBotFromChannel(channelId: string, userId: string): Promise<void> {
    const headers: Record<string, string> = {'X-Requested-With': 'XMLHttpRequest'};
    const csrf = getCsrfToken();
    if (csrf) {
        headers['X-CSRF-Token'] = csrf;
    }
    const res = await fetch(`${apiV4Base()}/channels/${encodeURIComponent(channelId)}/members/${encodeURIComponent(userId)}`, {
        method: 'DELETE',
        credentials: 'same-origin',
        headers,
    });
    if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new ApiError(data.message || `Failed to remove bot from channel (${res.status})`, res.status);
    }
}
