// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import {LicenseSkus} from 'utils/constants';

import AdminDefinition from './admin_definition';
import AuthenticationPoliciesPage, {EmergencyAccessPage} from './authentication_policies';
import SessionPoliciesPage, {SessionLengthsRedirect} from './session_policies';
import {ConfigDriftBanner, OidcIdTokenWarningBanner} from './sign_in_log/auth_status_banners';
import SignInLogPage from './sign_in_log/sign_in_log';
import type {AdminDefinitionSetting, Check, ConsoleAccess} from './types';

const fullAccess: ConsoleAccess = {
    read: {
        [RESOURCE_KEYS.AUTHENTICATION.POLICIES]: true,
        [RESOURCE_KEYS.AUTHENTICATION.SESSION_POLICIES]: true,
        [RESOURCE_KEYS.AUTHENTICATION.SIGN_IN_LOG]: true,
        [RESOURCE_KEYS.AUTHENTICATION.MFA]: true,
        [RESOURCE_KEYS.AUTHENTICATION.OPENID]: true,
        [RESOURCE_KEYS.ENVIRONMENT.SESSION_LENGTHS]: true,
    },
    write: {
        [RESOURCE_KEYS.AUTHENTICATION.POLICIES]: true,
        [RESOURCE_KEYS.AUTHENTICATION.SESSION_POLICIES]: true,
        [RESOURCE_KEYS.AUTHENTICATION.MFA]: true,
        [RESOURCE_KEYS.AUTHENTICATION.OPENID]: true,
        [RESOURCE_KEYS.ENVIRONMENT.SESSION_LENGTHS]: true,
    },
};

const flagOn = {FeatureFlags: {MultiAuthPolicy: true}} as unknown as Partial<AdminConfig>;
const flagOff = {FeatureFlags: {MultiAuthPolicy: false}} as unknown as Partial<AdminConfig>;
const enterpriseLicense = {IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise, MFA: 'true', OpenId: 'true'} as ClientLicense;

function evalCheck(check: Check | undefined, config: Partial<AdminConfig>, license = enterpriseLicense, access = fullAccess): boolean {
    if (typeof check === 'function') {
        return check(config, {}, license, true, access);
    }
    return Boolean(check);
}

