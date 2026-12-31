// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {
    getAccessControlPolicy as fetchPolicy,
    createAccessControlPolicy as createPolicy,
    deleteAccessControlPolicy as deletePolicy,
} from 'mattermost-redux/actions/access_control';
import {getAccessControlSettings, getAccessControlPolicy as getPolicy} from 'mattermost-redux/selectors/entities/access_control';
import {getFeatureFlagValue} from 'mattermost-redux/selectors/entities/general';

import {setNavigationBlocked} from 'actions/admin_actions';

import type {GlobalState} from 'types/store';

import ScopedConfigurationDetails from './scoped_configuration_details';

type OwnProps = {
    match: {
        params: {
            policy_id?: string;
            setting_key?: string;
        };
    };
};

function mapStateToProps(state: GlobalState, ownProps: OwnProps) {
    const policyId = ownProps.match.params.policy_id;
    const prefillSettingKey = ownProps.match.params.setting_key ? decodeURIComponent(ownProps.match.params.setting_key) : undefined;
    const policy = policyId ? getPolicy(state, policyId) : undefined;
    const config = getAccessControlSettings(state);
    return {
        policy,
        policyId,
        prefillSettingKey,
        accessControlSettings: config,
        sessionAttributesEnabled: getFeatureFlagValue(state, 'SessionAttributes') === 'true',
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            fetchPolicy,
            createPolicy,
            deletePolicy,
            setNavigationBlocked,
        }, dispatch),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(ScopedConfigurationDetails);
