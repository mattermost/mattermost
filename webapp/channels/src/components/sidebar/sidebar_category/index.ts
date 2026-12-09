// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {connect} from 'react-redux';
import {bindActionCreators} from 'redux';
import type {Dispatch} from 'redux';

import type {ChannelCategory} from '@mattermost/types/channel_categories';

import {setCategoryCollapsed, setCategorySorting} from 'mattermost-redux/actions/channel_categories';
import {savePreferences} from 'mattermost-redux/actions/preferences';
import {isSpaceChannel} from 'mattermost-redux/selectors/entities/spaces';
import {getCurrentUser, getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {isAdmin} from 'mattermost-redux/utils/user_utils';

import {getCategoryIdsHiddenByProductRail, getDraggingState, makeGetSidebarItemsForCategory} from 'selectors/views/channel_sidebar';
import {getProductRailFilter} from 'selectors/views/product_rail';

import {DraggingStateTypes} from 'utils/constants';

import type {GlobalState} from 'types/store';

import SidebarCategory from './sidebar_category';

type OwnProps = {
    category: ChannelCategory;
};

function makeMapStateToProps() {
    const getItemsForCategory = makeGetSidebarItemsForCategory();

    return (state: GlobalState, ownProps: OwnProps) => {
        const items = getItemsForCategory(state, ownProps.category);
        const draggingState = getDraggingState(state);

        // A channel can join a space by being dropped on its row, one at a time, while a space or a direct message can't.
        const {multiSelectedChannelIds} = state.views.channelSidebar;
        const isMultiDrag = multiSelectedChannelIds.length > 1 && multiSelectedChannelIds.includes(draggingState.id ?? '');
        const canCombineDrag = Boolean(draggingState.state) &&
            draggingState.type === DraggingStateTypes.CHANNEL &&
            Boolean(draggingState.id) &&
            !isMultiDrag &&
            !isSpaceChannel(state, draggingState.id!);

        // Hidden while the product rail's Channels or Boards section leaves it with nothing to show.
        const hiddenByProductRail = getCategoryIdsHiddenByProductRail(state).has(ownProps.category.id);

        return {
            items,
            canCombineDrag,
            hiddenByProductRail,
            channelKind: getProductRailFilter(state) === 'boards' ? 'board' as const : 'channel' as const,
            draggingState,
            currentUserId: getCurrentUserId(state),
            isAdmin: isAdmin(getCurrentUser(state).roles),
        };
    };
}

function mapDispatchToProps(dispatch: Dispatch) {
    return {
        actions: bindActionCreators({
            setCategoryCollapsed,
            setCategorySorting,
            savePreferences,
        }, dispatch),
    };
}

export default connect(makeMapStateToProps, mapDispatchToProps)(SidebarCategory);
