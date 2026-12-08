// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';

export const sharedMessages = defineMessages({
    title: {
        id: 'passkey_enrollment.title',
        defaultMessage: 'Add a passkey',
        description: 'Title of the page that offers to add a passkey, shown after login and when opened from the Mattermost app.',
    },
    body: {
        id: 'passkey_enrollment.body',
        defaultMessage: 'Sign in with your fingerprint, face or screen lock. A passkey also lets you sign in if your usual sign-in method is unavailable.',
        description: 'Explanation on the page that offers to add a passkey, shown after login and when opened from the Mattermost app.',
    },
    add: {
        id: 'passkey_enrollment.add',
        defaultMessage: 'Add passkey',
        description: 'Button, on the page shown after login and when opened from the Mattermost app, that starts adding a passkey.',
    },
    useExisting: {
        id: 'passkey_enrollment.useExisting',
        defaultMessage: 'I already have a passkey',
        description: 'Button, on the page shown after login and when opened from the Mattermost app, for a user who already has a passkey for this account, for example one synced from another device; it checks the passkey instead of adding a duplicate.',
    },
    noneRegistered: {
        id: 'passkey_enrollment.noneRegistered',
        defaultMessage: 'You don\'t have a passkey for this account yet. Add one instead.',
        description: 'Error shown when the user says they already have a passkey but their account has none.',
    },
    invalidCredential: {
        id: 'passkey_enrollment.invalidCredential',
        defaultMessage: 'That passkey doesn\'t belong to your account on this server. Choose another, or add a new one.',
        description: 'Error shown when the passkey the user chose is not one of their account\'s passkeys.',
    },
});

// For verifying an existing passkey only: adding a passkey also returns invalid_credential, for an attestation the server cannot verify, and "doesn't belong to your account" would be wrong there.
export const verifyErrors: Record<string, typeof sharedMessages.noneRegistered> = {
    'app.passkey.none_registered.app_error': sharedMessages.noneRegistered,
    'app.passkey.invalid_credential.app_error': sharedMessages.invalidCredential,
};
