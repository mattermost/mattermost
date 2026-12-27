// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig} from '@mattermost/types/config';

import {patchConfig as patchConfigAction} from 'mattermost-redux/actions/admin';
import {Client4} from 'mattermost-redux/client';
import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings from './schema_admin_settings';
import type {AdminDefinitionSubSectionSchema, ConsoleAccess} from './types';

const passkeysSchema = AdminDefinition.authentication.subsections.passkeys.schema as AdminDefinitionSubSectionSchema;

const consoleAccess = {
    read: {[RESOURCE_KEYS.AUTHENTICATION.PASSKEYS]: true},
    write: {[RESOURCE_KEYS.AUTHENTICATION.PASSKEYS]: true},
} as unknown as ConsoleAccess;

const confirmTitle = 'Save and turn on passkey login?';
const offConfirmTitle = 'Save and turn off passkey login?';
const logOutOption = 'Also log out everyone who logged in with a passkey, including you if you did';

function viewedBy(roles: string, loginEnabled = true) {
    return {
        entities: {
            admin: {config: {ServiceSettings: {EnablePasskeyLogin: loginEnabled}}},
            users: {
                currentUserId: 'admin1',
                profiles: {admin1: TestHelper.getUserMock({id: 'admin1', roles})},
            },
            roles: {
                roles: {
                    system_admin: TestHelper.getRoleMock({name: 'system_admin', permissions: ['manage_system']}),
                    system_manager: TestHelper.getRoleMock({name: 'system_manager', permissions: ['sysconsole_write_authentication_passkeys']}),
                },
            },
        },
    };
}

