// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useState} from 'react';
import {FormattedMessage, defineMessage, defineMessages, useIntl} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {Divider} from '@mattermost/compass-ui/components/divider';
import type {Channel, ChannelMemberRestriction} from '@mattermost/types/channels';

import {patchChannel} from 'mattermost-redux/actions/channels';
import {Permissions} from 'mattermost-redux/constants';
import {getFeatureFlagValue} from 'mattermost-redux/selectors/entities/general';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';

import ChannelRoleMenu from 'components/channel_role_menu';
import type {ChannelRoleMenuItem} from 'components/channel_role_menu';
import {isLessRestrictive, restrictionForRole, roleForRestriction, roleLabels} from 'components/channel_role_menu/channel_roles';
import type {ChannelRole} from 'components/channel_role_menu/channel_roles';

import {Constants} from 'utils/constants';

import type {GlobalState} from 'types/store';

import './default_member_role.scss';

type DefaultField = 'default_user_restriction' | 'default_guest_restriction';

type Row = {
    field: DefaultField;
    regularRole: 'member' | 'guest';
    label: MessageDescriptor;
    subtitle: MessageDescriptor;
    triggerAriaLabel: MessageDescriptor;
    menuAriaLabel: MessageDescriptor;
    lessRestrictiveWarning: MessageDescriptor;

    /** Members of a private channel can't rejoin themselves, so the warning only mentions being added again. */
    privateLessRestrictiveWarning?: MessageDescriptor;
};

const messages = defineMessages({
    title: {
        id: 'channel_members_rhs.default_role.section_title',
        defaultMessage: 'When people join',
        description: 'Title of the section in the members panel that sets the role people get when they join or are added to the channel later.',
    },
    posterHint: {
        id: 'channel_members_rhs.default_role.poster.hint',
        defaultMessage: 'New channel members can post',
        description: 'One-line description of the Poster option for the default role of people who join a channel later.',
    },
    commenterHint: {
        id: 'channel_members_rhs.default_role.commenter.hint',
        defaultMessage: 'New channel members can reply in threads and react to posts, but not start threads',
        description: 'One-line description of the Commenter option for the default role of people who join a channel later.',
    },
    readOnlyHint: {
        id: 'channel_members_rhs.default_role.read_only.hint',
        defaultMessage: 'New channel members can read but not post',
        description: 'One-line description of the Read-only option for the default role of people who join a channel later.',
    },
    saveError: {
        id: 'channel_members_rhs.default_role.error',
        defaultMessage: 'The default role could not be saved. Try again.',
        description: 'Error shown in the members panel when changing the default role of people who join a channel later fails.',
    },
});

const rows: Row[] = [
    {
        field: 'default_user_restriction',
        regularRole: 'member',
        label: defineMessage({
            id: 'channel_members_rhs.default_role.new_members',
            defaultMessage: 'New members',
            description: 'Label of the row in the members panel that sets the default role of regular members who join a channel later.',
        }),
        subtitle: defineMessage({
            id: 'channel_members_rhs.default_role.members_subtitle',
            defaultMessage: 'Default role for users who join or are added',
            description: 'Subtitle of the row that sets the default role of new members, explaining when the default applies.',
        }),
        triggerAriaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.members_aria_label',
            defaultMessage: 'Default role for new members: {role}',
            description: 'Accessible name of the button that sets the default role of regular members who join a channel later. {role} is the currently selected role.',
        }),
        menuAriaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.members_menu_aria_label',
            defaultMessage: 'Choose the default role for new members',
            description: 'Accessible name of the menu for choosing the default role of regular members who join a channel later.',
        }),
        lessRestrictiveWarning: defineMessage({
            id: 'channel_members_rhs.default_role.members_warning',
            defaultMessage: 'Members who leave and rejoin or are re-added get this role',
            description: 'Warning under a default role option that is less restrictive than the current default for members of a public channel: existing members get it when they leave and rejoin or are removed and added again.',
        }),
        privateLessRestrictiveWarning: defineMessage({
            id: 'channel_members_rhs.default_role.members_warning_private',
            defaultMessage: 'Members who are removed and added again get this role',
            description: 'Warning under a default role option that is less restrictive than the current default for members of a private channel: existing members get it when they are removed and added again, since members cannot join a private channel themselves.',
        }),
    },
    {
        field: 'default_guest_restriction',
        regularRole: 'guest',
        label: defineMessage({
            id: 'channel_members_rhs.default_role.new_guests',
            defaultMessage: 'New guests',
            description: 'Label of the row in the members panel that sets the default role of guests who join a channel later.',
        }),
        subtitle: defineMessage({
            id: 'channel_members_rhs.default_role.guests_subtitle',
            defaultMessage: 'Default role for guests who are added',
            description: 'Subtitle of the row that sets the default role of new guests, explaining when the default applies.',
        }),
        triggerAriaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.guests_aria_label',
            defaultMessage: 'Default role for new guests: {role}',
            description: 'Accessible name of the button that sets the default role of guests who join a channel later. {role} is the currently selected role.',
        }),
        menuAriaLabel: defineMessage({
            id: 'channel_members_rhs.default_role.guests_menu_aria_label',
            defaultMessage: 'Choose the default role for new guests',
            description: 'Accessible name of the menu for choosing the default role of guests who join a channel later.',
        }),
        lessRestrictiveWarning: defineMessage({
            id: 'channel_members_rhs.default_role.guests_warning',
            defaultMessage: 'Guests who are removed and added again get this role',
            description: 'Warning under a default role option that is less restrictive than the current default for guests: existing guests get it when they are removed and added again, since guests cannot join a channel themselves.',
        }),
    },
];

