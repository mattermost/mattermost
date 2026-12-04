// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import type {Channel, ChannelMemberRestriction, ChannelMembership} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import type {ActionResult} from 'mattermost-redux/types/actions';
import * as UserUtils from 'mattermost-redux/utils/user_utils';

import LeaveChannelModal from 'components/leave_channel_modal';
import DropdownIcon from 'components/widgets/icons/fa_dropdown_icon';
import Menu from 'components/widgets/menu/menu';
import MenuWrapper from 'components/widgets/menu/menu_wrapper';

import {Constants, ModalIdentifiers} from 'utils/constants';

import type {ModalData} from 'types/actions';
import type {MMAction} from 'types/store';

const ROWS_FROM_BOTTOM_TO_OPEN_UP = 2;

export interface Props {
    channel: Channel;
    user: UserProfile;
    currentUserId: string;
    channelMember: ChannelMembership;
    canChangeMemberRoles: boolean;
    canRemoveMember: boolean;
    index: number;
    totalUsers: number;
    channelAdminLabel?: JSX.Element;
    channelMemberLabel?: JSX.Element;
    guestLabel?: JSX.Element;
    readOnlyLabel?: JSX.Element;
    readOnlyMembersEnabled?: boolean;
    actions: {
        getChannelStats: (channelId: string) => void;
        updateChannelMemberSchemeRoles: (channelId: string, userId: string, isSchemeUser: boolean, isSchemeAdmin: boolean, schemeRestriction?: ChannelMemberRestriction) => Promise<ActionResult>;
        removeChannelMember: (channelId: string, userId: string) => Promise<ActionResult>;
        getChannelMember: (channelId: string, userId: string) => void;
        openModal: <P>(modalData: ModalData<P>) => MMAction;
    };
}

