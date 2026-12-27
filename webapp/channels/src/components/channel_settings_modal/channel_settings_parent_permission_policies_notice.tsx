// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessage, FormattedMessage} from 'react-intl';

import type {Channel} from '@mattermost/types/channels';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';

import './channel_settings_permissions_policy_tab.scss';

const notice = {
    channel: defineMessage({
        id: 'channel_settings.permissions_policy.parent_policies_notice',
        defaultMessage: 'System and team permission policies may also influence access decisions for this channel.',
        description: 'Informational line in Channel Settings (Permissions Policy tab, or Info tab when that tab is hidden), telling channel admins that team or system permission policies they cannot see also apply to this channel.',
    }),
    board: defineMessage({
        id: 'channel_settings.permissions_policy.parent_policies_notice.board',
        defaultMessage: 'System and team permission policies may also influence access decisions for this board.',
        description: 'Informational line in Channel Settings (Permissions Policy tab, or Info tab when that tab is hidden), telling channel admins that team or system permission policies they cannot see also apply. This is the wording used when the channel is a board.',
    }),
} satisfies KindMessages;

type Props = {
    channel: Channel;
};

// Says only that policies above the channel apply: channel admins can't read
// team or system permission policies, so no names, roles or rules are shown.
export default function ChannelSettingsParentPermissionPoliciesNotice({channel}: Props) {
    const channelKind = useChannelKind(channel);

    return (
        <div
            className='ChannelSettingsModal__permissionsPolicyBanner'
            data-testid='parent-permission-policies-notice'
        >
            <i className='icon icon-information-outline'/>
            <span>
                <FormattedMessage {...notice[channelKind]}/>
            </span>
        </div>
    );
}
