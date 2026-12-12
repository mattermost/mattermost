// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ConnectedProps} from 'react-redux';
import {connect} from 'react-redux';

import type {GlobalState} from '@mattermost/types/store';

import {getCustomProfileAttributeFields} from 'mattermost-redux/actions/general';
import {getUserPreferences} from 'mattermost-redux/actions/preferences';
import {addUserToTeam} from 'mattermost-redux/actions/teams';
import {updateUserActive, updateUserAuth, getUser, patchUser, updateUserMfa, getCustomProfileAttributeValues, saveCustomProfileAttribute, uploadProfileImage, setDefaultProfileImage} from 'mattermost-redux/actions/users';
import {Permissions} from 'mattermost-redux/constants';
import {getConfig, getCustomProfileAttributes, getLicense} from 'mattermost-redux/selectors/entities/general';
import {haveISystemPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {setNavigationBlocked} from 'actions/admin_actions';
import {openModal} from 'actions/views/modals';
import {getShowLockedManageUserSettings, getShowManageUserSettings} from 'selectors/admin_console';

import {isEnterpriseLicense, isMinimumProfessionalLicense} from 'utils/license_utils';

import SystemUserDetail from './system_user_detail';

function mapStateToProps(state: GlobalState) {
    const license = getLicense(state);
    const config = getConfig(state);
    const customProfileAttributeEnabled = isEnterpriseLicense(license);
    const customProfileAttributeFields = customProfileAttributeEnabled ? getCustomProfileAttributes(state) : [];

    const showManageUserSettings = getShowManageUserSettings(state);
    const showLockedManageUserSettings = getShowLockedManageUserSettings(state);
    const isSystemAdmin = haveISystemPermission(state, {permission: Permissions.MANAGE_SYSTEM});

    return {
        currentUserId: getCurrentUserId(state),
        mfaEnabled: config?.EnableMultifactorAuthentication === 'true' || false,
        maxFileSize: parseInt(config?.MaxFileSize || '', 10),
        ldapPictureAttributeSet: config?.LdapPictureAttributeSet === 'true',
        customProfileAttributeEnabled,
        customProfileAttributeFields,
        canEditAdminManaged: isSystemAdmin,

        // The server lets only system admins see another user's passkeys.
        showPasskeys: isSystemAdmin && config?.FeatureFlagPasskeys === 'true' && license.IsLicensed === 'true' && isMinimumProfessionalLicense(license),
        showManageUserSettings,
        showLockedManageUserSettings,
    };
}

const mapDispatchToProps = {
    getUser,
    patchUser,
    updateUserAuth,
    updateUserActive,
    updateUserMfa,
    addUserToTeam,
    setNavigationBlocked,
    openModal,
    getUserPreferences,
    getCustomProfileAttributeFields,
    getCustomProfileAttributeValues,
    saveCustomProfileAttribute,
    uploadProfileImage,
    setDefaultProfileImage,
};
const connector = connect(mapStateToProps, mapDispatchToProps);

export type PropsFromRedux = ConnectedProps<typeof connector>;
export default connector(SystemUserDetail);
