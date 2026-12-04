// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Channel, ChannelMemberRestriction, ChannelMembership} from '@mattermost/types/channels';
import type {TeamMembership} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import * as UserUtils from 'mattermost-redux/utils/user_utils';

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

export type Role = 'system_admin' | 'team_admin' | 'team_user' | 'channel_admin' | 'channel_user' | 'channel_read_only' | 'shared_member' | 'guest';

export default class UserGridRoleDropdown extends React.PureComponent<Props> {
    private getDropDownOptions = () => {
        if (this.props.scope === 'team') {
            return {
                makeAdmin: Utils.localizeMessage({id: 'team_members_dropdown.makeAdmin', defaultMessage: 'Make Team Admin'}),
                makeMember: Utils.localizeMessage({id: 'team_members_dropdown.makeMember', defaultMessage: 'Make Team Member'}),
            };
        }

        return {
            makeAdmin: Utils.localizeMessage({id: 'channel_members_dropdown.make_channel_admin', defaultMessage: 'Make Channel Admin'}),
            makeMember: Utils.localizeMessage({id: 'channel_members_dropdown.make_channel_member', defaultMessage: 'Make Channel Member'}),
        };
    };

    private getCurrentRole = (): Role => {
        const {user, membership, scope} = this.props;

        if (user.roles.includes('system_admin')) {
            return 'system_admin';
        } else if (membership) {
            if (scope === 'team') {
                if (user.remote_id) {
                    return 'shared_member';
                } else if (membership.scheme_admin) {
                    return 'team_admin';
                } else if (membership.scheme_user) {
                    return 'team_user';
                }
            }

            if (scope === 'channel') {
                if (user.remote_id) {
                    return 'shared_member';
                } else if (membership.scheme_admin) {
                    return 'channel_admin';
                } else if ((membership as BaseMembership).scheme_restriction === 'read_only') {
                    return 'channel_read_only';
                } else if (membership.scheme_user) {
                    return 'channel_user';
                }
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
        case 'channel_admin':
            return Utils.localizeMessage({id: 'admin.user_grid.channel_admin', defaultMessage: 'Channel Admin'});
        case 'shared_member':
            return Utils.localizeMessage({id: 'admin.user_grid.shared_member', defaultMessage: 'Shared Member'});
        case 'channel_read_only':
            return Utils.localizeMessage({id: 'admin.user_grid.channel_read_only', defaultMessage: 'Read-only', description: 'Role label for a channel member who can read the channel but not post, react, or upload; shown in admin console member tables, role dropdowns, and the Role filter.'});
        case 'team_user':
        case 'channel_user':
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
            ...(this.props.scope === 'channel' ? {scheme_restriction: '' as const} : {}),
        });
    };

    private handleMakeUser = () => {
        this.props.handleUpdateMembership({
            user_id: this.props.user.id,
            scheme_admin: false,
            scheme_user: true,
            ...(this.props.scope === 'channel' ? {scheme_restriction: '' as const} : {}),
        });
    };

    private handleMakeReadOnly = () => {
        this.props.handleUpdateMembership({
            user_id: this.props.user.id,
            scheme_admin: false,
            scheme_user: Boolean(this.props.membership?.scheme_user),
            scheme_restriction: 'read_only',
        });
    };

    private handleRemoveReadOnly = () => {
        this.props.handleUpdateMembership({
            user_id: this.props.user.id,
            scheme_admin: false,
            scheme_user: Boolean(this.props.membership?.scheme_user),
            scheme_restriction: '',
        });
    };

    private getAriaLabel = () => {
        const {scope} = this.props;
        if (scope === 'team') {
            return Utils.localizeMessage({id: 'team_members_dropdown.menuAriaLabel', defaultMessage: 'Change the role of a team member'});
        }
        return Utils.localizeMessage({id: 'channel_members_dropdown.menuAriaLabel', defaultMessage: 'Change the role of channel member'});
    };

    public render = (): React.ReactNode => {
        if (!this.props.membership) {
            return null;
        }

        const {user, isDisabled} = this.props;

        const {makeAdmin, makeMember} = this.getDropDownOptions();
        const currentRole = this.getCurrentRole();
        const localizedRole = this.getLocalizedRole(currentRole);
        const ariaLabel = this.getAriaLabel();

        if (currentRole === 'shared_member') {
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
                            {localizedRole}
                            <i className='shared-user-icon icon-circle-multiple-outline'/>
                        </span>
                    </WithTooltip>
                </div>
            );
        }

        const isChannelGuest = this.props.scope === 'channel' && UserUtils.isGuest(user.roles);
        const canMakeReadOnly = Boolean(this.props.readOnlyMembersEnabled);
        const guestDropdownEnabled = currentRole === 'guest' && isChannelGuest && canMakeReadOnly && Boolean(this.props.channel?.default_guest_restriction === 'read_only');
        const dropdownEnabled = guestDropdownEnabled || !['system_admin', 'guest'].includes(currentRole);
        const isReadOnly = currentRole === 'channel_read_only';
        const showMakeAdmin = ['channel_user', 'team_user'].includes(currentRole) || (isReadOnly && !isChannelGuest);
        const showMakeMember = ['channel_admin', 'team_admin'].includes(currentRole) || (isReadOnly && !isChannelGuest);
        const showMakeReadOnly = canMakeReadOnly && (
            (currentRole === 'channel_user' && Boolean(this.props.channel?.default_user_restriction === 'read_only')) ||
            guestDropdownEnabled
        );
        const showRemoveReadOnly = isReadOnly && isChannelGuest;

        if (!dropdownEnabled) {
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
                <Menu ariaLabel={ariaLabel}>
                    <Menu.ItemAction
                        show={showMakeAdmin}
                        onClick={this.handleMakeAdmin}
                        text={makeAdmin}
                    />
                    <Menu.ItemAction
                        show={showMakeMember}
                        onClick={this.handleMakeUser}
                        text={makeMember}
                    />
                    <Menu.ItemAction
                        show={showMakeReadOnly}
                        onClick={this.handleMakeReadOnly}
                        text={Utils.localizeMessage({id: 'channel_members_dropdown.make_channel_read_only', defaultMessage: 'Make read-only', description: 'Menu option in a channel member role dropdown that stops the member from posting, reacting, or uploading while still letting them read the channel.'})}
                    />
                    <Menu.ItemAction
                        show={showRemoveReadOnly}
                        onClick={this.handleRemoveReadOnly}
                        text={Utils.localizeMessage({id: 'channel_members_dropdown.remove_read_only', defaultMessage: 'Remove read-only', description: 'Menu option in a channel member role dropdown that lets a read-only member post, react, and upload again.'})}
                    />
                </Menu>
            </MenuWrapper>
        );
    };
}
