// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {get, getBool as getBoolPreference} from 'mattermost-redux/selectors/entities/preferences';

import {Preferences} from 'utils/constants';

import type {GlobalState} from 'types/store';

export const arePreviewsCollapsed = (state: GlobalState) => {
    return getBoolPreference(
        state,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.COLLAPSE_DISPLAY,
        Preferences.COLLAPSE_DISPLAY_DEFAULT !== 'false',
    );
};

export const isAutoplayGifsAndEmojisEnabled = (state: GlobalState) => {
    return getBoolPreference(
        state,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.AUTOPLAY_GIFS_AND_EMOJIS,
        Preferences.AUTOPLAY_GIFS_AND_EMOJIS_DEFAULT === 'true',
    );
};

export const isSendOnCtrlEnter = (state: GlobalState) => {
    return getBoolPreference(
        state,
        Preferences.CATEGORY_ADVANCED_SETTINGS,
        'send_on_ctrl_enter',
        false,
    );
};

export const isUseMilitaryTime = (state: GlobalState) => {
    return getBoolPreference(
        state,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.USE_MILITARY_TIME,
        false,
    );
};

export const isCompactMode = (state: GlobalState) => {
    return get(
        state,
        Preferences.CATEGORY_DISPLAY_SETTINGS,
        Preferences.MESSAGE_DISPLAY,
        Preferences.MESSAGE_DISPLAY_DEFAULT,
    ) === Preferences.MESSAGE_DISPLAY_COMPACT;
};
