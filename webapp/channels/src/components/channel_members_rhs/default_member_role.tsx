// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {FormattedMessage, defineMessage, useIntl} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {CheckIcon, ChevronDownIcon} from '@mattermost/compass-icons/components';
import type {Channel} from '@mattermost/types/channels';

import {patchChannel} from 'mattermost-redux/actions/channels';
import {Permissions} from 'mattermost-redux/constants';
import {getFeatureFlagValue} from 'mattermost-redux/selectors/entities/general';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';

import * as Menu from 'components/menu';

import {Constants} from 'utils/constants';

import type {GlobalState} from 'types/store';

type DefaultField = 'default_user_restriction' | 'default_guest_restriction';

type Row = {
    field: DefaultField;
    label: MessageDescriptor;
    ariaLabel: MessageDescriptor;
    menuAriaLabel: MessageDescriptor;
    regularRole: MessageDescriptor;
};

const readOnlyRole = defineMessage({
    id: 'channel_members_rhs.default_role.read_only',
    defaultMessage: 'Read-only',
    description: 'Option for the default role of people who join a channel later. They can read the channel but not post, react, or upload.',
});

const rows: Row[] = [
    {
        field: 'default_user_restriction',
        label: defineMessage({
            id: 'channel_members_rhs.default_role.members',
            defaultMessage: 'Members',
            description: 'Label of the row in the members panel that sets the default role of regular members who join a channel later.',
        }),
        ariaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.members_aria_label',
            defaultMessage: 'Default role for new members: {role}',
            description: 'Accessible name of the button that sets the default role of regular members who join a channel later. {role} is the currently selected role.',
        }),
        menuAriaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.members_menu_aria_label',
            defaultMessage: 'Choose the default role for new members',
            description: 'Accessible name of the menu for choosing the default role of regular members who join a channel later.',
        }),
        regularRole: defineMessage({
            id: 'channel_members_rhs.default_role.member',
            defaultMessage: 'Member',
            description: 'Option for the default role of regular members who join a channel later. They can post, react, and upload.',
        }),
    },
    {
        field: 'default_guest_restriction',
        label: defineMessage({
            id: 'channel_members_rhs.default_role.guests',
            defaultMessage: 'Guests',
            description: 'Label of the row in the members panel that sets the default role of guests who join a channel later.',
        }),
        ariaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.guests_aria_label',
            defaultMessage: 'Default role for new guests: {role}',
            description: 'Accessible name of the button that sets the default role of guests who join a channel later. {role} is the currently selected role.',
        }),
        menuAriaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.guests_menu_aria_label',
            defaultMessage: 'Choose the default role for new guests',
            description: 'Accessible name of the menu for choosing the default role of guests who join a channel later.',
        }),
        regularRole: defineMessage({
            id: 'channel_members_rhs.default_role.guest',
            defaultMessage: 'Guest',
            description: 'Option for the default role of guests who join a channel later. They can post, react, and upload.',
        }),
    },
];

type Props = {
    channel: Channel;
};

export default function DefaultMemberRole({channel}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');

    const readOnlyMembersEnabled = useSelector((state: GlobalState) => getFeatureFlagValue(state, 'ReadOnlyChannelMembers') === 'true');
    const canManageChannelRoles = useSelector((state: GlobalState) => haveIChannelPermission(state, channel.team_id, channel.id, Permissions.MANAGE_CHANNEL_ROLES));

    const select = useCallback(async (field: DefaultField, readOnly: boolean) => {
        if (saving || (channel[field] === 'read_only') === readOnly) {
            return;
        }

        setSaving(true);
        setError('');
        const result = await dispatch(patchChannel(channel.id, {[field]: readOnly ? 'read_only' : ''}));
        setSaving(false);

        const patchError = (result as {error?: {message?: string}} | undefined)?.error;
        if (patchError) {
            setError(patchError.message || formatMessage({
                id: 'channel_members_rhs.default_role.error',
                defaultMessage: 'The default role could not be saved. Try again.',
                description: 'Error shown in the members panel when changing the default role of people who join a channel later fails.',
            }));
        }
    }, [saving, channel, dispatch, formatMessage]);

    const isOpenOrPrivate = channel.type === Constants.OPEN_CHANNEL || channel.type === Constants.PRIVATE_CHANNEL;
    if (!isOpenOrPrivate || !readOnlyMembersEnabled || !canManageChannelRoles) {
        return null;
    }

    return (
        <div
            className='channel-members-rhs__default-role'
            data-testid='defaultMemberRole'
        >
            <div
                className='channel-members-rhs__default-role-title'
                id='channelMembersRhsDefaultRoleTitle'
            >
                <FormattedMessage
                    id='channel_members_rhs.default_role.title'
                    defaultMessage='Default role for new members'
                    description='Title of the section in the members panel that sets the role people get when they join or are added to the channel later.'
                />
            </div>
            {rows.map((row) => {
                const readOnly = channel[row.field] === 'read_only';
                const currentRole = formatMessage(readOnly ? readOnlyRole : row.regularRole);
                const options = [
                    {readOnly: false, role: row.regularRole},
                    {readOnly: true, role: readOnlyRole},
                ];

                return (
                    <div
                        key={row.field}
                        className='channel-members-rhs__default-role-row'
                    >
                        <span className='channel-members-rhs__default-role-label'>
                            {formatMessage(row.label)}
                        </span>
                        <Menu.Container
                            menuButton={{
                                id: `channelMembersRhsDefaultRole-${row.field}`,
                                dataTestId: `defaultRoleButton-${row.field}`,
                                class: 'channel-members-rhs__default-role-trigger',
                                disabled: saving,
                                'aria-label': formatMessage(row.ariaLabel, {role: currentRole}),
                                children: (
                                    <>
                                        <span>{currentRole}</span>
                                        <ChevronDownIcon
                                            size={12}
                                            aria-hidden='true'
                                        />
                                    </>
                                ),
                            }}
                            menu={{
                                id: `channelMembersRhsDefaultRoleMenu-${row.field}`,
                                'aria-label': formatMessage(row.menuAriaLabel),
                            }}
                        >
                            {options.map((option) => {
                                const checked = option.readOnly === readOnly;
                                return (
                                    <Menu.Item
                                        key={String(option.readOnly)}
                                        id={`channelMembersRhsDefaultRoleOption-${row.field}-${option.readOnly ? 'read-only' : 'default'}`}
                                        role='menuitemradio'
                                        aria-checked={checked}
                                        forceCloseOnSelect={true}
                                        labels={<span>{formatMessage(option.role)}</span>}
                                        trailingElements={checked ? <CheckIcon size={16}/> : undefined}
                                        onClick={() => select(row.field, option.readOnly)}
                                    />
                                );
                            })}
                        </Menu.Container>
                    </div>
                );
            })}
            {error && (
                <div
                    className='channel-members-rhs__default-role-error'
                    role='alert'
                >
                    {error}
                </div>
            )}
            <div className='channel-members-rhs__default-role-help'>
                <FormattedMessage
                    id='channel_members_rhs.default_role.help'
                    defaultMessage='Applies to people who join or are added later. Existing members are unchanged.'
                    description='Helper text under the default role settings in the members panel.'
                />
            </div>
        </div>
    );
}
