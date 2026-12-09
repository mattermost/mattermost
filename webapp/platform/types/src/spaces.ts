// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelType} from './channels';

export type SpaceSummary = {
    id: string;
    team_id: string;
    name: string;
    display_name: string;
    type: ChannelType;
    purpose: string;
    is_member: boolean;
};

export type SpaceChildResult = {
    channel_id: string;

    /** An i18n id describing why the channel was not added. Empty when it was added. */
    error?: string;
};

export type SpacesState = {
    byTeam: Record<string, SpaceSummary[]>;
};
