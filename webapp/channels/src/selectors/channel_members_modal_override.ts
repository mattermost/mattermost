// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';
import type {ChannelMembersModalOverrideRegistration} from 'types/store/plugins';

/**
 * Returns the plugin override registration for the given channel type, or undefined if none is
 * registered. When multiple plugins register for the same type, the first (sorted by pluginId)
 * wins, consistent with other per-channel-type registries.
 */
export function getChannelMembersModalOverride(state: GlobalState, channelType: string): ChannelMembersModalOverrideRegistration | undefined {
    return state.plugins.components.ChannelMembersModalOverride?.find(
        (reg) => reg.channelType === channelType,
    );
}
