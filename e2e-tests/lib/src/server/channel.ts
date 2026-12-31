// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel, ChannelType} from '@mattermost/types/channels';

type ChannelInput = {
    teamId: string;
    name: string;
    displayName: string;
    type?: ChannelType;
    purpose?: string;
    header?: string;
    unique?: boolean;
};

function getRandomSuffix(): string {
    return Math.random().toString(36).substring(2, 9);
}

export function createRandomChannel(channelInput: ChannelInput): Channel {
    const channel = {
        team_id: channelInput.teamId,
        name: channelInput.name,
        display_name: channelInput.displayName,
        type: channelInput.type || 'O',
        purpose: channelInput.purpose ?? '',
        header: channelInput.header ?? '',
    };

    if (channelInput.unique) {
        const randomSuffix = getRandomSuffix();

        channel.name = `${channelInput.name}-${randomSuffix}`;
        channel.display_name = `${channelInput.displayName} ${randomSuffix}`;
    }

    return channel as Channel;
}
