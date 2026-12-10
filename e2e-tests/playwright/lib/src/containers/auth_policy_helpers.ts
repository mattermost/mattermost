// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export const WEBSOCKET_CLOSE_SESSION_EXPIRED = 4002;

export type KeycloakMfaConfig = {
    acrValues: string[];
    amrValues: string[];
    samlAuthnContextClassRef: string;
};

export function defaultKeycloakMfaConfig(): KeycloakMfaConfig {
    return {
        acrValues: ['urn:mace:incommon:iap:silver', 'phr'],
        amrValues: ['otp', 'mfa'],
        samlAuthnContextClassRef: 'urn:oasis:names:tc:SAML:2.0:ac:classes:TimeSyncToken',
    };
}

export function forwardedIpHeaders(ipAddress: string): Record<string, string> {
    return {
        'X-Forwarded-For': ipAddress,
        'X-Real-IP': ipAddress,
    };
}

export type WebSocketCloseCheckResult = {
    closed: boolean;
    code: number;
};

export function isSessionExpiredCloseCode(code: number): boolean {
    return code === WEBSOCKET_CLOSE_SESSION_EXPIRED;
}
