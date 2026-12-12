// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type Passkey = {
    id: string;
    user_id: string;
    name: string;
    create_at: number;

    // 0 means the passkey has never been used, either to log in or to confirm it as an existing passkey.
    last_used_at: number;

    // base64url, as the browser's credential manager knows them.
    credential_id: string;
    user_handle: string;
};

// Users who could add a passkey (active, not bots, not remote users) and how many of them have none.
export type PasskeyCoverage = {
    users: number;
    users_without_passkey: number;
};

// The WebAuthn JSON forms are declared here rather than taken from lib.dom, which has them only
// from TypeScript 5.7, while this package supports TypeScript 4.3 and up. Only DOM names that
// 4.3 already declares are used. Binary fields are base64url strings.
type PasskeyCredentialDescriptorJSON = {
    id: string;
    type: string;
    transports?: string[];
};

export type PasskeyCreationOptionsJSON = {
    challenge: string;
    rp: {id?: string; name: string};
    user: {id: string; name: string; displayName: string};
    pubKeyCredParams: PublicKeyCredentialParameters[];
    timeout?: number;
    excludeCredentials?: PasskeyCredentialDescriptorJSON[];
    authenticatorSelection?: AuthenticatorSelectionCriteria;
    attestation?: string;
    extensions?: Record<string, unknown>;
    hints?: string[];
};

export type PasskeyRequestOptionsJSON = {
    challenge: string;
    rpId?: string;
    allowCredentials?: PasskeyCredentialDescriptorJSON[];
    timeout?: number;
    userVerification?: string;
    extensions?: Record<string, unknown>;
    hints?: string[];
};

export type PasskeyRegistrationOptions = {
    ceremony_id: string;
    options: {publicKey: PasskeyCreationOptionsJSON};
};

// Registration result in the WebAuthn JSON form the server parses. Binary fields are base64url.
export type PasskeyRegistrationCredential = {
    id: string;
    rawId: string;
    type: string;
    authenticatorAttachment: string | null;
    clientExtensionResults: AuthenticationExtensionsClientOutputs;
    response: {
        clientDataJSON: string;
        attestationObject: string;
        transports: string[];
    };
};

export type PasskeyLoginOptions = {
    ceremony_id: string;
    options: {publicKey: PasskeyRequestOptionsJSON};
};

export type PasskeyEnrollmentTicket = {
    ticket: string;
    expire_at: number;
};

// Sign-in result in the WebAuthn JSON form the server parses. Binary fields are base64url.
export type PasskeyAssertionCredential = {
    id: string;
    rawId: string;
    type: string;
    authenticatorAttachment: string | null;
    clientExtensionResults: AuthenticationExtensionsClientOutputs;
    response: {
        clientDataJSON: string;
        authenticatorData: string;
        signature: string;
        userHandle: string | null;
    };
};
