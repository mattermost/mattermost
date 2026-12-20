// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';
import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {LicenseSkus} from 'utils/constants';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings from './schema_admin_settings';
import type {AdminDefinitionSetting, AdminDefinitionSubSectionSchema, Check, ConsoleAccess} from './types';

const passkeys = AdminDefinition.authentication.subsections.passkeys;

const license = (sku?: string) => (sku ? {IsLicensed: 'true', SkuShortName: sku} : {IsLicensed: 'false'}) as ClientLicense;
const access = (read: boolean, write: boolean) => ({
    read: {[RESOURCE_KEYS.AUTHENTICATION.PASSKEYS]: read},
    write: {[RESOURCE_KEYS.AUTHENTICATION.PASSKEYS]: write},
} as ConsoleAccess);

function isHidden(sku: string | undefined, flag = true, consoleAccess = access(true, true)) {
    const check = passkeys.isHidden as Exclude<Check, boolean>;
    return check({FeatureFlags: {Passkeys: flag}}, {}, license(sku), true, consoleAccess);
}

function isDisabled(setting: AdminDefinitionSetting, consoleAccess: ConsoleAccess) {
    const check = setting.isDisabled as Exclude<Check, boolean>;
    return check({}, {}, license(LicenseSkus.Enterprise), true, consoleAccess);
}

const settings = () => (passkeys.schema && 'settings' in passkeys.schema ? passkeys.schema.settings : []) as AdminDefinitionSetting[];
const setting = (key: string) => settings().find((s) => s.key === key)!;

describe('AdminDefinition - Passkeys', () => {
    test('is shown with the flag on, an Enterprise or higher license and read permission', () => {
        for (const sku of [LicenseSkus.Enterprise, LicenseSkus.EnterpriseAdvanced, LicenseSkus.Entry]) {
            expect(isHidden(sku)).toBe(false);
        }
    });

    test('is marked beta', () => {
        expect(passkeys.schema).toHaveProperty('isBeta', true);
    });

    test('is hidden when the feature flag is off', () => {
        expect(isHidden(LicenseSkus.Enterprise, false)).toBe(true);
    });

    test('is hidden below an Enterprise license', () => {
        expect(isHidden(LicenseSkus.Professional)).toBe(true);
        expect(isHidden(LicenseSkus.Starter)).toBe(true);
        expect(isHidden(undefined)).toBe(true);
    });

    test('is hidden without read permission', () => {
        expect(isHidden(LicenseSkus.Enterprise, true, access(false, false))).toBe(true);
    });

    test.each(['ServiceSettings.EnablePasskeyEnrollment', 'ServiceSettings.EnablePasskeyLogin'])('%s is disabled without write permission only', (key) => {
        const s = setting(key);
        expect(isDisabled(s, access(true, false))).toBe(true);
        expect(isDisabled(s, access(true, true))).toBe(false);
    });

    test('MFA permissions alone grant neither reading nor editing the page', () => {
        const mfaOnly = {
            read: {[RESOURCE_KEYS.AUTHENTICATION.MFA]: true},
            write: {[RESOURCE_KEYS.AUTHENTICATION.MFA]: true},
        } as ConsoleAccess;
        expect(isHidden(LicenseSkus.Enterprise, true, mfaOnly)).toBe(true);
        for (const key of ['ServiceSettings.EnablePasskeyEnrollment', 'ServiceSettings.PasskeyEnrollmentPrompt', 'ServiceSettings.EnablePasskeyLogin']) {
            expect(isDisabled(setting(key), mfaOnly)).toBe(true);
        }
    });

    describe('post-login enrollment prompt', () => {
        const prompt = () => setting('ServiceSettings.PasskeyEnrollmentPrompt');

        function promptDisabled(consoleAccess: ConsoleAccess, enrollment: boolean) {
            const check = prompt().isDisabled as Exclude<Check, boolean>;
            return check({}, {'ServiceSettings.EnablePasskeyEnrollment': enrollment}, license(LicenseSkus.Enterprise), true, consoleAccess);
        }

        test('is a choice of after_login or never, right after the enrollment setting', () => {
            const keys = settings().map((s) => s.key);
            const s = prompt();
            expect(s.type).toBe('dropdown');
            expect(s.type === 'dropdown' && s.options.map((o) => o.value)).toEqual(['after_login', 'never']);
            expect(keys.indexOf('ServiceSettings.PasskeyEnrollmentPrompt')).toBe(keys.indexOf('ServiceSettings.EnablePasskeyEnrollment') + 1);
        });

        test('is disabled while enrollment is off', () => {
            expect(promptDisabled(access(true, true), false)).toBe(true);
            expect(promptDisabled(access(true, true), true)).toBe(false);
        });

        test('is disabled without write permission', () => {
            expect(promptDisabled(access(true, false), true)).toBe(true);
        });
    });

    describe('Site URL banner', () => {
        const banner = () => settings().find((s) => s.type === 'banner' && 'label' in s && (s.label as {id: string}).id === 'admin.passkeys.siteUrlBanner')!;

        function bannerHidden(siteURL: string) {
            const check = banner().isHidden;
            return typeof check === 'function' ? check({ServiceSettings: {SiteURL: siteURL}} as Partial<AdminConfig>, {}, license(LicenseSkus.Enterprise)) : Boolean(check);
        }

        test.each([
            'https://chat.example.com',
            'https://chat.example.com:8443/mm',
            'http://localhost:8065',
        ])('is hidden for a Site URL that supports passkeys: %p', (siteURL) => {
            expect(bannerHidden(siteURL)).toBe(true);
        });

        test.each([
            'http://chat.example.com',
            'https://10.0.0.5',
            'https://[2001:db8::1]',
            'https://intranet',
            'https://chat.example.com.',
            '',
        ])('is shown for a Site URL that cannot support passkeys: %p', (siteURL) => {
            expect(bannerHidden(siteURL)).toBe(false);
        });
    });
});

