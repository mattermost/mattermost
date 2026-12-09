// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useDispatch, useSelector} from 'react-redux';

import {AccountOutlineIcon} from '@mattermost/compass-icons/components';
import type {Channel} from '@mattermost/types/channels';

import {openModal} from 'actions/views/modals';
import {showChannelMembers} from 'actions/views/rhs';
import {getIsRhsOpen, getRhsState} from 'selectors/rhs';

import * as Menu from 'components/menu';

import {getChannelMembersModalOverride} from 'selectors/channel_members_modal_override';
import {ModalIdentifiers, RHSStates} from 'utils/constants';

import type {GlobalState} from 'types/store';

type Props = {
    channel: Channel;
    id: string;
    editMembers?: boolean;
    text: React.ReactElement<any>;
};

const OpenMembersRHS = ({
    id,
    channel,
    text,
    editMembers = false,
}: Props) => {
    const dispatch = useDispatch();
    let rhsOpen = useSelector(getIsRhsOpen);
    const rhsState = useSelector(getRhsState);
    const override = useSelector((state: GlobalState) => getChannelMembersModalOverride(state, channel.type));
    if (rhsState !== RHSStates.CHANNEL_MEMBERS) {
        rhsOpen = false;
    }
    const openRHSIfNotOpen = () => {
        if (override) {
            dispatch(openModal({
                modalId: ModalIdentifiers.CHANNEL_MEMBERS_MODAL_OVERRIDE,
                dialogType: override.component,
                dialogProps: {channel},
            }));
            return;
        }
        if (rhsOpen) {
            return;
        }
        dispatch(showChannelMembers(channel.id, editMembers));
    };

    return (
        <Menu.Item
            leadingElement={<AccountOutlineIcon size={16}/>}
            id={id}
            onClick={openRHSIfNotOpen}
            labels={text}
        />
    );
};

export default OpenMembersRHS;
