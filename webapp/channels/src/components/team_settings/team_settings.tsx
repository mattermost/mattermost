// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Team} from '@mattermost/types/teams';

import AccessPoliciesTab from './team_access_policies_tab';
import AccessTab from './team_access_tab';
import InfoTab from './team_info_tab';
import TeamMembershipTab from './team_membership_tab';
import TeamPermissionPoliciesTab from './team_permission_policies_tab';

type Props = {
    activeTab: string;
    areThereUnsavedChanges: boolean;
    showTabSwitchError: boolean;
    setAreThereUnsavedChanges: (unsaved: boolean) => void;
    setShowTabSwitchError: (error: boolean) => void;
    team?: Team;
    initialPermissionPolicy?: string;
};

const TeamSettings = ({
    activeTab = '',
    team,
    areThereUnsavedChanges,
    showTabSwitchError,
    setAreThereUnsavedChanges,
    setShowTabSwitchError,
    initialPermissionPolicy,
}: Props) => {
    if (!team) {
        return null;
    }

    let result;
    switch (activeTab) {
    case 'info':
        result = (
            <InfoTab
                team={team}
                areThereUnsavedChanges={areThereUnsavedChanges}
                setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                showTabSwitchError={showTabSwitchError}
                setShowTabSwitchError={setShowTabSwitchError}
            />
        );
        break;
    case 'access':
        result = (
            <AccessTab
                team={team}
                areThereUnsavedChanges={areThereUnsavedChanges}
                setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                showTabSwitchError={showTabSwitchError}
                setShowTabSwitchError={setShowTabSwitchError}
            />
        );
        break;
    case 'team_membership':
        result = (
            <TeamMembershipTab
                team={team}
                areThereUnsavedChanges={areThereUnsavedChanges}
                setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                showTabSwitchError={showTabSwitchError}
                setShowTabSwitchError={setShowTabSwitchError}
            />
        );
        break;
    case 'access_policies':
        result = (
            <AccessPoliciesTab
                team={team}
                areThereUnsavedChanges={areThereUnsavedChanges}
                setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                showTabSwitchError={showTabSwitchError}
                setShowTabSwitchError={setShowTabSwitchError}
            />
        );
        break;
    case 'permission_policies':
        result = (
            <TeamPermissionPoliciesTab
                team={team}
                setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                showTabSwitchError={showTabSwitchError}
                initialRuleName={initialPermissionPolicy}
            />
        );
        break;
    default:
        result = (
            <div/>
        );
        break;
    }

    return result;
};

export default TeamSettings;
