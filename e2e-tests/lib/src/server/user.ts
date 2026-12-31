// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {UserProfile, UserTimezone} from '@mattermost/types/users';
import {DateTime} from 'luxon';

import {getRandomId, newTestPassword} from '@/util';
import {testConfig} from '@/test_config';
import {REMOTE_USERS_HOUR_LIMIT_END_OF_THE_DAY, REMOTE_USERS_HOUR_LIMIT_BEGINNING_OF_THE_DAY} from '@/constant';
import {
    BURN_ON_READ_TOUR_TIP_CATEGORY,
    COMPOSER_PLUS_TOUR_TIP_CATEGORY,
    WYSIWYG_EDITOR_TOUR_TIP_CATEGORY,
} from '@/wysiwyg_helpers';

export async function createNewUserProfile(
    client: Client4,
    options: {prefix?: string; disableTutorial?: boolean; disableOnboarding?: boolean} = {},
) {
    const {prefix = 'user', disableTutorial = true, disableOnboarding = true} = options;

    const randomUser = await createRandomUser(prefix);

    const newUser = await client.createUser(randomUser, '', '');
    // Set password to the created user profile so it can be used to login later
    newUser.password = randomUser.password;

    if (disableTutorial && disableOnboarding) {
        await setDefaultOnboardingPreferences(client, newUser.id);
        return newUser;
    }

    if (disableTutorial) {
        await client.savePreferences(newUser.id, [
            {user_id: newUser.id, category: 'tutorial_step', name: newUser.id, value: '999'},
            {user_id: newUser.id, category: 'crt_thread_pane_step', name: newUser.id, value: '999'},
            {user_id: newUser.id, category: WYSIWYG_EDITOR_TOUR_TIP_CATEGORY, name: newUser.id, value: '1'},
            {user_id: newUser.id, category: COMPOSER_PLUS_TOUR_TIP_CATEGORY, name: newUser.id, value: '1'},
            {user_id: newUser.id, category: BURN_ON_READ_TOUR_TIP_CATEGORY, name: newUser.id, value: '1'},
        ]);
    }

    if (disableOnboarding) {
        await client.savePreferences(newUser.id, [
            {user_id: newUser.id, category: 'onboarding_task_list', name: 'onboarding_task_list_show', value: 'false'},
            {user_id: newUser.id, category: 'onboarding_task_list', name: 'onboarding_task_list_open', value: 'false'},
        ]);
    }

    return newUser;
}

/**
 * `usersLimit` in webapp/channels/src/components/post_view/channel_intro_message/index.ts.
 * Below it, a channel intro shows only the invite button and drops the favorite, "Set header"
 * and notification preferences buttons.
 */
const CHANNEL_INTRO_ACTIONS_MIN_USERS = 10;

/**
 * Creates throwaway users until the server has enough of them for a channel intro to render its
 * action buttons. Specs that drive those buttons must call this: on a reused server the user
 * count depends on how many specs ran before, so the buttons are otherwise there only by luck.
 */
export async function ensureChannelIntroActions(client: Client4) {
    const {total_users_count: totalUsers} = await client.getTotalUsersStats();

    for (let i = totalUsers; i < CHANNEL_INTRO_ACTIONS_MIN_USERS; i++) {
        await client.createUser(await createRandomUser('introfill'), '', '');
    }
}

/**
 * Marks the tutorial and first-time onboarding task list as already seen for the given
 * user, so they don't cover the UI on their first visit to a channel. Useful for users
 * that aren't created via createNewUserProfile, e.g. SSO-provisioned accounts.
 */
export async function setDefaultOnboardingPreferences(client: Client4, userId: UserProfile['id']) {
    await client.savePreferences(userId, [
        {user_id: userId, category: 'tutorial_step', name: userId, value: '999'},
        {user_id: userId, category: 'crt_thread_pane_step', name: userId, value: '999'},
        {user_id: userId, category: WYSIWYG_EDITOR_TOUR_TIP_CATEGORY, name: userId, value: '1'},
        // Plus tip co-opens with the + menu and breaks attach/Escape flows in specs that are not about the tip.
        {user_id: userId, category: COMPOSER_PLUS_TOUR_TIP_CATEGORY, name: userId, value: '1'},
        // With plus dismissed, the burn tip pulses on the BoR control and steals clicks/hovers in enterprise specs.
        {user_id: userId, category: BURN_ON_READ_TOUR_TIP_CATEGORY, name: userId, value: '1'},
        {user_id: userId, category: 'onboarding_task_list', name: 'onboarding_task_list_show', value: 'false'},
        {user_id: userId, category: 'onboarding_task_list', name: 'onboarding_task_list_open', value: 'false'},
        // An admin on an unlicensed server older than 6 hours is shown the Start Trial form once, over the console.
        {user_id: userId, category: 'start_trial_modal', name: 'trial_modal_auto_shown', value: 'true'},
    ]);
}

export async function createRandomUser(prefix = 'user') {
    const randomId = getRandomId();

    const user = {
        email: `${prefix}${randomId}@sample.mattermost.com`,
        username: `${prefix}${randomId}`,
        password: newTestPassword(),
        first_name: `First${randomId}`,
        last_name: `Last${randomId}`,
        nickname: `Nickname${randomId}`,
    };

    return user as UserProfile;
}

export function getDefaultAdminUser() {
    const admin = {
        username: testConfig.adminUsername,
        password: testConfig.adminPassword,
        first_name: 'Kenneth',
        last_name: 'Moreno',
        email: testConfig.adminEmail,
    };

    return admin as UserProfile;
}

export function isOutsideRemoteUserHour(userTz: UserTimezone | undefined) {
    const timezone = (userTz?.useAutomaticTimezone ? userTz?.automaticTimezone : userTz?.manualTimezone) || 'UTC';

    const teammateUserDate = DateTime.local().setZone(timezone);

    const currentHour = teammateUserDate.hour;
    return (
        currentHour >= REMOTE_USERS_HOUR_LIMIT_END_OF_THE_DAY ||
        currentHour < REMOTE_USERS_HOUR_LIMIT_BEGINNING_OF_THE_DAY
    );
}
