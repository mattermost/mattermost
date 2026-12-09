// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

jest.mock('utils/browser_history');

import React from 'react';

import MfaSection from 'components/user_settings/security/mfa_section/mfa_section';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';

describe('MfaSection', () => {
    const baseProps = {
        active: true,
        areAllSectionsInactive: false,
        mfaActive: false,
        mfaAvailable: true,
        mfaEnforced: false,
        updateSection: jest.fn(),
        actions: {
            deactivateMfa: jest.fn(() => Promise.resolve({})),
        },
    };

    describe('rendering', () => {
        test('when section is expanded with a server error', async () => {
            const props = {
                ...baseProps,
                mfaActive: true,
                actions: {
                    deactivateMfa: jest.fn(() => Promise.resolve({error: {message: 'An error has occurred'}})),
                },
            };
            renderWithContext(<MfaSection {...props}/>);

            await userEvent.click(screen.getByText('Remove MFA from Account'));

            await waitFor(() => {
                expect(screen.getByText('An error has occurred')).toBeInTheDocument();
            });
        });

        describe('in a session that started with a passkey', () => {
            beforeEach(() => {
                document.cookie = 'MMLOGINMETHOD=passkey';
            });

            afterEach(() => {
                document.cookie = 'MMLOGINMETHOD=; expires=Thu, 01 Jan 1970 00:00:00 GMT';
            });

            test.each([true, false])('shows a hint instead of the MFA controls when mfaActive is %s', (mfaActive) => {
                renderWithContext(
                    <MfaSection
                        {...baseProps}
                        mfaActive={mfaActive}
                    />,
                );

                expect(screen.getByText('You logged in with a passkey. To change multi-factor authentication, log out and log in with your password.')).toBeInTheDocument();
                expect(screen.queryByText('Add MFA to Account')).not.toBeInTheDocument();
                expect(screen.queryByText('Remove MFA from Account')).not.toBeInTheDocument();
                expect(screen.queryByText('Reset MFA on Account')).not.toBeInTheDocument();
                expect(screen.queryByText(/^(Adding|Removing) multi-factor authentication/)).not.toBeInTheDocument();
            });
        });
    });

    describe('setupMfa', () => {
        it('should send to setup page', async () => {
            renderWithContext(<MfaSection {...baseProps}/>);

            await userEvent.click(screen.getByText('Add MFA to Account'));

            expect(getHistory().push).toHaveBeenCalledWith('/mfa/setup');
        });
    });

    describe('removeMfa', () => {
        it('on success, should close section and clear state', async () => {
            const props = {
                ...baseProps,
                mfaActive: true,
            };

            renderWithContext(<MfaSection {...props}/>);

            await userEvent.click(screen.getByText('Remove MFA from Account'));

            await waitFor(() => {
                expect(baseProps.updateSection).toHaveBeenCalledWith('');
            });
            expect(screen.queryByText(/error/i)).not.toBeInTheDocument();
            expect(getHistory().push).not.toHaveBeenCalled();
        });

        it('on success, should send to setup page if MFA enforcement is enabled', async () => {
            const props = {
                ...baseProps,
                mfaActive: true,
                mfaEnforced: true,
            };

            renderWithContext(<MfaSection {...props}/>);

            await userEvent.click(screen.getByText('Reset MFA on Account'));

            await waitFor(() => {
                expect(getHistory().push).toHaveBeenCalledWith('/mfa/setup');
            });
            expect(baseProps.updateSection).not.toHaveBeenCalled();
        });

        it('on error, should show error', async () => {
            const error = {message: 'An error occurred'};

            const props = {
                ...baseProps,
                mfaActive: true,
                actions: {
                    deactivateMfa: jest.fn(() => Promise.resolve({error})),
                },
            };

            renderWithContext(<MfaSection {...props}/>);

            await userEvent.click(screen.getByText('Remove MFA from Account'));

            await waitFor(() => {
                expect(screen.getByText('An error occurred')).toBeInTheDocument();
            });
            expect(baseProps.updateSection).not.toHaveBeenCalled();
        });
    });
});
