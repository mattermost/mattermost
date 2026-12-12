// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Audit} from '@mattermost/types/audits';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import FormatAudit from '../format_audit';

describe('UserRow passkey entries', () => {
    const renderAudit = (action: string, extraInfo: string) => {
        const audit: Audit = {
            id: 'a1',
            create_at: Date.UTC(2026, 0, 15, 12),
            user_id: 'u1',
            action,
            extra_info: extraInfo,
            ip_address: '127.0.0.1',
            session_id: 's1',
        };
        renderWithContext(
            <table>
                <tbody>
                    <FormatAudit
                        audit={audit}
                        showUserId={false}
                        showIp={false}
                        showSession={false}
                    />
                </tbody>
            </table>,
        );
    };

    test.each([
        ['/api/v4/users/login/passkey/finish', 'success session_user=u1', 'Successfully logged in with a passkey'],
        ['/api/v4/users/login/passkey/finish', 'failure', 'Failed passkey login attempt'],
        ['/api/v4/users/me/passkeys/registration/finish', 'success session_user=u1', 'Added a passkey'],
        ['/api/v4/users/u1abcdefghijklmnopqrstuvw/passkeys/registration/finish', 'success session_user=u1', 'Added a passkey'],
        ['/api/v4/users/passkeys/enrollment/registration/finish', 'success', 'Added a passkey'],
        ['/api/v4/users/me/passkeys/pk1abcdefghijklmnopqrstuvw', 'success session_user=u1', 'Removed a passkey'],
        ['/api/v4/users/u1abcdefghijklmnopqrstuvw/passkeys/pk1abcdefghijklmnopqrstuvw', 'success session_user=admin', 'Removed a passkey'],
    ])('%s with %s reads "%s"', (action, extraInfo, label) => {
        renderAudit(action, extraInfo);

        expect(screen.getByText(label)).toBeInTheDocument();
    });
});
