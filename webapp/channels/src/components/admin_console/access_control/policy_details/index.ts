// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {
    getAccessControlPolicy as fetchPolicy,
    createAccessControlPolicy as createPolicy,
    deleteAccessControlPolicy as deletePolicy,
    searchAccessControlPolicyChannels as searchChannels,
    assignChannelsToAccessControlPolicy,
    unassignChannelsFromAccessControlPolicy,
    updateAccessControlPoliciesActive,
} from 'mattermost-redux/actions/access_control';
import {createJob} from 'mattermost-redux/actions/jobs';
import {getTeam} from 'mattermost-redux/actions/teams';
import {getAccessControlSettings, getAccessControlPolicy as getPolicy} from 'mattermost-redux/selectors/entities/access_control';

import {setNavigationBlocked} from 'actions/admin_actions';

import type {GlobalState} from 'types/store';

import PolicyDetails from './policy_details';

type OwnProps = {
    match: {
        params: {
            policy_id: string;
        };
    };
};

function mapStateToProps(state: GlobalState, ownProps: OwnProps) {
    const policyId = ownProps.match.params.policy_id;
    const policy = getPolicy(state, policyId);
    const config = getAccessControlSettings(state);
    return {
        policy,
        policyId,
        accessControlSettings: config,
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators(
            {
                fetchPolicy,
                createPolicy,
                deletePolicy,
                searchChannels,
                assignChannelsToAccessControlPolicy,
                unassignChannelsFromAccessControlPolicy,
                setNavigationBlocked,
                createJob,
                updateAccessControlPoliciesActive,
                getTeam,
            },
            dispatch,
        ),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(PolicyDetails);