describe('CustomEnablePasskeyLoginSetting on the Passkeys page', () => {
    let revokePasskeySessions: jest.SpyInstance;
    let clientPatchConfig: jest.SpyInstance;

    beforeEach(() => {
        revokePasskeySessions = jest.spyOn(Client4, 'revokePasskeySessions').mockResolvedValue({status: 'OK'});
        clientPatchConfig = jest.spyOn(Client4, 'patchConfig').mockImplementation(async (patch) => patch as AdminConfig);
    });

    afterEach(() => {
        revokePasskeySessions.mockRestore();
        clientPatchConfig.mockRestore();
    });

    // The real patchConfig action, so the store's admin config is updated (or not) exactly as in the app.
    const renderPage = (loginEnabled: boolean, roles = 'system_user system_admin') => {
        const patchConfig = jest.fn();
        const config = {
            FeatureFlags: {Passkeys: true},
            ServiceSettings: {EnablePasskeyEnrollment: true, EnablePasskeyLogin: loginEnabled},
        } as unknown as Partial<AdminConfig>;
        const {store} = renderWithContext(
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
            viewedBy(roles, loginEnabled),
        );
        patchConfig.mockImplementation((patch: Partial<AdminConfig>) => store.dispatch(patchConfigAction(patch)));
        return patchConfig;
    };

    const savedLogin = (patchConfig: jest.Mock, call = 0) => patchConfig.mock.calls[call][0].ServiceSettings.EnablePasskeyLogin;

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

    test('turning it off once saved on asks first, and saves only on confirm', async () => {
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(await screen.findByText(offConfirmTitle)).toBeInTheDocument();
        expect(screen.getByText('New passkey logins stop. Users already logged in with a passkey stay logged in until their session ends.')).toBeInTheDocument();
        expect(screen.queryByText(confirmTitle)).not.toBeInTheDocument();
        expect(patchConfig).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(savedLogin(patchConfig)).toBe(false);
    });

    test('turning it off with the log-out option ticked logs out passkey sessions once', async () => {
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await userEvent.click(await screen.findByRole('checkbox', {name: logOutOption}));
        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        await waitFor(() => expect(revokePasskeySessions).toHaveBeenCalledTimes(1));
        expect(patchConfig).toHaveBeenCalledTimes(1);
        expect(savedLogin(patchConfig)).toBe(false);
    });

    test('a failed save with the log-out option ticked drops the log-out, even when a later save succeeds', async () => {
        clientPatchConfig.mockRejectedValueOnce({message: 'Unable to save the configuration.', status_code: 500});
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await userEvent.click(await screen.findByRole('checkbox', {name: logOutOption}));
        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        expect(await screen.findByText('Unable to save the configuration.')).toBeInTheDocument();
        expect(patchConfig).toHaveBeenCalledTimes(1);
        expect(revokePasskeySessions).not.toHaveBeenCalled();
        expect(screen.queryByText(/Logging out passkey sessions failed/)).not.toBeInTheDocument();

        await waitFor(() => expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument());
        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyEnrollmentfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(2));
        await waitFor(() => expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled());
        expect(savedLogin(patchConfig, 1)).toBe(false);
        expect(revokePasskeySessions).not.toHaveBeenCalled();
    });

    test('a failed log-out is shown in the confirmation and stays next to the setting after cancelling', async () => {
        revokePasskeySessions.mockRejectedValue({message: 'Failed to revoke 2 passkey sessions.'});
        renderPage(true);
        const failure = 'Logging out passkey sessions failed: Failed to revoke 2 passkey sessions. Try again, or use mmctl user revoke-passkey-sessions.';

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await userEvent.click(await screen.findByRole('checkbox', {name: logOutOption}));
        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        await waitFor(() => expect(within(screen.getByRole('dialog')).getByText(failure)).toBeInTheDocument());

        await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));
        await waitFor(() => expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument());
        expect(screen.getByText(failure)).toBeInTheDocument();
    });

    test('a failed log-out without a server message still says what happened, until ticked again', async () => {
        revokePasskeySessions.mockRejectedValue({message: ''});
        renderPage(true);
        const failure = 'Logging out passkey sessions failed. Try again, or use mmctl user revoke-passkey-sessions.';

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        const checkbox = await screen.findByRole('checkbox', {name: logOutOption});
        await userEvent.click(checkbox);
        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        await waitFor(() => expect(screen.getAllByText(failure).length).toBeGreaterThan(0));
        expect(screen.getByRole('dialog')).toHaveClass('in');
        expect(checkbox).toBeInTheDocument();

        await userEvent.click(checkbox);
        await userEvent.click(checkbox);
        expect(screen.queryByText(failure)).not.toBeInTheDocument();
    });

    test('turning it off with the log-out option unticked keeps passkey sessions', async () => {
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(await screen.findByRole('checkbox', {name: logOutOption})).not.toBeChecked();
        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument());
        expect(revokePasskeySessions).not.toHaveBeenCalled();
    });

    test('turning it off without manage_system offers no log-out option and keeps passkey sessions', async () => {
        const patchConfig = renderPage(true, 'system_user system_manager');

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(await screen.findByText(offConfirmTitle)).toBeInTheDocument();
        expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Turn off passkey login'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        await waitFor(() => expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument());
        expect(revokePasskeySessions).not.toHaveBeenCalled();
    });

    test('the turn-on confirmation offers no log-out option', async () => {
        renderPage(false);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLogintrue'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(await screen.findByText(confirmTitle)).toBeInTheDocument();
        expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    });

    test('cancelling the turn-off leaves it on and the page unsaved', async () => {
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        await userEvent.click(await screen.findByRole('button', {name: 'Cancel'}));

        await waitFor(() => expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument());
        expect(patchConfig).not.toHaveBeenCalled();
        expect(screen.getByRole('button', {name: 'Save'})).toBeEnabled();
    });

    test('saving it off while saved off does not ask', async () => {
        const patchConfig = renderPage(false);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyEnrollmentfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(savedLogin(patchConfig)).toBe(false);
        expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument();
    });

    test('switching it on and back off before saving does not ask', async () => {
        const patchConfig = renderPage(false);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLogintrue'));
        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyEnrollmentfalse'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(screen.queryByText(confirmTitle)).not.toBeInTheDocument();
        expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument();
    });

    test('switching it off and back on before saving does not ask', async () => {
        const patchConfig = renderPage(true);

        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLoginfalse'));
        await userEvent.click(screen.getByTestId('ServiceSettings.EnablePasskeyLogintrue'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => expect(patchConfig).toHaveBeenCalledTimes(1));
        expect(savedLogin(patchConfig)).toBe(true);
        expect(screen.queryByText(confirmTitle)).not.toBeInTheDocument();
        expect(screen.queryByText(offConfirmTitle)).not.toBeInTheDocument();
    });
});
