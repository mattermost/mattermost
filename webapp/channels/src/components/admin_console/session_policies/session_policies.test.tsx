// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, render, screen, waitFor} from '@testing-library/react';
import React from 'react';
import {IntlProvider} from 'react-intl';
import {MemoryRouter, Route, Switch} from 'react-router-dom';

import type {SessionPolicy} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';

import {LicenseSkus} from 'utils/constants';

import SessionPoliciesList from './session_policies_list';
import SessionPolicyEditor from './session_policy_editor';

import SessionPoliciesPage, {SessionLengthsRedirect} from './index';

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
            {id: 'def', name: 'Default', built_in: 'default', max_length_web_hours: 720, idle_timeout_minutes: 43200},
            {id: 'sso', name: 'Single sign-on', built_in: 'sso', max_length_web_hours: 720},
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
        expect(screen.getAllByText('30 days').length).toBeGreaterThanOrEqual(2);
        expect(screen.getByText('Same as web')).toBeInTheDocument();
        expect(screen.getAllByText('As Default').length).toBeGreaterThanOrEqual(2);
        expect(screen.getByRole('note')).toHaveTextContent('Environment > Session Lengths');
        expect(screen.getByRole('button', {name: 'Add session policy'})).toBeDisabled();
    });

    test('disables env-overridden fields, shows idle-not-used note, and requires confirmation on lockout warning', async () => {
        const policy: SessionPolicy = {
            id: 'sp1',
            name: 'Admin sessions',
            max_length_web_hours: 12,
            extend_with_activity: true,
            environment_overrides: ['max_length_web_hours'],
        };
        const checkSpy = jest.spyOn(Client4, 'checkSessionPolicy').mockResolvedValue({warnings: ['ends_own_session']});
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

    test('SessionPoliciesPage switches between list, create, and edit views', async () => {
        const policies: SessionPolicy[] = [
            {id: 'def', name: 'Default', built_in: 'default', max_length_web_hours: 720, idle_timeout_minutes: 0},
        ];
        jest.spyOn(Client4, 'getCopiedSettingsStatus').mockResolvedValue({copied_keys: [], drifted_keys: [], copied_at: 0});
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue(policies);

        render(wrap(
            <SessionPoliciesPage license={{IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise} as ClientLicense}/>,
        ));

        await waitFor(() => {
            expect(screen.getByText('Default')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByRole('button', {name: 'Add session policy'}));
        expect(screen.getByText('New session policy')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Name'), {target: {value: 'Custom'}});
        fireEvent.change(screen.getByLabelText('Web session length (hours)'), {target: {value: '24'}});
        fireEvent.change(screen.getByLabelText('Desktop session length (hours)'), {target: {value: '24'}});
        fireEvent.change(screen.getByLabelText('Mobile session length (hours)'), {target: {value: '12'}});
        fireEvent.click(screen.getByLabelText('Extend session length with activity'));
        fireEvent.change(screen.getByLabelText('Idle timeout (minutes)'), {target: {value: '30'}});
        fireEvent.change(screen.getByLabelText('Maximum session age (hours)'), {target: {value: '48'}});
        fireEvent.change(screen.getByLabelText('Maximum concurrent sessions'), {target: {value: '2'}});
        fireEvent.change(screen.getByLabelText('When limit is reached'), {target: {value: 'refuse_new'}});
        fireEvent.change(screen.getByLabelText('Personal access tokens'), {target: {value: 'not_allowed'}});
        fireEvent.click(screen.getByRole('button', {name: 'Cancel'}));

        await waitFor(() => {
            expect(screen.getByText('Default')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByRole('button', {name: 'Edit'}));
        expect(screen.getByDisplayValue('Default')).toBeInTheDocument();
    });

    test('deletes custom session policies from the list', async () => {
        const policies: SessionPolicy[] = [
            {id: 'def', name: 'Default', built_in: 'default', max_length_web_hours: 720, idle_timeout_minutes: 0},
            {id: 'sp1', name: 'Short sessions', max_length_web_hours: 8, idle_timeout_minutes: 15},
        ];
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue(policies);
        const deleteSpy = jest.spyOn(Client4, 'deleteSessionPolicy').mockResolvedValue({status: 'OK'});

        render(wrap(
            <SessionPoliciesList
                licensed={true}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        ));

        await waitFor(() => {
            expect(screen.getByText('Short sessions')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByRole('button', {name: 'Delete'}));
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
