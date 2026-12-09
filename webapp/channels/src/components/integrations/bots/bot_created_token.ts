// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserAccessToken} from '@mattermost/types/users';

// The token secret is only returned when it is created. A bot row that unmounts
// while paging keeps it here so it can be shown again when the row comes back.
const createdTokens = new Map<string, UserAccessToken>();

export function stashCreatedBotToken(botUserId: string, token: UserAccessToken): void {
    createdTokens.set(botUserId, token);
}

export function peekCreatedBotToken(botUserId: string): UserAccessToken | undefined {
    return createdTokens.get(botUserId);
}

export function clearCreatedBotToken(botUserId: string): void {
    createdTokens.delete(botUserId);
}
