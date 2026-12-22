// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';
import type {IntlShape, MessageDescriptor} from 'react-intl';

const providerLabels = defineMessages({
    email: {id: 'admin.auth_policies.provider.email', defaultMessage: 'Username and password'},
    ldap: {id: 'admin.auth_policies.provider.ldap', defaultMessage: 'AD/LDAP'},
    saml: {id: 'admin.auth_policies.provider.saml', defaultMessage: 'SAML 2.0'},
    openid: {id: 'admin.auth_policies.provider.openid', defaultMessage: 'OpenID Connect'},
    gitlab: {id: 'admin.auth_policies.provider.gitlab', defaultMessage: 'GitLab'},
    google: {id: 'admin.auth_policies.provider.google', defaultMessage: 'Google'},
    office365: {id: 'admin.auth_policies.provider.office365', defaultMessage: 'Office 365'},
    magic_link: {id: 'admin.auth_policies.provider.magic_link', defaultMessage: 'Guest magic link'},
    passkey: {id: 'admin.auth_policies.provider.passkey', defaultMessage: 'Passkey'},
});

const mfaLabels = defineMessages({
    totp: {id: 'admin.auth_policies.mfa_method.totp', defaultMessage: 'Authenticator app'},
    provider: {id: 'admin.auth_policies.mfa_method.provider', defaultMessage: 'MFA at the sign-in provider'},
    passkey: {id: 'admin.auth_policies.mfa_method.passkey', defaultMessage: 'Signing in with a passkey'},
    none: {id: 'admin.auth_policies.mfa_method.none', defaultMessage: 'None'},
});

const clientLabels = defineMessages({
    web: {id: 'admin.auth_policies.client.web', defaultMessage: 'Web browser'},
    desktop: {id: 'admin.auth_policies.client.desktop', defaultMessage: 'Desktop app'},
    mobile: {id: 'admin.auth_policies.client.mobile', defaultMessage: 'Mobile app'},
});

const settingLabels = defineMessages({
    asDefault: {id: 'admin.session_policies.as_default', defaultMessage: 'As Default'},
    notAllowed: {id: 'admin.session_policies.not_allowed', defaultMessage: 'Not allowed'},
    allowed: {id: 'admin.session_policies.allowed', defaultMessage: 'Allowed'},
    notUsed: {id: 'admin.session_policies.not_used', defaultMessage: 'Not used'},
    noLimit: {id: 'admin.session_policies.no_limit', defaultMessage: 'No limit'},
    on: {id: 'admin.session_policies.on', defaultMessage: 'On'},
    off: {id: 'admin.session_policies.off', defaultMessage: 'Off'},
    days: {id: 'admin.session_policies.days', defaultMessage: '{count, plural, one {# day} other {# days}}'},
    hours: {id: 'admin.session_policies.hours', defaultMessage: '{count, plural, one {# hour} other {# hours}}'},
    minutes: {id: 'admin.session_policies.minutes', defaultMessage: '{count, plural, one {# minute} other {# minutes}}'},
});

export const PROVIDER_IDS = Object.keys(providerLabels);

function label(intl: IntlShape, labels: Record<string, MessageDescriptor>, id: string): string {
    return Object.hasOwn(labels, id) ? intl.formatMessage(labels[id]) : id;
}

export const providerLabel = (intl: IntlShape, id: string) => label(intl, providerLabels, id);
export const mfaLabel = (intl: IntlShape, id: string) => label(intl, mfaLabels, id);
export const clientLabel = (intl: IntlShape, id: string) => label(intl, clientLabels, id);
export const settingLabel = (intl: IntlShape, id: Exclude<keyof typeof settingLabels, 'days' | 'hours' | 'minutes'>) => intl.formatMessage(settingLabels[id]);

export function onOffLabel(intl: IntlShape, value: boolean | null): string {
    if (value === null) {
        return settingLabel(intl, 'asDefault');
    }
    return settingLabel(intl, value ? 'on' : 'off');
}

export function minutesLabel(intl: IntlShape, minutes: number): string {
    if (minutes >= 1440 && minutes % 1440 === 0) {
        return intl.formatMessage(settingLabels.days, {count: minutes / 1440});
    }
    if (minutes >= 60 && minutes % 60 === 0) {
        return intl.formatMessage(settingLabels.hours, {count: minutes / 60});
    }
    return intl.formatMessage(settingLabels.minutes, {count: minutes});
}

export function sessionLengthLabel(intl: IntlShape, hours: number | null): string {
    if (hours === null) {
        return settingLabel(intl, 'asDefault');
    }
    return hours === 0 ? settingLabel(intl, 'notAllowed') : minutesLabel(intl, hours * 60);
}

export function optionalLimitLabel(intl: IntlShape, minutes: number | null): string {
    if (minutes === null) {
        return settingLabel(intl, 'asDefault');
    }
    return minutes === 0 ? settingLabel(intl, 'notUsed') : minutesLabel(intl, minutes);
}

export function concurrentLabel(intl: IntlShape, sessions: number | null): string {
    if (sessions === null) {
        return settingLabel(intl, 'asDefault');
    }
    return sessions === 0 ? settingLabel(intl, 'noLimit') : intl.formatNumber(sessions);
}

export function errorText(err: unknown, fallback: string): string {
    return err instanceof Error && err.message ? err.message : fallback;
}
