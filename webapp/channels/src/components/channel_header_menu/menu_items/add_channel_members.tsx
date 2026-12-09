// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {FormattedMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {AccountPlusOutlineIcon} from '@mattermost/compass-icons/components';
import type {Channel} from '@mattermost/types/channels';

import {openModal} from 'actions/views/modals';

import ChannelInviteModal from 'components/channel_invite_modal';
import * as Menu from 'components/menu';

import {getChannelMembersModalOverride} from 'selectors/channel_members_modal_override';
import {ModalIdentifiers} from 'utils/constants';

import type {GlobalState} from 'types/store';

type Props = {
    channel: Channel;
};

const AddChannelMembers = ({channel}: Props): JSX.Element => {
    const dispatch = useDispatch();
    const override = useSelector((state: GlobalState) => getChannelMembersModalOverride(state, channel.type));

    const handleAddMembers = () => {
        if (override) {
            dispatch(openModal({
                modalId: ModalIdentifiers.CHANNEL_MEMBERS_MODAL_OVERRIDE,
                dialogType: override.component,
                dialogProps: {channel},
            }));
            return;
        }
        dispatch(openModal({
            modalId: ModalIdentifiers.CHANNEL_INVITE,
            dialogType: ChannelInviteModal,
            dialogProps: {channel},
        }));
    };

    return (
        <Menu.Item
            id='channelAddMembers'
            leadingElement={<AccountPlusOutlineIcon size='18px'/>}
            onClick={handleAddMembers}
            labels={
                <FormattedMessage
                    id='navbar.addMembers'
                    defaultMessage='Add Members'
                />
            }
        />
    );
};

export default React.memo(AddChannelMembers);
