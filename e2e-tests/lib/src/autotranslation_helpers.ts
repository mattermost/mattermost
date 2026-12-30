// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {setFeatureFlags} from './server/feature_flags';

export type EnableAutotranslationOptions = {
    mockBaseUrl: string;
    targetLanguages?: string[];
};

/**
 * Enable autotranslation in server config with LibreTranslate provider pointing at the mock URL.
 * Requires an enterprise license for the feature to be available.
 */
export async function enableAutotranslationConfig(
    adminClient: Client4,
    options: EnableAutotranslationOptions,
): Promise<void> {
    await setFeatureFlags(adminClient, {AutoTranslation: true});
    await adminClient.patchConfig({
        AutoTranslationSettings: {
            Enable: true,
            Provider: 'libretranslate',
            LibreTranslate: {
                URL: options.mockBaseUrl,
                APIKey: '',
            },
            TargetLanguages: options.targetLanguages ?? ['en', 'es'],
            RestrictDMAndGM: false,
            Workers: 4,
            TimeoutMs: 5000,
        },
    } as any);
}

/**
 * Disable autotranslation in server config.
 * Uses patchConfig for the same reasons as enableAutotranslationConfig.
 */
export async function disableAutotranslationConfig(adminClient: Client4): Promise<void> {
    await setFeatureFlags(adminClient, {AutoTranslation: false});
    await adminClient.patchConfig({
        AutoTranslationSettings: {
            Enable: false,
            TargetLanguages: [],
            Workers: 0,
            Provider: '',
            LibreTranslate: {
                URL: '',
                APIKey: '',
            },
            TimeoutMs: 0,
            RestrictDMAndGM: false,
        },
    } as any);
}

/**
 * Enable autotranslation for a channel (requires permission and feature available).
 */
export async function enableChannelAutotranslation(adminClient: Client4, channelId: string): Promise<void> {
    await adminClient.patchChannel(channelId, {autotranslation: true} as any);
}

/**
 * Disable autotranslation for a channel.
 */
export async function disableChannelAutotranslation(adminClient: Client4, channelId: string): Promise<void> {
    await adminClient.patchChannel(channelId, {autotranslation: false} as any);
}

/**
 * Sets the language the LibreTranslate mock (`setupLibreTranslateMockServer`) reports as the source of a message.
 * Throws when the mock does not answer, since a mock left on its default language translates differently.
 */
export async function setMockSourceLanguage(mockBaseUrl: string, language: string): Promise<void> {
    const res = await fetch(`${mockBaseUrl}/__control/source`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({language}),
        signal: AbortSignal.timeout(5000),
    });
    if (!res.ok) {
        throw new Error(`Setting the mock translation source language to ${language} failed: ${res.status}`);
    }
}

/**
 * Set autotranslation opt-in for the current user in a channel.
 * The client must be logged in as the user whose setting is being changed (e.g. userClient).
 */
export async function setUserChannelAutotranslation(
    client: Client4,
    channelId: string,
    enabled: boolean,
): Promise<void> {
    await client.setMyChannelAutotranslation(channelId, enabled);
}
