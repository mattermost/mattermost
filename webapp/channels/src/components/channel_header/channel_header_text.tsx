// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, defineMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {Permissions} from 'mattermost-redux/constants';
import {isDmGmWriteDenied} from 'mattermost-redux/selectors/entities/render_permissions';

import {openModal} from 'actions/views/modals';

import EditChannelHeaderModal from 'components/edit_channel_header_modal';
import ChannelPermissionGate from 'components/permissions_gates/channel_permission_gate';

import {useChannelKind} from 'hooks/useChannelKind';
import type {KindMessages} from 'utils/channel_kind';
import {
    Constants,
    ModalIdentifiers,
} from 'utils/constants';
import {isChannelNamesMap} from 'utils/text_formatting';

import type {GlobalState} from 'types/store';

import {ChannelHeaderTextPopover} from './channel_header_text_popover';

interface Props {
    teamId?: Team['id'];
    channel: Channel;
    dmUser?: UserProfile;
}

export default function ChannelHeaderText(props: Props) {
    const isArchivedChannel = props.channel.delete_at !== 0;
    const isDirectChannel = props.channel.type === Constants.DM_CHANNEL;
    const isGroupChannel = props.channel.type === Constants.GM_CHANNEL;
    const isBotDMChannel = isDirectChannel && (props.dmUser?.is_bot ?? false);
    const isPrivateChannel = props.channel.type === Constants.PRIVATE_CHANNEL;
    const headerText = isBotDMChannel ? props.dmUser?.bot_description ?? '' : props.channel?.header ?? '';
    const hasHeaderText = headerText.trim().length > 0;
    const dmGmWriteDenied = useSelector((state: GlobalState) => isDmGmWriteDenied(state, props.channel.id));

    // If it has a channel then show the channel irrespective of the channel type/state etc
    if (hasHeaderText) {
        return (
            <ChannelHeaderTextPopover
                text={headerText}
                channelMentionsNameMap={
                    isChannelNamesMap(props.channel?.props?.channel_mentions) ? props.channel.props.channel_mentions : undefined
                }
            />
        );
    }

    // If doesn't have a header text then we need to check based on below
    // conditions if we need to show button to add or not

    if (isArchivedChannel) {
        return null;
    }

    if (isBotDMChannel) {
        return null;
    }

    if (isDirectChannel || isGroupChannel) {
        return dmGmWriteDenied ? null : <AddChannelHeaderTextButton channel={props.channel}/>;
    }

    // should show option to add channel header text for any channel
    // other than a DM or a GM or a Bot DM based on user's permission
    return (
        <ChannelPermissionGate
            channelId={props.channel.id}
            teamId={props.teamId}
            permissions={[
                isPrivateChannel ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES,
            ]}
        >
            <AddChannelHeaderTextButton channel={props.channel}/>
        </ChannelPermissionGate>
    );
}

const addHeaderMessages: KindMessages = {
    channel: defineMessage({
        id: 'channel_header.headerText.addNewButton',
        defaultMessage: 'Add a channel header',
    }),
    board: defineMessage({
        id: 'channel_header.headerText.addNewButton.board',
        defaultMessage: 'Add a board header',
    }),
};

function AddChannelHeaderTextButton({channel}: {channel: Channel}) {
    const dispatch = useDispatch();
    const channelKind = useChannelKind(channel);

    function handleClick() {
        dispatch(openModal({
            modalId: ModalIdentifiers.EDIT_CHANNEL_HEADER,
            dialogType: EditChannelHeaderModal,
            dialogProps: {channel},
        }));
    }

    return (
        <button
            className='header-placeholder style--none'
            onClick={handleClick}
        >
            <FormattedMessage {...addHeaderMessages[channelKind]}/>
            <i
                className='icon icon-pencil-outline edit-icon'
                aria-hidden={true}
            />
        </button>
    );
}