type Props = {
    channel: Channel;
};

export default function DefaultMemberRole({channel}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    const restrictionsEnabled = useSelector((state: GlobalState) => getFeatureFlagValue(state, 'ReadOnlyChannelMembers') === 'true');
    const canManageChannelRoles = useSelector((state: GlobalState) => haveIChannelPermission(state, channel.team_id, channel.id, Permissions.MANAGE_CHANNEL_ROLES));

    const [saving, setSaving] = useState(false);

    const select = useCallback(async (field: DefaultField, role: ChannelRole): Promise<string | undefined> => {
        const restriction: ChannelMemberRestriction = restrictionForRole(role);
        if (saving || (channel[field] || '') === restriction) {
            return undefined;
        }

        setSaving(true);
        const result = await dispatch(patchChannel(channel.id, {[field]: restriction}));
        setSaving(false);

        const patchError = (result as {error?: {message?: string}} | undefined)?.error;
        if (patchError) {
            return patchError.message || formatMessage(messages.saveError);
        }
        return undefined;
    }, [saving, channel, dispatch, formatMessage]);

    const isPrivate = channel.type === Constants.PRIVATE_CHANNEL;

    const menuRows = useMemo(() => rows.map((row) => {
        const current = roleForRestriction(channel[row.field]) ?? row.regularRole;
        const options: Array<{role: ChannelRole; hint: MessageDescriptor}> = [
            {role: row.regularRole, hint: messages.posterHint},
            {role: 'commenter', hint: messages.commenterHint},
            {role: 'read_only', hint: messages.readOnlyHint},
        ];
        const warning = (isPrivate && row.privateLessRestrictiveWarning) || row.lessRestrictiveWarning;
        const items: ChannelRoleMenuItem[] = options.map(({role, hint}) => ({
            role,
            hint: formatMessage(hint),
            selected: current === role,
            warning: isLessRestrictive(role, current) ? formatMessage(warning) : undefined,
        }));
        return {row, current, items};
    }), [channel, isPrivate, formatMessage]);

    const isOpenOrPrivate = channel.type === Constants.OPEN_CHANNEL || channel.type === Constants.PRIVATE_CHANNEL;
    if (!isOpenOrPrivate || !restrictionsEnabled) {
        return null;
    }

    return (
        <>
            <section
                className='DefaultMemberRole'
                aria-labelledby='channelMembersRhsDefaultRoleTitle'
                data-testid='defaultMemberRole'
            >
                <h3
                    className='DefaultMemberRole__title'
                    id='channelMembersRhsDefaultRoleTitle'
                >
                    <FormattedMessage {...messages.title}/>
                </h3>
                {menuRows.map(({row, current, items}) => {
                    const currentLabel = formatMessage(roleLabels[current]);

                    return (
                        <div
                            key={row.field}
                            className='DefaultMemberRole__row'
                        >
                            <div className='DefaultMemberRole__text'>
                                <span className='DefaultMemberRole__label'>
                                    <FormattedMessage {...row.label}/>
                                </span>
                                <span className='DefaultMemberRole__subtitle'>
                                    <FormattedMessage {...row.subtitle}/>
                                </span>
                            </div>
                            {canManageChannelRoles ? (
                                <ChannelRoleMenu
                                    id={`channelMembersRhsDefaultRole-${row.field}`}
                                    value={current}
                                    items={items}
                                    triggerAriaLabel={formatMessage(row.triggerAriaLabel, {role: currentLabel})}
                                    menuAriaLabel={formatMessage(row.menuAriaLabel)}
                                    onSelect={(role) => select(row.field, role)}
                                />
                            ) : (
                                <span
                                    className='DefaultMemberRole__value'
                                    data-testid={`defaultRoleValue-${row.field}`}
                                >
                                    {currentLabel}
                                </span>
                            )}
                        </div>
                    );
                })}
            </section>
            <Divider/>
        </>
    );
}
