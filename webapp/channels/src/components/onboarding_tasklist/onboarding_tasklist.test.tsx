// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import {Client4} from 'mattermost-redux/client';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {SwitchProductMenu} from 'components/global_header/left_controls/switch_product_menu/switch_product_menu';
import {OnboardingTaskCategory, OnboardingTaskList} from 'components/onboarding_tasks';

import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import OnBoardingTaskList from './onboarding_tasklist';

Client4.setUrl('http://localhost:8065');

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

describe('components/onboarding_tasklist - previous trial license', () => {
    const currentUserId = 'current_user_id';
    const prevTrialLicense = {IsLicensed: 'true'};

    const stateForRoles = (roles: string) => ({
        entities: {
            users: {
                currentUserId,
                profiles: {
                    [currentUserId]: {id: currentUserId, roles},
                },
            },
            general: {
                config: {EnableOnboardingFlow: 'true'},
                license: {IsLicensed: 'false', Cloud: 'false'},
            },
            admin: {
                prevTrialLicense: {},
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

    beforeEach(() => {
        nock.disableNetConnect();
    });

    afterEach(() => {
        nock.cleanAll();
        nock.enableNetConnect();
    });

    test('should not request it for a regular user', async () => {
        const scope = nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(200, prevTrialLicense);

        renderWithContext(<OnBoardingTaskList/>, stateForRoles('system_user'));

        expect(await screen.findByLabelText('Start the onboarding process.')).toBeInTheDocument();
        expect(scope.isDone()).toBe(false);
    });

    test('should send a single request for a system admin when the product menu mounts alongside it', async () => {
        let requests = 0;
        nock(Client4.getBaseRoute()).get('/trial-license/prev').times(2).reply(200, () => {
            requests++;
            return prevTrialLicense;
        });

        const {store} = renderWithContext(
            <>
                <SwitchProductMenu productId={null}/>
                <OnBoardingTaskList/>
            </>,
            stateForRoles('system_user system_admin'),
        );

        await waitFor(() => {
            expect(store.getState().entities.admin.prevTrialLicense).toEqual(prevTrialLicense);
        });
        expect(requests).toBe(1);
    });
});