describe('Passkeys page - coverage panel', () => {
    beforeEach(() => {
        jest.spyOn(Client4, 'getPasskeyCoverage').mockResolvedValue({users: 1234, users_without_passkey: 56});
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    const renderPage = (roles: string) => renderWithContext(
        <SchemaAdminSettings
            cloud={{} as CloudState}
            config={{
                FeatureFlags: {Passkeys: true},
                ServiceSettings: {EnablePasskeyEnrollment: false, EnablePasskeyLogin: false},
            } as unknown as Partial<AdminConfig>}
            environmentConfig={{}}
            consoleAccess={access(true, true)}
            editRole={jest.fn()}
            enterpriseReady={false}
            isCurrentUserSystemAdmin={false}
            isDisabled={false}
            license={{}}
            roles={{}}
            setNavigationBlocked={jest.fn()}
            schema={passkeys.schema as AdminDefinitionSubSectionSchema}
            patchConfig={jest.fn()}
        />,
        {entities: {users: {currentUserId: 'u1', profiles: {u1: {id: 'u1', roles}}}}},
    );

    test('is hidden, label and help text included, from a console admin who is not a system admin', () => {
        renderPage('system_user_manager system_user');

        expect(screen.queryByText('Passkey coverage:')).not.toBeInTheDocument();
        expect(screen.queryByText(/The export lists every such user/)).not.toBeInTheDocument();
        expect(Client4.getPasskeyCoverage).not.toHaveBeenCalled();
    });

    test('is shown to a system admin whatever the enrollment and login settings are', async () => {
        renderPage('system_admin system_user');

        expect(screen.getByText('Passkey coverage:')).toBeInTheDocument();
        expect(screen.getByText(/The export lists every such user/)).toBeInTheDocument();
        expect(await screen.findByText("56 of 1,234 active users haven't added a passkey.")).toBeInTheDocument();
    });
});

describe('AdminDefinition - Site URL passkey warning', () => {
    const webServer = AdminDefinition.environment.subsections.web_server.schema as {settings: AdminDefinitionSetting[]};
    const banner = webServer.settings.find(
        (s) => s.type === 'banner' && 'label' in s && (s.label as {id: string}).id === 'admin.service.siteURLPasskeyWarning',
    ) as AdminDefinitionSetting;

    function hidden(saved: string, edited: string | undefined, sku: string | undefined = LicenseSkus.Enterprise, flag = true) {
        const check = banner.isHidden as Exclude<Check, boolean>;
        return check({FeatureFlags: {Passkeys: flag}, ServiceSettings: {SiteURL: saved}} as unknown as Partial<AdminConfig>, {'ServiceSettings.SiteURL': edited}, license(sku));
    }

    test('shows when the host changes', () => {
        expect(hidden('https://chat.example.com', 'https://mm.example.com')).toBe(false);
    });

    test.each([
        'https://chat.example.com',
        'https://chat.example.com:8443/mm',
        'http://chat.example.com',
        'https://CHAT.example.com',
    ])('stays hidden when %s differs only by scheme, port, path or case', (edited) => {
        expect(hidden('https://chat.example.com', edited)).toBe(true);
    });

    test('stays hidden when the saved URL is empty', () => {
        expect(hidden('', 'https://mm.example.com')).toBe(true);
    });

    test.each(['', undefined, 'not a url', 'https://'])('stays hidden for edited value %p', (edited) => {
        expect(hidden('https://chat.example.com', edited)).toBe(true);
    });

    test('is hidden when the flag is off or the license is below Enterprise', () => {
        expect(hidden('https://chat.example.com', 'https://mm.example.com', LicenseSkus.Enterprise, false)).toBe(true);
        expect(hidden('https://chat.example.com', 'https://mm.example.com', LicenseSkus.Professional)).toBe(true);
        expect(hidden('https://chat.example.com', 'https://mm.example.com', LicenseSkus.Starter)).toBe(true);
        expect(hidden('https://chat.example.com', 'https://mm.example.com', '')).toBe(true);
    });
});
