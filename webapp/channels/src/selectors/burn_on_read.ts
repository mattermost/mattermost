// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {ClientLicense} from '@mattermost/types/config';
import type {UserProfile} from '@mattermost/types/users';

import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/common';
import {getConfig, getLicense} from 'mattermost-redux/selectors/entities/general';
import {getInt} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentUser, getUser} from 'mattermost-redux/selectors/entities/users';
import {getDirectChannelName, getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import type {GlobalState} from 'types/store';

// Preference category for storing whether user has seen the Burn-on-Read tour tip
export const BURN_ON_READ_TOUR_TIP_PREFERENCE = 'burn_on_read_tour_tip';

/**
 * Returns whether the Burn-on-Read feature is enabled system-wide AND
 * the license supports it (Enterprise Advanced or higher).
 * When enabled, users can send messages that auto-delete after being read by recipients.
 */
export const isBurnOnReadEnabled: (state: GlobalState) => boolean = createSelector(
    'isBurnOnReadEnabled',
    getConfig,
    getLicense,
    (config, license: ClientLicense): boolean => {
        const configEnabled = config.EnableBurnOnRead === 'true';
        const licenseSupportsFeature = isMinimumEnterpriseAdvancedLicense(license);
        return configEnabled && licenseSupportsFeature;
    },
);

/**
 * Returns the configured duration (in minutes) that Burn-on-Read messages
 * remain visible after being opened by a recipient before auto-deleting.
 * Converts from backend seconds storage to user-friendly minutes.
 */
export const getBurnOnReadDurationMinutes = (state: GlobalState): number => {
    const config = getConfig(state);
    const seconds = parseInt(config.BurnOnReadDurationSeconds || '600', 10);
    return Math.floor(seconds / 60);
};

/**
 * Returns whether the current user has already seen the Burn-on-Read feature tour tip.
 * Used to determine if the tour tip pulsating dot should be displayed.
 */
export const hasSeenBurnOnReadTourTip = (state: GlobalState): boolean => {
    const currentUserId = getCurrentUserId(state);
    const value = getInt(state, BURN_ON_READ_TOUR_TIP_PREFERENCE, currentUserId, 0);
    return value === 1;
};

/**
 * Channel rules for showing burn-on-read controls (and the tour tip that anchors to them).
 * Fail-closed when channel or current user is missing. Blocks self-DMs, DMs with bots,
 * and shared channels.
 */
export function isBurnOnReadAllowedForChannel(
    channel: Channel | undefined,
    currentUser: UserProfile | undefined,
    otherUser: UserProfile | null | undefined,
): boolean {
    if (!channel || !currentUser) {
        return false;
    }

    if (isDirectChannel(channel)) {
        const selfDMName = getDirectChannelName(currentUser.id, currentUser.id);
        if (channel.name === selfDMName) {
            return false;
        }

        if (otherUser?.is_bot) {
            return false;
        }
    }

    if (channel.shared) {
        return false;
    }

    return true;
}

export function isBurnOnReadAllowedInChannel(state: GlobalState, channelId: string): boolean {
    const channel = getChannel(state, channelId);
    const currentUser = getCurrentUser(state);
    let otherUser: UserProfile | null | undefined;
    if (channel && currentUser && isDirectChannel(channel)) {
        const otherUserId = getUserIdFromChannelName(currentUser.id, channel.name);
        otherUser = getUser(state, otherUserId);
    }
    return isBurnOnReadAllowedForChannel(channel, currentUser, otherUser);
}
