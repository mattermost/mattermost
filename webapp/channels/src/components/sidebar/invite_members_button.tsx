// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {useIntl, FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import {Permissions} from 'mattermost-redux/constants';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';

import InvitationModal from 'components/invitation_modal';
import {useInviteCapability} from 'components/invitation_modal/invite_capability';
import TeamPermissionGate from 'components/permissions_gates/team_permission_gate';
import ToggleModalButton from 'components/toggle_modal_button';

import {ModalIdentifiers} from 'utils/constants';

type Props = {
    className?: string;
};

const InviteMembersButton = (props: Props): JSX.Element | null => {
    const intl = useIntl();
    const currentTeamId = useSelector(getCurrentTeamId);
    const {mode} = useInviteCapability();

    if (!currentTeamId || mode === 'none') {
        return null;
    }

    const guestsOnly = mode === 'guests';
    const label = guestsOnly ? intl.formatMessage({
        id: 'sidebar_left.inviteGuests',
        defaultMessage: 'Invite Guests',
        description: 'Button at the bottom of the channel sidebar that opens the invite dialog, shown when the user can invite guests but cannot add members.',
    }) : intl.formatMessage({
        id: 'sidebar_left.inviteMembers',
        defaultMessage: 'Invite Members',
    });

    return (
        <TeamPermissionGate
            teamId={currentTeamId}
            permissions={[Permissions.ADD_USER_TO_TEAM, Permissions.INVITE_GUEST]}
        >
            <ToggleModalButton
                ariaLabel={label}
                id='inviteMembersButton'
                className={`intro-links color--link cursor--pointer${props.className ? ` ${props.className}` : ''}`}
                modalId={ModalIdentifiers.INVITATION}
                dialogType={InvitationModal}
                dialogProps={{focusOriginElement: 'inviteMembersButton'}}
            >
                <div
                    className='SidebarChannelNavigator__inviteMembersLhsButton'
                    aria-label={label}
                >
                    <i
                        className='icon-plus-box'
                        aria-hidden='true'
                    />
                    {guestsOnly ? (
                        <FormattedMessage
                            id='sidebar_left.inviteGuests'
                            defaultMessage='Invite Guests'
                            description='Button at the bottom of the channel sidebar that opens the invite dialog, shown when the user can invite guests but cannot add members.'
                        />
                    ) : (
                        <FormattedMessage
                            id='sidebar_left.inviteMembers'
                            defaultMessage='Invite Members'
                        />
                    )}
                </div>
            </ToggleModalButton>
        </TeamPermissionGate>
    );
};

export default InviteMembersButton;
