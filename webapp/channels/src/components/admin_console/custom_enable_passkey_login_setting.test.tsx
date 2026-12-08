// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings from './schema_admin_settings';
import type {AdminDefinitionSubSectionSchema, ConsoleAccess} from './types';

const passkeysSchema = AdminDefinition.authentication.subsections.passkeys.schema as AdminDefinitionSubSectionSchema;

const consoleAccess = {
    read: {[RESOURCE_KEYS.AUTHENTICATION.MFA]: true},
    write: {[RESOURCE_KEYS.AUTHENTICATION.MFA]: true},
} as unknown as ConsoleAccess;

const confirmTitle = 'Save and turn on passkey login?';

describe('CustomEnablePasskeyLoginSetting on the Passkeys page', () => {
    const renderPage = (loginEnabled: boolean) => {
        const patchConfig = jest.fn().mockResolvedValue({});
        const config = {
            FeatureFlags: {Passkeys: true},
            ServiceSettings: {EnablePasskeyEnrollment: true, EnablePasskeyLogin: loginEnabled},
        } as unknown as Partial<AdminConfig>;
        renderWithContext(
            <SchemaAdminSettings
                cloud={{} as CloudState}
                config={config}
                environmentConfig={{}}
                consoleAccess={consoleAccess}
                editRole={jest.fn()}
                enterpriseReady={false}
                isCurrentUserSystemAdmin={false}
                isDisabled={false}
                license={{}}
                roles={{}}
                setNavigationBlocked={jest.fn()}
                schema={passkeysSchema}
                patchConfig={patchConfig}
            />,
        );
        return patchConfig;
    };

    const savedLogin = (patchConfig: jest.Mock) => patchConfig.mock.calls[0][0].ServiceSettings.EnablePasskeyLogin;

    test('turning it on asks first, and saves only on confirm', async () => {
        const patchConfig = renderPage(false);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLogintrue'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(await screen.findByText(confirmTitle)).toBeInTheDocument();
        expect(screen.getByText(/identity provider's checks and policies are skipped for passkey logins/)).toBeInTheDocument();
        expect(screen.getByText(/Users disabled in the identity provider but still active in Mattermost can log in with a passkey/)).toBeInTheDocument();
        expect(patchConfig).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Turn on passkey login'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(savedLogin(patchConfig)).toBe(true);
    });

    test('cancel leaves the page unsaved', async () => {
        const patchConfig = renderPage(false);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLogintrue'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await userEvent.click(await screen.findByRole('button', {name: 'Cancel'}));

        await waitFor(() => expect(screen.queryByText(confirmTitle)).not.toBeInTheDocument());
        expect(patchConfig).not.toHaveBeenCalled();
        expect(screen.getByRole('button', {name: 'Save'})).toBeEnabled();
    });

    test('turning it off saves without asking', async () => {
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(savedLogin(patchConfig)).toBe(false);
        expect(screen.queryByText(confirmTitle)).not.toBeInTheDocument();
    });

    test('switching it on and back off before saving does not ask', async () => {
        const patchConfig = renderPage(false);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLogintrue'));
        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyEnrollmentfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(screen.queryByText(confirmTitle)).not.toBeInTheDocument();
    });
});
