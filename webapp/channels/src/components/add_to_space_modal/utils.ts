// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessage} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';

import type {ChannelKind} from 'types/store/plugins';

export type DisabledReason =
    {type: 'in_space'} |
    {type: 'in_other_space'; spaceName?: string} |
    {type: 'no_permission'};

export type Candidate = {
    channel: Channel;
    disabledReason?: DisabledReason;
};

export function getDisabledReason(
    channel: Pick<Channel, 'space_id'>,
    spaceId: string,
    summariesById: Record<string, SpaceSummary>,
    canManage: boolean,
): DisabledReason | undefined {
    if (channel.space_id === spaceId) {
        return {type: 'in_space'};
    }
    if (channel.space_id) {
        return {type: 'in_other_space', spaceName: summariesById[channel.space_id]?.display_name || undefined};
    }
    if (!canManage) {
        return {type: 'no_permission'};
    }
    return undefined;
}

const kindLabels: Partial<Record<ChannelKind, MessageDescriptor>> = {
    channel: defineMessage({
        id: 'add_to_space_modal.kind.channel',
        defaultMessage: 'Channel',
    }),
    board: defineMessage({
        id: 'add_to_space_modal.kind.board',
        defaultMessage: 'Board',
    }),
};

export function getKindLabel(kind: ChannelKind): MessageDescriptor {
    return kindLabels[kind] ?? kindLabels.channel!;
}

const childErrors: Record<string, MessageDescriptor> = {
    'api.space.child.not_found': defineMessage({
        id: 'add_to_space_modal.error.not_found',
        defaultMessage: 'This item no longer exists',
    }),
    'api.space.child.no_permission': defineMessage({
        id: 'add_to_space_modal.error.no_permission',
        defaultMessage: "You can't manage this, so you can't add it",
    }),
    'api.space.child_in_other_space': defineMessage({
        id: 'add_to_space_modal.error.in_other_space',
        defaultMessage: 'This item is already in another space',
    }),
    'app.space.validate_child.child_archived.app_error': defineMessage({
        id: 'add_to_space_modal.error.archived',
        defaultMessage: 'This item is archived',
    }),
    'app.space.validate_child.child_is_space.app_error': defineMessage({
        id: 'add_to_space_modal.error.is_space',
        defaultMessage: "A space can't be added to another space",
    }),
    'app.space.validate_child.child_type.app_error': defineMessage({
        id: 'add_to_space_modal.error.type',
        defaultMessage: "This kind of item can't be added to a space",
    }),
    'app.space.validate_child.different_team.app_error': defineMessage({
        id: 'add_to_space_modal.error.different_team',
        defaultMessage: 'This item is in a different team',
    }),
    'app.space.validate_child.space_archived.app_error': defineMessage({
        id: 'add_to_space_modal.error.space_archived',
        defaultMessage: 'This space is archived',
    }),
};

const genericChildError = defineMessage({
    id: 'add_to_space_modal.error.generic',
    defaultMessage: "Couldn't add this item. Try again.",
});

export function getChildErrorMessage(errorId: string): MessageDescriptor {
    return childErrors[errorId] ?? genericChildError;
}
