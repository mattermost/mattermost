// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import {getMyTeams} from 'mattermost-redux/selectors/entities/teams';

import {setUnreadFilterEnabled} from 'actions/views/channel_sidebar';
import {setBoardsShownInChannels} from 'actions/views/product_rail';
import {isUnreadFilterEnabled} from 'selectors/views/channel_sidebar';
import {areBoardsShownInChannels, getProductRailSection} from 'selectors/views/product_rail';

import type {GlobalState} from 'types/store';

import ChannelFilter from './channel_filter';

function mapStateToProps(state: GlobalState) {
    const teams = getMyTeams(state);

    return {
        hasMultipleTeams: teams && teams.length > 1,
        unreadFilterEnabled: isUnreadFilterEnabled(state),
        productRailSection: getProductRailSection(state),
        boardsShownInChannels: areBoardsShownInChannels(state),
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators(
            {
                setUnreadFilterEnabled,
                setBoardsShownInChannels,
            },
            dispatch,
        ),
    };
}

export default connect(mapStateToProps, mapDispatchToProps)(ChannelFilter);
