// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import {Client4} from 'mattermost-redux/client';
import {get, getBool} from 'mattermost-redux/selectors/entities/preferences';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {OnboardingTaskCategory, OnboardingTaskList} from 'components/onboarding_tasks';
import {OnboardingTourSteps, TutorialTourName} from 'components/tours';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import OnBoardingTaskList from './onboarding_tasklist';

jest.mock('mattermost-redux/actions/admin', () => ({
    ...jest.requireActual('mattermost-redux/actions/admin'),
    getPrevTrialLicense: jest.fn(() => ({type: 'MOCK_GET_PREV_TRIAL_LICENSE'})),
}));

// Isolate the ServiceSettings.EnableOnboardingFlow gate from the unrelated
// onboarding-eligibility logic: force the task list to be shown so that the
// config value is the only remaining variable.
jest.mock('selectors/onboarding', () => ({
    ...jest.requireActual('selectors/onboarding'),
    getShowTaskListBool: () => [true, false],
}));

describe('components/onboarding_tasklist - EnableOnboardingFlow effect', () => {
    const currentUserId = 'current_user_id';

    const stateWithOnboardingFlow = (enableOnboardingFlow?: string) => ({
        entities: {
            users: {
                currentUserId,
                profiles: {
                    [currentUserId]: {id: currentUserId, roles: 'system_user'},
                },
            },
            general: {
                config: enableOnboardingFlow === undefined ? {} : {EnableOnboardingFlow: enableOnboardingFlow},
                license: {IsLicensed: 'false', Cloud: 'false'},
            },
            admin: {
                prevTrialLicense: {IsLicensed: 'false'},
            },
            cloud: {
                subscription: {},
            },
            preferences: {
                myPreferences: {
                    [getPreferenceKey(OnboardingTaskCategory, OnboardingTaskList.ONBOARDING_TASK_LIST_SHOW)]: {
                        category: OnboardingTaskCategory,
                        name: OnboardingTaskList.ONBOARDING_TASK_LIST_SHOW,
                        user_id: currentUserId,
                        value: 'true',
                    },
                },
            },
        },
    });

    const buttonName = 'Start the onboarding process.';

    test('renders the onboarding task list when EnableOnboardingFlow is true', () => {
        renderWithContext(<OnBoardingTaskList/>, stateWithOnboardingFlow('true'));

        expect(screen.getByLabelText(buttonName)).toBeInTheDocument();
    });

    test('hides the onboarding task list when EnableOnboardingFlow is false', () => {
        renderWithContext(<OnBoardingTaskList/>, stateWithOnboardingFlow('false'));

        expect(screen.queryByLabelText(buttonName)).not.toBeInTheDocument();
    });

    test('hides the onboarding task list when EnableOnboardingFlow is unset', () => {
        renderWithContext(<OnBoardingTaskList/>, stateWithOnboardingFlow());

        expect(screen.queryByLabelText(buttonName)).not.toBeInTheDocument();
    });
});

describe('components/onboarding_tasklist - keyboard access', () => {
    const currentUserId = 'current_user_id';

    const preference = (name: string, value: string) => ({
        [getPreferenceKey(OnboardingTaskCategory, name)]: {category: OnboardingTaskCategory, name, user_id: currentUserId, value},
    });

    const openTaskListState = {
        entities: {
            users: {
                currentUserId,
                profiles: {
                    [currentUserId]: {id: currentUserId, roles: 'system_user'},
                },
            },
            general: {
                config: {EnableOnboardingFlow: 'true'},
                license: {IsLicensed: 'false', Cloud: 'false'},
            },
            admin: {
                prevTrialLicense: {IsLicensed: 'false'},
            },
            cloud: {
                subscription: {},
            },
            preferences: {
                myPreferences: {
                    ...preference(OnboardingTaskList.ONBOARDING_TASK_LIST_SHOW, 'true'),
                    ...preference(OnboardingTaskList.ONBOARDING_TASK_LIST_OPEN, 'true'),
                },
            },
        },
    };

    beforeAll(() => {
        Client4.setUrl('http://localhost:8065');
        nock.disableNetConnect();
    });

    beforeEach(() => {
        nock(Client4.getBaseRoute()).put(`/users/${currentUserId}/preferences`).reply(200, {status: 'OK'}).persist();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    afterAll(() => {
        nock.enableNetConnect();
    });

    test('starts the channels tour when the task is activated with Enter', async () => {
        const {store} = renderWithContext(<OnBoardingTaskList/>, openTaskListState);

        const task = screen.getByRole('button', {name: 'Take a tour of Channels.'});
        task.focus();
        expect(task).toHaveFocus();

        await userEvent.keyboard('{Enter}');

        expect(get(store.getState(), TutorialTourName.ONBOARDING_TUTORIAL_STEP, currentUserId)).toBe(OnboardingTourSteps.CHANNELS_AND_DIRECT_MESSAGES.toString());
    });

    test('dismisses the checklist when "No thanks" is activated with Space', async () => {
        const {store} = renderWithContext(<OnBoardingTaskList/>, openTaskListState);

        const dismiss = screen.getByRole('button', {name: 'No thanks, I’ll figure it out myself'});
        dismiss.focus();
        expect(dismiss).toHaveFocus();

        await userEvent.keyboard(' ');

        expect(getBool(store.getState(), OnboardingTaskCategory, OnboardingTaskList.ONBOARDING_TASK_LIST_SHOW)).toBe(false);
    });
});