export default function ChannelMembersDropdown({
    channel,
    user,
    currentUserId,
    channelMember,
    canChangeMemberRoles,
    canRemoveMember,
    index,
    totalUsers,
    channelAdminLabel,
    channelMemberLabel,
    guestLabel,
    readOnlyLabel,
    readOnlyMembersEnabled,
    actions,
}: Props) {
    const intl = useIntl();

    const [removing, setRemoving] = useState(false);
    const [serverError, setServerError] = useState<string | null>(null);
    const dispatch = useDispatch();

    const handleRemoveFromChannel = async () => {
        if (removing) {
            return;
        }

        if (user.id === currentUserId) {
            setRemoving(true);
            dispatch(actions.openModal({
                modalId: ModalIdentifiers.LEAVE_PRIVATE_CHANNEL_MODAL,
                dialogType: LeaveChannelModal,
                dialogProps: {
                    channel,
                    callback: () => {
                        actions.getChannelStats(channel.id);
                        setRemoving(false);
                    },
                },
            }));
        } else {
            setRemoving(true);
            const {error} = await actions.removeChannelMember(channel.id, user.id);
            setRemoving(false);
            if (error) {
                setServerError(error.message);
                return;
            }

            actions.getChannelStats(channel.id);
        }
    };

    const handleMakeChannelAdmin = () => {
        updateChannelMemberSchemeRole(true, true);
    };

    const handleMakeChannelMember = () => {
        updateChannelMemberSchemeRole(true, false);
    };

    // Guests keep scheme_user false, so the membership's own value is passed back.
    const handleMakeReadOnly = () => {
        updateChannelMemberSchemeRole(channelMember.scheme_user, false, 'read_only');
    };

    const handleRemoveReadOnly = () => {
        updateChannelMemberSchemeRole(channelMember.scheme_user, false, '');
    };

    const updateChannelMemberSchemeRole = async (schemeUser: boolean, schemeAdmin: boolean, schemeRestriction?: ChannelMemberRestriction) => {
        const {error} = await actions.updateChannelMemberSchemeRoles(channel.id, user.id, schemeUser, schemeAdmin, schemeRestriction);
        if (error) {
            setServerError(error.message);
            return;
        }

        actions.getChannelStats(channel.id);
        actions.getChannelMember(channel.id, user.id);
    };

    const renderRole = (isChannelAdmin: boolean, isGuest: boolean, isReadOnly: boolean) => {
        if (isChannelAdmin) {
            if (channelAdminLabel) {
                return channelAdminLabel;
            }
            return (
                <FormattedMessage
                    id='channel_members_dropdown.channel_admin'
                    defaultMessage='Channel Admin'
                />
            );
        } else if (isReadOnly) {
            if (readOnlyLabel) {
                return readOnlyLabel;
            }
            return (
                <FormattedMessage
                    id='channel_members_dropdown.channel_read_only'
                    defaultMessage='Read-only'
                    description='Role label in the channel member management dropdown identifying members who can read the channel but not post, react, or upload.'
                />
            );
        } else if (isGuest) {
            if (guestLabel) {
                return guestLabel;
            }
            return (
                <FormattedMessage
                    id='channel_members_dropdown.channel_guest'
                    defaultMessage='Channel Guest'
                />
            );
        }

        if (channelMemberLabel) {
            return channelMemberLabel;
        }
        return (
            <FormattedMessage
                id='channel_members_dropdown.channel_member'
                defaultMessage='Channel Member'
            />
        );
    };

    const isChannelAdmin = UserUtils.isChannelAdmin(channelMember.roles) || channelMember.scheme_admin;
    const isGuest = UserUtils.isGuest(user.roles);
    const isReadOnly = !isChannelAdmin && (channelMember.scheme_restriction === 'read_only' || UserUtils.isChannelReadOnly(channelMember.roles));
    const isMember = !isChannelAdmin && !isGuest && !isReadOnly;
    const isDefaultChannel = channel.name === Constants.DEFAULT_CHANNEL;
    const isDMOrGM = channel.type === Constants.DM_CHANNEL || channel.type === Constants.GM_CHANNEL;
    const currentRole = renderRole(isChannelAdmin, isGuest, isReadOnly);

    if (user.remote_id) {
        return (<></>);
    }

    const canMakeUserChannelMember = canChangeMemberRoles && isChannelAdmin;
    const canMakeUserChannelAdmin = canChangeMemberRoles && (isMember || (isReadOnly && !isGuest));
    const defaultsToReadOnly = (isGuest ? channel.default_guest_restriction : channel.default_user_restriction) === 'read_only';
    const canMakeUserReadOnly = canChangeMemberRoles && Boolean(readOnlyMembersEnabled) && !isDMOrGM && !isChannelAdmin && !isReadOnly && Boolean(defaultsToReadOnly);
    const canRemoveUserReadOnly = canChangeMemberRoles && isReadOnly;
    const canRemoveUserFromChannel = canRemoveMember && (!channel.group_constrained || user.is_bot) && (!isDefaultChannel || isGuest);
    const removeFromChannelText = user.id === currentUserId ? intl.formatMessage({id: 'channel_header.leave', defaultMessage: 'Leave Channel'}) : intl.formatMessage({id: 'channel_members_dropdown.remove_from_channel', defaultMessage: 'Remove from Channel'});
    const removeFromChannelTestId = user.id === currentUserId ? 'leaveChannel' : 'removeFromChannel';

    if (canMakeUserChannelMember || canMakeUserChannelAdmin || canMakeUserReadOnly || canRemoveUserReadOnly || canRemoveUserFromChannel) {
        const removeMenu = (
            <Menu.ItemAction
                data-testid={removeFromChannelTestId}
                show={canRemoveUserFromChannel}
                onClick={handleRemoveFromChannel}
                text={removeFromChannelText}
                isDangerous={true}
            />
        );
        const makeAdminMenu = (
            <Menu.ItemAction
                id={`${user.username}-make-channel-admin`}
                show={canMakeUserChannelAdmin}
                onClick={handleMakeChannelAdmin}
                text={intl.formatMessage({id: 'channel_members_dropdown.make_channel_admin', defaultMessage: 'Make Channel Admin'})}
            />
        );
        const makeMemberMenu = (
            <Menu.ItemAction
                id={`${user.username}-make-channel-member`}
                show={canMakeUserChannelMember}
                onClick={handleMakeChannelMember}
                text={intl.formatMessage({id: 'channel_members_dropdown.make_channel_member', defaultMessage: 'Make Channel Member'})}
            />
        );
        const makeReadOnlyMenu = (
            <Menu.ItemAction
                id={`${user.username}-make-channel-read-only`}
                show={canMakeUserReadOnly}
                onClick={handleMakeReadOnly}
                text={intl.formatMessage({id: 'channel_members_dropdown.make_channel_read_only', defaultMessage: 'Make read-only', description: 'Menu option in a channel member role dropdown that stops the member from posting, reacting, or uploading while still letting them read the channel.'})}
            />
        );
        const removeReadOnlyMenu = (
            <Menu.ItemAction
                id={`${user.username}-remove-read-only`}
                show={canRemoveUserReadOnly}
                onClick={handleRemoveReadOnly}
                text={intl.formatMessage({id: 'channel_members_dropdown.remove_read_only', defaultMessage: 'Remove read-only', description: 'Menu option in a channel member role dropdown that lets a read-only member post, react, and upload again.'})}
            />
        );
        return (
            <MenuWrapper>
                <button
                    className='dropdown-toggle theme color--link style--none'
                    type='button'
                >
                    <span className='sr-only'>{user.username}</span>
                    <span>{currentRole} </span>
                    <DropdownIcon/>
                </button>
                <Menu
                    openLeft={true}
                    openUp={totalUsers > ROWS_FROM_BOTTOM_TO_OPEN_UP && totalUsers - index <= ROWS_FROM_BOTTOM_TO_OPEN_UP}
                    ariaLabel={intl.formatMessage({id: 'channel_members_dropdown.menuAriaLabel', defaultMessage: 'Change the role of channel member'})}
                >
                    {canMakeUserChannelMember ? makeMemberMenu : null}
                    {canRemoveUserReadOnly ? removeReadOnlyMenu : null}
                    {canMakeUserChannelAdmin ? makeAdminMenu : null}
                    {canMakeUserReadOnly ? makeReadOnlyMenu : null}
                    {canRemoveUserFromChannel ? removeMenu : null}
                    {serverError && (
                        <div className='has-error'>
                            <label className='has-error control-label'>{serverError}</label>
                        </div>
                    )}
                </Menu>
            </MenuWrapper>
        );
    }

    if (isDefaultChannel) {
        return (
            <div/>
        );
    }

    return (
        <div>
            {currentRole}
        </div>
    );
}
