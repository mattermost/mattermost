// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel, ChannelMemberRestriction, ChannelMembership} from '@mattermost/types/channels';
import type {TeamMembership} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import * as UserUtils from 'mattermost-redux/utils/user_utils';

import ChannelRoleMenu from 'components/channel_role_menu';
import type {ChannelRoleMenuItem} from 'components/channel_role_menu';
import {
    getChannelRole,
    getMembershipUpdate,
    getRoleOptions,
    roleHints,
    roleLabels,
    roleMenuMessages,
    unavailableReasons,
} from 'components/channel_role_menu/channel_roles';
import type {ChannelRole} from 'components/channel_role_menu/channel_roles';
import DropdownIcon from 'components/widgets/icons/fa_dropdown_icon';
import Menu from 'components/widgets/menu/menu';
import MenuWrapper from 'components/widgets/menu/menu_wrapper';

import * as Utils from 'utils/utils';

export type BaseMembership = {
    user_id: string;
    scheme_user: boolean;
    scheme_admin: boolean;
    scheme_restriction?: ChannelMemberRestriction;
};

type Props = {
    user: UserProfile;
    membership?: BaseMembership | TeamMembership | ChannelMembership;
    scope: 'team' | 'channel';
    channel?: Channel;
    handleUpdateMembership: (membership: BaseMembership) => void;
    isDisabled?: boolean;
    readOnlyMembersEnabled?: boolean;
};

export type Role = 'system_admin' | 'team_admin' | 'team_user' | 'shared_member' | 'guest';

function SharedMemberRole({label}: {label: React.ReactNode}) {
    return (
        <div className='more-modal__shared-actions'>
            <WithTooltip
                title={
                    <FormattedMessage
                        id='shared_user_indicator.tooltip'
                        defaultMessage='From trusted organizations'
                    />
                }
            >
                <span>
                    {label}
                    <i className='shared-user-icon icon-circle-multiple-outline'/>
                </span>
            </WithTooltip>
        </div>
    );
}

type ChannelRoleDropdownProps = {
    user: UserProfile;
    membership: BaseMembership | ChannelMembership;
    channel?: Channel;
    isDisabled?: boolean;
    readOnlyMembersEnabled?: boolean;
    handleUpdateMembership: (membership: BaseMembership) => void;
};

function ChannelRoleDropdown({user, membership, channel, isDisabled, readOnlyMembersEnabled, handleUpdateMembership}: ChannelRoleDropdownProps) {
    const {formatMessage} = useIntl();

    if (user.roles.includes('system_admin')) {
        return (
            <FormattedMessage
                id='admin.user_grid.system_admin'
                defaultMessage='System Admin'
            />
        );
    }

    if (user.remote_id) {
        return (
            <SharedMemberRole
                label={(
                    <FormattedMessage
                        id='admin.user_grid.shared_member'
                        defaultMessage='Shared Member'
                    />
                )}
            />
        );
    }

    const isGuest = UserUtils.isGuest(user.roles);

    // Pending edits keep the roles string of the saved membership, so only the scheme fields describe the current choice.
    const currentRole = getChannelRole({scheme_admin: membership.scheme_admin, scheme_restriction: membership.scheme_restriction}, isGuest);
    const currentLabel = formatMessage(roleLabels[currentRole]);

    const options = getRoleOptions({
        isGuest,
        currentRole,
        defaultRestriction: isGuest ? channel?.default_guest_restriction : channel?.default_user_restriction,
        restrictionsEnabled: Boolean(readOnlyMembersEnabled),
    });

    if (options.length < 2) {
        return <>{currentLabel}</>;
    }

    const items: ChannelRoleMenuItem[] = options.map((option) => {
        let hint;
        if (option.unavailable) {
            const reasons = isGuest ? unavailableReasons.guests : unavailableReasons.members;
            hint = formatMessage(reasons[option.role as 'commenter' | 'read_only']);
        } else {
            hint = formatMessage(roleHints[option.role]);
        }

        return {...option, hint};
    });

    const handleSelect = async (role: ChannelRole) => {
        const {schemeUser, schemeAdmin, restriction} = getMembershipUpdate(role, membership);
        handleUpdateMembership({
            user_id: user.id,
            scheme_user: schemeUser,
            scheme_admin: schemeAdmin,
            scheme_restriction: restriction,
        });
        return undefined;
    };

    return (
        <ChannelRoleMenu
            id={`userGridRoleDropdown_${user.username}`}
            value={currentRole}
            items={items}
            disabled={isDisabled}
            triggerAriaLabel={formatMessage(roleMenuMessages.triggerAriaLabel, {name: user.username, role: currentLabel})}
            menuAriaLabel={formatMessage(roleMenuMessages.menuAriaLabel, {name: user.username})}
            onSelect={handleSelect}
        />
    );
}

