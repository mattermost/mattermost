// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useRef, useCallback, useEffect} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {GenericModal} from '@mattermost/components';

import {Permissions} from 'mattermost-redux/constants';
import {getLicense, isTeamPermissionPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';
import {haveISystemPermission, haveITeamPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';

import {isChannelAccessControlEnabled, isTeamMembershipAccessControlEnabled} from 'selectors/general';

import TeamSettings from 'components/team_settings';

import {focusElement} from 'utils/a11y_utils';
import {lazyWithRetry} from 'utils/chunk_load';
import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import type {GlobalState} from 'types/store';

import './team_settings_modal.scss';

const SettingsSidebar = lazyWithRetry(() => import('components/settings_sidebar'));

const SHOW_PANEL_ERROR_STATE_TAB_SWITCH_TIMEOUT = 3000;

type Props = {
    isOpen: boolean;
    onExited: () => void;
    focusOriginElement?: string;
    initialTab?: string;

    // A permission policy to open in the editor on the Permission Policies tab.
    initialPermissionPolicy?: string;

    // Opened while switching to this team: the modal shows once it is the current team.
    forTeamId?: string;
};

const TeamSettingsModal = ({isOpen, onExited, focusOriginElement, initialTab, initialPermissionPolicy, forTeamId}: Props) => {
    const [activeTab, setActiveTab] = useState(initialTab || 'info');
    const [initialPolicy, setInitialPolicy] = useState(initialPermissionPolicy);
    const [show, setShow] = useState(isOpen);
    const [areThereUnsavedChanges, setAreThereUnsavedChanges] = useState(false);
    const [showTabSwitchError, setShowTabSwitchError] = useState(false);
    const [hasBeenWarned, setHasBeenWarned] = useState(false);
    const modalBodyRef = useRef<HTMLDivElement>(null);
    const {formatMessage} = useIntl();

    const teamId = useSelector(getCurrentTeamId);
    const canInviteUsers = useSelector((state: GlobalState) =>
        haveITeamPermission(state, teamId, Permissions.INVITE_USER),
    );
    const abacEnabled = useSelector(isChannelAccessControlEnabled);
    const teamMembershipAbacEnabled = useSelector(isTeamMembershipAccessControlEnabled);
    const isSystemAdmin = useSelector((state: GlobalState) =>
        haveISystemPermission(state, {permission: Permissions.MANAGE_SYSTEM}),
    );
    const hasTeamAccessRulesPermission = useSelector((state: GlobalState) =>
        haveITeamPermission(state, teamId, Permissions.MANAGE_TEAM_ACCESS_RULES),
    );
    const canManageTeamAccessRules = isSystemAdmin || hasTeamAccessRulesPermission;
    const teamPermissionPoliciesEnabled = useSelector(isTeamPermissionPoliciesEnabled);
    const licensed = isMinimumEnterpriseAdvancedLicense(useSelector(getLicense));

    useEffect(() => {
        setShow(isOpen);
    }, [isOpen]);

    const updateTab = useCallback((tab: string) => {
        if (areThereUnsavedChanges) {
            setShowTabSwitchError(true);
            setTimeout(() => {
                setShowTabSwitchError(false);
            }, SHOW_PANEL_ERROR_STATE_TAB_SWITCH_TIMEOUT);
            return;
        }
        setActiveTab(tab);
        setInitialPolicy(undefined);

        if (modalBodyRef.current) {
            modalBodyRef.current.scrollTop = 0;
        }
    }, [areThereUnsavedChanges]);

    const handleHide = useCallback(() => {
        // Prevent modal closing if there are unsaved changes (warn once, then allow)
        if (areThereUnsavedChanges && !hasBeenWarned) {
            setHasBeenWarned(true);
            setShowTabSwitchError(true);
            setTimeout(() => {
                setShowTabSwitchError(false);
            }, SHOW_PANEL_ERROR_STATE_TAB_SWITCH_TIMEOUT);
        } else {
            handleHideConfirm();
        }
    }, [areThereUnsavedChanges, hasBeenWarned]);

    const handleHideConfirm = useCallback(() => {
        setShow(false);
    }, []);

    const handleExited = useCallback(() => {
        // Reset all state
        setActiveTab('info');
        setAreThereUnsavedChanges(false);
        setShowTabSwitchError(false);
        setHasBeenWarned(false);

        // Restore focus
        if (focusOriginElement) {
            focusElement(focusOriginElement, true);
        }

        // Notify parent
        onExited();
    }, [onExited, focusOriginElement]);

    const tabs = [
        {
            name: 'info',
            uiName: formatMessage({id: 'team_settings_modal.infoTab', defaultMessage: 'Info'}),
            icon: 'icon icon-information-outline',
            iconTitle: formatMessage({id: 'generic_icons.info', defaultMessage: 'Info Icon'}),
        },
        {
            name: 'access',
            uiName: formatMessage({id: 'team_settings_modal.accessTab', defaultMessage: 'Access'}),
            icon: 'icon icon-account-multiple-outline',
            iconTitle: formatMessage({id: 'generic_icons.member', defaultMessage: 'Member Icon'}),
            display: canInviteUsers,
        },
        {
            name: 'team_membership',
            uiName: formatMessage({id: 'team_settings_modal.teamMembershipTab', defaultMessage: 'Team Membership'}),
            icon: 'icon icon-iframe-list-outline',
            iconTitle: formatMessage({id: 'generic_icons.team_membership', defaultMessage: 'Team Membership Icon'}),
            display: teamMembershipAbacEnabled && canManageTeamAccessRules,
        },
        {
            name: 'access_policies',
            uiName: formatMessage({id: 'team_settings_modal.accessPoliciesTab', defaultMessage: 'Channel Membership'}),
            icon: 'icon icon-message-check-outline',
            iconTitle: formatMessage({id: 'generic_icons.access_rules', defaultMessage: 'Membership Policy Icon'}),
            display: abacEnabled && canManageTeamAccessRules,
        },
        {
            name: 'permission_policies',
            uiName: formatMessage({id: 'admin.permission_policies.title', defaultMessage: 'Permission Policies'}),
            icon: 'icon icon-shield-outline',
            iconTitle: formatMessage({
                id: 'generic_icons.permission_policies',
                defaultMessage: 'Permission Policies Icon',
                description: 'Accessible title of the shield icon next to the Permission Policies tab in Team Settings.',
            }),

            // The team policy is read through the team membership endpoint, which returns no
            // policy while team membership access control is off: a save from here would then
            // drop the stored membership rule.
            display: teamPermissionPoliciesEnabled && teamMembershipAbacEnabled && licensed && canManageTeamAccessRules,
        },
    ];

    // Resolved on each render: the gates of a requested tab can load after the modal opens.
    const shownTab = tabs.some((tab) => tab.name === activeTab && (tab.display ?? true)) ? activeTab : 'info';

    const modalTitle = formatMessage({id: 'team_settings_modal.title', defaultMessage: 'Team Settings'});

    return (
        <GenericModal
            id='teamSettingsModal'
            ariaLabel={modalTitle}
            className='TeamSettingsModal settings-modal'
            show={show && (!forTeamId || forTeamId === teamId)}
            onHide={handleHide}
            preventClose={areThereUnsavedChanges && !hasBeenWarned}
            onExited={handleExited}
            compassDesign={true}
            modalHeaderText={modalTitle}
            bodyPadding={false}
            modalLocation={'top'}
            enforceFocus={false}
        >
            <div className='TeamSettingsModal__bodyWrapper'>
                <div
                    ref={modalBodyRef}
                    className='settings-table'
                >
                    <div className='settings-links'>
                        <React.Suspense fallback={null}>
                            <SettingsSidebar
                                tabs={tabs}
                                activeTab={shownTab}
                                updateTab={updateTab}
                            />
                        </React.Suspense>
                    </div>
                    <div className='settings-content minimize-settings'>
                        <TeamSettings
                            activeTab={shownTab}
                            areThereUnsavedChanges={areThereUnsavedChanges}
                            setAreThereUnsavedChanges={setAreThereUnsavedChanges}
                            showTabSwitchError={showTabSwitchError}
                            setShowTabSwitchError={setShowTabSwitchError}
                            initialPermissionPolicy={initialPolicy}
                        />
                    </div>
                </div>
            </div>
        </GenericModal>
    );
};

export default TeamSettingsModal;
