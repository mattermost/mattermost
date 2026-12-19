// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export const infoTabTextboxIds = {
    purpose: 'channel_settings_purpose_textbox',
    header: 'channel_settings_header_textbox',
} as const;

export type InfoTabTextbox = keyof typeof infoTabTextboxIds;
