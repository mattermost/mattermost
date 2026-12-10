// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {IntlProvider} from 'react-intl';
import {fireEvent, render, screen, waitFor} from '@testing-library/react';

import type {SessionPolicy} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import SessionPoliciesList from './session_policies_list';
import SessionPolicyEditor from './session_policy_editor';

const wrap = (ui: React.ReactElement) => (
    <IntlProvider locale='en'>
        {ui}
    </IntlProvider>
);

describe('SessionPoliciesList & SessionPolicyEditor', () => {
    beforeEach(() => {
        jest.restoreAllMocks();
    });

    test('renders Default and SSO built-ins with moved notice and tier-gated Add button', async () => {
        const policies: SessionPolicy[] = [
            {id: 'def', name: 'Default', built_in: 'default', web_length_hours: 720, idle_timeout_minutes: 0},
            {id: 'sso', name: 'Single sign-on', built_in: 'sso', web_length_hours: 720},
        ];
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue(policies);

        render(wrap(
            <SessionPoliciesList
                licensed={false}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        ));

        await waitFor(() => {
            expect(screen.getByText('Default')).toBeInTheDocument();
            expect(screen.getByText('Single sign-on')).toBeInTheDocument();
        });
        expect(screen.getByRole('note')).toHaveTextContent('Environment > Session Lengths');
        expect(screen.getByRole('button', {name: 'Add session policy'})).toBeDisabled();
    });

    test('disables env-overridden fields, shows idle-not-used note, and requires confirmation on lockout warning', async () => {
        const policy: SessionPolicy = {
            id: 'sp1',
            name: 'Admin sessions',
            web_length_hours: 12,
            extend_with_activity: true,
            env_overridden: ['web_length_hours'],
        };
        const checkSpy = jest.spyOn(Client4, 'checkSessionPolicy').mockResolvedValue({ends_own_session: true});
        const updateSpy = jest.spyOn(Client4, 'updateSessionPolicy').mockResolvedValue(policy);
        const onSaved = jest.fn();

        render(wrap(
            <SessionPolicyEditor
                policy={policy}
                licensed={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        ));

        expect(screen.getByLabelText('Web session length (hours)')).toBeDisabled();
        expect(screen.getByTestId('idle-not-used')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(checkSpy).toHaveBeenCalled();
            expect(screen.getByRole('alert')).toHaveTextContent('lock out');
        });
        expect(updateSpy).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalled();
            expect(onSaved).toHaveBeenCalled();
        });
    });
});
