// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {render} from '@testing-library/react';
import React from 'react';
import {MemoryRouter, Route, Switch} from 'react-router-dom';

import type {ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';

import {defaultSessionPolicy, ssoSessionPolicy, testPolicy, testSessionPolicy} from 'components/admin_console/authentication_policies/test_data';

import {fireEvent, renderWithContext, screen, waitFor, within} from 'tests/react_testing_utils';
import {LicenseSkus} from 'utils/constants';

import SessionPoliciesList from './session_policies_list';
import SessionPolicyEditor from './session_policy_editor';

import SessionPoliciesPage, {SessionLengthsRedirect} from './index';

describe('SessionPoliciesList & SessionPolicyEditor', () => {
    beforeEach(() => {
        jest.restoreAllMocks();
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue([testPolicy({name: 'Admins', session_policy_id: 'sp1'})]);
    });

    test('renders Default and SSO built-ins with moved notice and tier-gated Add button', async () => {
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([defaultSessionPolicy, ssoSessionPolicy]);

        renderWithContext(
            <SessionPoliciesList
                licensed={false}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Default')).toBeInTheDocument();
            expect(screen.getByText('Single sign-on')).toBeInTheDocument();
        });
        const cells = (name: string) => within(screen.getByText(name).closest('tr')!).getAllByRole('cell').slice(1, 6).map((cell) => cell.textContent);
        expect(cells('Default')).toEqual(['30 days', '30 days', '30 days', '30 days', 'No limit']);
        expect(cells('Single sign-on')).toEqual(['30 days', '30 days', 'As Default', 'As Default', 'As Default']);
        expect(screen.getByRole('note')).toHaveTextContent('Environment > Session Lengths');
        expect(screen.getByRole('button', {name: 'Add session policy'})).toBeDisabled();
    });

    test('disables env-overridden fields, shows idle-not-used note, and requires confirmation on lockout warning', async () => {
        const policy = testSessionPolicy({
            id: 'sp1',
            name: 'Admin sessions',
            max_length_web_hours: 12,
            extend_with_activity: true,
            environment_overrides: ['max_length_web_hours'],
        });
        const checkSpy = jest.spyOn(Client4, 'checkSessionPolicy').mockResolvedValue({warnings: ['ends_own_session']});
        const updateSpy = jest.spyOn(Client4, 'updateSessionPolicy').mockResolvedValue(policy);
        const onSaved = jest.fn();

        renderWithContext(
            <SessionPolicyEditor
                policy={policy}
                licensed={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        );

        expect(screen.getByLabelText('Web session length (hours)')).toBeDisabled();
        expect(screen.getByTestId('idle-not-used')).toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(checkSpy).toHaveBeenCalled();
            expect(screen.getByRole('alert')).toHaveTextContent('This ends the session you are using now.');
        });
        expect(updateSpy).not.toHaveBeenCalled();

        fireEvent.change(screen.getByLabelText('Idle timeout (minutes)'), {target: {value: '30'}});
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(await screen.findByRole('alert')).toBeInTheDocument();
        expect(checkSpy).toHaveBeenCalledTimes(2);
        expect(updateSpy).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalled();
            expect(onSaved).toHaveBeenCalled();
        });
    });

    test.each([
        {
            name: 'Default holds every setting',
            policy: defaultSessionPolicy,
            payload: {
                id: 'def',
                name: 'Default',
                built_in: 'default',
                max_length_web_hours: 24,
                max_length_desktop_hours: 720,
                max_length_mobile_hours: 720,
                extend_with_activity: false,
                terminate_on_password_change: false,
                idle_timeout_minutes: 43200,
                max_age_hours: null,
                max_concurrent_sessions: null,
                when_limit_reached: '',
                access_tokens: '',
            },
        },
        {
            name: 'Single sign-on holds its one length',
            policy: ssoSessionPolicy,
            payload: {id: 'sso', name: 'Single sign-on', built_in: 'sso', max_length_web_hours: 24},
        },
        {
            name: 'a custom policy leaves the rest to Default',
            policy: testSessionPolicy({id: 'sp1', name: 'Short'}),
            payload: {
                id: 'sp1',
                name: 'Short',
                built_in: '',
                max_length_web_hours: 24,
                max_length_desktop_hours: null,
                max_length_mobile_hours: null,
                extend_with_activity: null,
                terminate_on_password_change: null,
                idle_timeout_minutes: null,
                max_age_hours: null,
                max_concurrent_sessions: null,
                when_limit_reached: '',
                access_tokens: '',
            },
        },
    ])('saves only what the policy may set: $name', async ({policy, payload}) => {
        jest.spyOn(Client4, 'checkSessionPolicy').mockResolvedValue({warnings: null});
        const updateSpy = jest.spyOn(Client4, 'updateSessionPolicy').mockResolvedValue(policy);

        renderWithContext(
            <SessionPolicyEditor
                policy={policy}
                licensed={true}
                onSaved={jest.fn()}
                onCancel={jest.fn()}
            />,
        );

        fireEvent.change(screen.getByLabelText(/^Web.*session length \(hours\)$/), {target: {value: '24'}});
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => expect(updateSpy).toHaveBeenCalledWith(policy.id, payload));
    });

    test('SessionPoliciesPage switches between list, create, and edit views', async () => {
        jest.spyOn(Client4, 'getCopiedSettingsStatus').mockResolvedValue({copied_keys: [], drifted_keys: [], copied_at: 0});
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([defaultSessionPolicy]);

        renderWithContext(
            <SessionPoliciesPage license={{IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise} as ClientLicense}/>,
        );

        fireEvent.click(await screen.findByRole('button', {name: 'Edit'}));
        expect(screen.getByDisplayValue('Default')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: 'Cancel'}));

        fireEvent.click(await screen.findByRole('button', {name: 'Add session policy'}));
        expect(screen.getByText('New session policy')).toBeInTheDocument();
    });

    test('deletes custom session policies from the list', async () => {
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([defaultSessionPolicy, testSessionPolicy({id: 'sp1', name: 'Short sessions'})]);
        const deleteSpy = jest.spyOn(Client4, 'deleteSessionPolicy').mockResolvedValue({status: 'OK'});

        renderWithContext(
            <SessionPoliciesList
                licensed={true}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Short sessions')).toBeInTheDocument();
        });

        expect(await screen.findByText('Admins')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('button', {name: 'Delete'}));
        expect(deleteSpy).not.toHaveBeenCalled();
        fireEvent.click(await screen.findByRole('button', {name: 'Delete session policy'}));
        await waitFor(() => {
            expect(deleteSpy).toHaveBeenCalledWith('sp1');
        });
    });

    test('SessionLengthsRedirect redirects environment/session_lengths to authentication/session_policies', () => {
        render(
            <MemoryRouter initialEntries={['/admin_console/environment/session_lengths']}>
                <Switch>
                    <Route
                        path='/admin_console/environment/session_lengths'
                        component={SessionLengthsRedirect}
                    />
                    <Route path='/admin_console/authentication/session_policies'>
                        <div>{'Redirected to Session Policies'}</div>
                    </Route>
                </Switch>
            </MemoryRouter>,
        );

        expect(screen.getByText('Redirected to Session Policies')).toBeInTheDocument();
    });
});