export default class UserGridRoleDropdown extends React.PureComponent<Props> {
    private getCurrentRole = (): Role => {
        const {user, membership} = this.props;

        if (user.roles.includes('system_admin')) {
            return 'system_admin';
        } else if (membership) {
            if (user.remote_id) {
                return 'shared_member';
            } else if (membership.scheme_admin) {
                return 'team_admin';
            } else if (membership.scheme_user) {
                return 'team_user';
            }
        }

        return 'guest';
    };

    private getLocalizedRole = (role: Role) => {
        switch (role) {
        case 'system_admin':
            return Utils.localizeMessage({id: 'admin.user_grid.system_admin', defaultMessage: 'System Admin'});
        case 'team_admin':
            return Utils.localizeMessage({id: 'admin.user_grid.team_admin', defaultMessage: 'Team Admin'});
        case 'shared_member':
            return Utils.localizeMessage({id: 'admin.user_grid.shared_member', defaultMessage: 'Shared Member'});
        case 'team_user':
            return Utils.localizeMessage({id: 'admin.group_teams_and_channels_row.member', defaultMessage: 'Member'});
        default:
            return Utils.localizeMessage({id: 'admin.user_grid.guest', defaultMessage: 'Guest'});
        }
    };

    private handleMakeAdmin = () => {
        this.props.handleUpdateMembership({
            user_id: this.props.user.id,
            scheme_admin: true,
            scheme_user: true,
        });
    };

    private handleMakeUser = () => {
        this.props.handleUpdateMembership({
            user_id: this.props.user.id,
            scheme_admin: false,
            scheme_user: true,
        });
    };

    private renderTeamDropdown = (): React.ReactNode => {
        const {user, isDisabled} = this.props;

        const currentRole = this.getCurrentRole();
        const localizedRole = this.getLocalizedRole(currentRole);

        if (currentRole === 'shared_member') {
            return <SharedMemberRole label={localizedRole}/>;
        }

        if (currentRole === 'system_admin' || currentRole === 'guest') {
            return localizedRole;
        }

        return (
            <MenuWrapper
                isDisabled={isDisabled}
            >
                <button
                    id={`userGridRoleDropdown_${user.username}`}
                    className='dropdown-toggle theme color--link style--none'
                    type='button'
                    aria-expanded='true'
                >
                    <span>{localizedRole} </span>
                    <DropdownIcon/>
                </button>
                <Menu ariaLabel={Utils.localizeMessage({id: 'team_members_dropdown.menuAriaLabel', defaultMessage: 'Change the role of a team member'})}>
                    <Menu.ItemAction
                        show={currentRole === 'team_user'}
                        onClick={this.handleMakeAdmin}
                        text={Utils.localizeMessage({id: 'team_members_dropdown.makeAdmin', defaultMessage: 'Make Team Admin'})}
                    />
                    <Menu.ItemAction
                        show={currentRole === 'team_admin'}
                        onClick={this.handleMakeUser}
                        text={Utils.localizeMessage({id: 'team_members_dropdown.makeMember', defaultMessage: 'Make Team Member'})}
                    />
                </Menu>
            </MenuWrapper>
        );
    };

    public render = (): React.ReactNode => {
        const {membership, scope, user, channel, isDisabled, readOnlyMembersEnabled, handleUpdateMembership} = this.props;

        if (!membership) {
            return null;
        }

        if (scope === 'channel') {
            return (
                <ChannelRoleDropdown
                    user={user}
                    membership={membership as BaseMembership | ChannelMembership}
                    channel={channel}
                    isDisabled={isDisabled}
                    readOnlyMembersEnabled={readOnlyMembersEnabled}
                    handleUpdateMembership={handleUpdateMembership}
                />
            );
        }

        return this.renderTeamDropdown();
    };
}
