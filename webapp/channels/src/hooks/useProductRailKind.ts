// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {getProductRailFilter} from 'selectors/views/product_rail';

import type {ListKind} from 'utils/channel_kind';

import type {GlobalState} from 'types/store';

/**
 * The kind the channel sidebar is narrowed to by the product rail ('board' on the Boards item,
 * otherwise 'channel'), for sidebar text that names the list as a whole rather than one channel.
 * It picks the message from a ListKindMessages entry, as useChannelKind does for a single channel.
 */
export function useProductRailKind(): ListKind {
    return useSelector((state: GlobalState) => (getProductRailFilter(state) === 'boards' ? 'board' : 'channel'));
}
