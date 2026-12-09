// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';

import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';
import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings from './schema_admin_settings';
import type {AdminDefinitionSubSectionSchema, ConsoleAccess} from './types';

Client4.setUrl('http://localhost:8065');

const smtpSchema = AdminDefinition.environment.subsections.smtp.schema as AdminDefinitionSubSectionSchema;

const savedConfig = {
    ServiceSettings: {SiteURL: 'http://localhost:8065'},
    EmailSettings: {
        SMTPServer: '',
        SMTPPort: '',
        EnableSMTPAuth: true,
        SMTPUsername: 'smtp-user',
        SMTPPassword: '********************************',
        ConnectionSecurity: '',
        SkipServerCertificateVerification: false,
    },
} as unknown as Partial<AdminConfig>;

const consoleAccess = {
    read: {[RESOURCE_KEYS.ENVIRONMENT.SMTP]: true},
    write: {[RESOURCE_KEYS.ENVIRONMENT.SMTP]: true},
} as unknown as ConsoleAccess;

describe('AdminDefinition - SMTP Test Connection', () => {
    afterEach(() => {
        nock.cleanAll();
    });

    const renderSmtpPage = (patchConfig = jest.fn(), isCurrentUserSystemAdmin = true) =>
        renderWithContext(
            <SchemaAdminSettings
                cloud={{} as CloudState}
                config={savedConfig}
                environmentConfig={{}}
                consoleAccess={consoleAccess}
                editRole={jest.fn()}
                enterpriseReady={false}
                isCurrentUserSystemAdmin={isCurrentUserSystemAdmin}
                isDisabled={false}
                license={{}}
                roles={{}}
                setNavigationBlocked={jest.fn()}
                schema={smtpSchema}
                patchConfig={patchConfig}
            />,
        );

    const enterUnsavedServer = async () => {
        await userEvent.type(screen.getByRole('textbox', {name: /^SMTP Server:/}), 'smtp.example.com');
        await userEvent.type(screen.getByRole('textbox', {name: /^SMTP Server Port:/}), '587');
        expect(screen.getByRole('button', {name: 'Save'})).toBeEnabled();
    };

    const enterPassword = async (password: string) => {
        const field = screen.getByLabelText(/^SMTP Server Password:/);
        await userEvent.clear(field);
        await userEvent.type(field, password);
    };

    test('tests the unsaved settings on screen without saving them', async () => {
        let requestBody: AdminConfig | undefined;
        nock(Client4.getBaseRoute())
            .post('/email/test', (body) => {
                requestBody = body;
                return true;
            })
            .reply(200, {status: 'OK'});

        const patchConfig = jest.fn();
        renderSmtpPage(patchConfig);
        await enterUnsavedServer();
        await enterPassword('new-password');

        await userEvent.click(screen.getByRole('button', {name: 'Test Connection'}));

        expect(await screen.findByText(/No errors were reported while sending an email/)).toBeInTheDocument();
        expect(screen.queryByText(/Please save unsaved changes first/)).not.toBeInTheDocument();
        expect(requestBody).toMatchObject({
            EmailSettings: {
                SMTPServer: 'smtp.example.com',
                SMTPPort: '587',
                SMTPUsername: 'smtp-user',
                SMTPPassword: 'new-password',
            },
        });
        expect(patchConfig).not.toHaveBeenCalled();
        expect(savedConfig.EmailSettings?.SMTPServer).toBe('');
        expect(savedConfig.EmailSettings?.SMTPPort).toBe('');
    });

    test('sends the untouched password placeholder and shows the server error when it must be re-entered', async () => {
        let requestBody: AdminConfig | undefined;
        nock(Client4.getBaseRoute())
            .post('/email/test', (body) => {
                requestBody = body;
                return true;
            })
            .reply(400, {
                id: 'api.admin.test_email.reenter_password',
                message:
                    'The SMTP server, port, username, or certificate verification setting has changed. Please re-enter the SMTP password to test connection.',
                status_code: 400,
            });

        renderSmtpPage();
        await enterUnsavedServer();

        await userEvent.click(screen.getByRole('button', {name: 'Test Connection'}));

        expect(
            await screen.findByText(
                'Connection unsuccessful: The SMTP server, port, username, or certificate verification setting has changed. Please re-enter the SMTP password to test connection.',
            ),
        ).toBeInTheDocument();
        expect(requestBody?.EmailSettings.SMTPServer).toBe('smtp.example.com');
        expect(requestBody?.EmailSettings.SMTPPassword).toBe('********************************');
    });

    const expectSavedSettingsTested = async () => {
        let requestBody: unknown;
        nock(Client4.getBaseRoute())
            .post('/email/test', (body) => {
                requestBody = body;
                return true;
            })
            .reply(200, {status: 'OK'});

        await userEvent.click(screen.getByRole('button', {name: 'Test Connection'}));

        expect(await screen.findByText(/No errors were reported while sending an email/)).toBeInTheDocument();
        expect(requestBody).toBeFalsy();
    };

    test('tests the saved settings when nothing on screen has changed', async () => {
        renderSmtpPage();
        expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();

        await expectSavedSettingsTested();
    });

    test('tests the saved settings for a user who can test but not edit every setting', async () => {
        renderSmtpPage(jest.fn(), false);
        expect(screen.getByTestId('EmailSettings.EnableSMTPAuthtrue')).toBeDisabled();

        await expectSavedSettingsTested();
    });
});
