// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {doPostActionWithCookie} from 'mattermost-redux/actions/posts';
import {getCurrentRelativeTeamUrl} from 'mattermost-redux/selectors/entities/teams';

import {openModal} from 'actions/views/modals';
import {getExternalImageBlockingConfig} from 'selectors/general';

import type {GlobalState} from 'types/store';

import MessageAttachment from './message_attachment';

function mapStateToProps(state: GlobalState) {
    const {blockExternalImages, siteURL} = getExternalImageBlockingConfig(state);
    return {
        blockExternalImages,
        currentRelativeTeamUrl: getCurrentRelativeTeamUrl(state),
        siteURL,
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: {
            ...bindActionCreators({
                doPostActionWithCookie, openModal,
            }, dispatch),
        },
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(MessageAttachment);
