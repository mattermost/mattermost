// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import {findMatchingRegistration} from 'utils/channel_matchers';
import {createPluginErrorLog} from 'utils/plugin_error_log';

import type {GlobalState} from 'types/store';
import type {ChannelMembersModalOverrideRegistration} from 'types/store/plugins';

const matcherErrorLog = createPluginErrorLog('ChannelMembersModalOverride');

export const clearLoggedChannelMembersModalOverrideErrors = matcherErrorLog.clear;

/**
 * First ChannelMembersModalOverride registration whose matcher returns === true for this channel,
 * or undefined if none matches. When no override is registered the native channel-members UI is
 * used unchanged.
 *
 * Not memoized: matchers receive the full Redux state. Plugins with expensive matchers should
 * memoize inside their own predicate.
 */
export function getChannelMembersModalOverride(
    state: GlobalState,
    channel?: Channel,
): ChannelMembersModalOverrideRegistration | undefined {
    const regs = state.plugins.components.ChannelMembersModalOverride;
    if (!channel || !regs?.length) {
        return undefined;
    }
    return findMatchingRegistration(state, channel, regs, matcherErrorLog);
}