describe('AdminDefinition - Release 1A MultiAuthPolicy wiring', () => {
    const authSubsections = AdminDefinition.authentication.subsections;
    const reportingSubsections = AdminDefinition.reporting.subsections;
    const envSubsections = AdminDefinition.environment.subsections;

    test('registers Release 1A routes with expected components and emergency route before policies list', () => {
        const keys = Object.keys(authSubsections);
        expect(keys.indexOf('authentication_policies_emergency')).toBeLessThan(keys.indexOf('authentication_policies'));

        expect(authSubsections.authentication_policies.url).toBe('authentication/policies');
        expect((authSubsections.authentication_policies.schema as any).component).toBe(AuthenticationPoliciesPage);

        expect(authSubsections.authentication_policies_emergency.url).toBe('authentication/policies/emergency');
        expect((authSubsections.authentication_policies_emergency.schema as any).component).toBe(EmergencyAccessPage);

        expect(authSubsections.session_policies.url).toBe('authentication/session_policies');
        expect((authSubsections.session_policies.schema as any).component).toBe(SessionPoliciesPage);

        expect(reportingSubsections.sign_in_log.url).toBe('authentication/sign_in_log');
        expect((reportingSubsections.sign_in_log.schema as any).component).toBe(SignInLogPage);

        expect(envSubsections.session_lengths_redirect.url).toBe('environment/session_lengths');
        expect((envSubsections.session_lengths_redirect.schema as any).component).toBe(SessionLengthsRedirect);
    });

    test('flag off leaves System Console identical to today', () => {
        expect(evalCheck(authSubsections.authentication_policies.isHidden, flagOff)).toBe(true);
        expect(evalCheck(authSubsections.authentication_policies_emergency.isHidden, flagOff)).toBe(true);
        expect(evalCheck(authSubsections.session_policies.isHidden, flagOff)).toBe(true);
        expect(evalCheck(reportingSubsections.sign_in_log.isHidden, flagOff)).toBe(true);
        expect(evalCheck(envSubsections.session_lengths_redirect.isHidden, flagOff)).toBe(true);
        expect(evalCheck(envSubsections.session_lengths.isHidden, flagOff)).toBe(false);

        const mfaSettings = (authSubsections.mfa.schema as {settings: AdminDefinitionSetting[]}).settings;
        const drift = mfaSettings.find((s) => s.key === 'ConfigDriftBanner')!;
        const askAfterSso = mfaSettings.find((s) => s.key === 'ServiceSettings.AskMfaAfterSingleSignOn')!;
        expect((drift as any).component).toBe(ConfigDriftBanner);
        expect(evalCheck(drift.isHidden, flagOff)).toBe(true);
        expect(evalCheck(askAfterSso.isHidden, flagOff)).toBe(true);

        const openidSettings = (authSubsections.openid.schema as {settings: AdminDefinitionSetting[]}).settings;
        const oidcBanner = openidSettings.find((s) => s.key === 'OidcIdTokenWarningBanner')!;
        expect((oidcBanner as any).component).toBe(OidcIdTokenWarningBanner);
        expect(evalCheck(oidcBanner.isHidden, flagOff)).toBe(true);
    });

    test('flag on shows Release 1A pages, banners, and redirects Session Lengths', () => {
        expect(evalCheck(authSubsections.authentication_policies.isHidden, flagOn)).toBe(false);
        expect(evalCheck(authSubsections.authentication_policies_emergency.isHidden, flagOn)).toBe(false);
        expect(evalCheck(authSubsections.session_policies.isHidden, flagOn)).toBe(false);
        expect(evalCheck(reportingSubsections.sign_in_log.isHidden, flagOn)).toBe(false);
        expect(evalCheck(envSubsections.session_lengths_redirect.isHidden, flagOn)).toBe(false);
        expect(evalCheck(envSubsections.session_lengths.isHidden, flagOn)).toBe(true);

        const mfaSettings = (authSubsections.mfa.schema as {settings: AdminDefinitionSetting[]}).settings;
        expect(evalCheck(mfaSettings.find((s) => s.key === 'ConfigDriftBanner')!.isHidden, flagOn)).toBe(false);
        expect(evalCheck(mfaSettings.find((s) => s.key === 'ServiceSettings.AskMfaAfterSingleSignOn')!.isHidden, flagOn)).toBe(false);

        const openidSettings = (authSubsections.openid.schema as {settings: AdminDefinitionSetting[]}).settings;
        expect(evalCheck(openidSettings.find((s) => s.key === 'OidcIdTokenWarningBanner')!.isHidden, flagOn)).toBe(false);
    });

    test('enforces per-page permissions when flag is on', () => {
        const noAccess: ConsoleAccess = {read: {}, write: {}};
        expect(evalCheck(authSubsections.authentication_policies.isHidden, flagOn, enterpriseLicense, noAccess)).toBe(true);
        expect(evalCheck(authSubsections.authentication_policies_emergency.isHidden, flagOn, enterpriseLicense, noAccess)).toBe(true);
        expect(evalCheck(authSubsections.session_policies.isHidden, flagOn, enterpriseLicense, noAccess)).toBe(true);
        expect(evalCheck(reportingSubsections.sign_in_log.isHidden, flagOn, enterpriseLicense, noAccess)).toBe(true);

        const legacySessionLengthsOnly: ConsoleAccess = {
            read: {[RESOURCE_KEYS.ENVIRONMENT.SESSION_LENGTHS]: true},
            write: {},
        };
        expect(evalCheck(authSubsections.session_policies.isHidden, flagOn, enterpriseLicense, legacySessionLengthsOnly)).toBe(false);
        expect(evalCheck(envSubsections.session_lengths_redirect.isHidden, flagOn, enterpriseLicense, legacySessionLengthsOnly)).toBe(false);
    });
});
