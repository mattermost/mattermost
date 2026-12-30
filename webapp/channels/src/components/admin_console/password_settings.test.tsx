// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, screen} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import React from 'react';

import type {AdminConfig, EnvironmentConfig} from '@mattermost/types/config';

import {renderWithContext} from 'tests/react_testing_utils';
import Constants from 'utils/constants';

import AuditLoggingCertificateUploadSetting from './audit_logging';
import PasswordSettings from './password_settings';

const mockInstallationStatus = jest.fn();
jest.mock('components/common/hooks/useGetCloudInstallationStatus', () => ({
    __esModule: true,
    default: () => ({status: mockInstallationStatus(), refetchStatus: jest.fn()}),
}));

jest.mock('actions/admin_actions', () => ({
    removeAuditCertificate: jest.fn(),
    uploadAuditCertificate: jest.fn(),
}));

type Flags = {lowercase?: boolean; uppercase?: boolean; number?: boolean; symbol?: boolean};

function makeConfig(flags: Flags, minimumLength = 8) {
    return {
        PasswordSettings: {
            MinimumLength: minimumLength,
            Lowercase: Boolean(flags.lowercase),
            Uppercase: Boolean(flags.uppercase),
            Number: Boolean(flags.number),
            Symbol: Boolean(flags.symbol),
            EnableForgotLink: true,
        },
        ServiceSettings: {MaximumLoginAttempts: 10},
        ExperimentalSettings: {RestrictSystemAdmin: false},
    } as unknown as AdminConfig;
}

function renderSettings(flags: Flags, minimumLength = 8) {
    return renderWithContext(
        <PasswordSettings
            config={makeConfig(flags, minimumLength)}
            environmentConfig={{} as unknown as EnvironmentConfig}
            setNavigationBlocked={jest.fn()}
            patchConfig={jest.fn()}
        />,
    );
}

const P = 'Your password must be 8-72 characters long';

// Every combination of requirements and the exact preview text it must produce.
const cases: Array<[string, Flags, string]> = [
    ['none', {}, `${P}.`],
    ['lowercase', {lowercase: true}, `${P} and include lowercase letters.`],
    ['uppercase', {uppercase: true}, `${P} and include uppercase letters.`],
    ['number', {number: true}, `${P} and include numbers.`],
    ['symbol', {symbol: true}, `${P} and include special characters.`],
    ['lowercase+uppercase', {lowercase: true, uppercase: true}, `${P} and include both lowercase and uppercase letters.`],
    ['lowercase+number', {lowercase: true, number: true}, `${P} and include lowercase letters and numbers.`],
    ['lowercase+symbol', {lowercase: true, symbol: true}, `${P} and include lowercase letters and special characters.`],
    ['uppercase+number', {uppercase: true, number: true}, `${P} and include uppercase letters, and numbers.`],
    ['uppercase+symbol', {uppercase: true, symbol: true}, `${P} and include uppercase letters, and special characters.`],
    ['number+symbol', {number: true, symbol: true}, `${P} and include numbers and special characters.`],
    ['lowercase+uppercase+number', {lowercase: true, uppercase: true, number: true}, `${P} and include both lowercase and uppercase letters, and numbers.`],
    ['lowercase+uppercase+symbol', {lowercase: true, uppercase: true, symbol: true}, `${P} and include both lowercase and uppercase letters, and special characters.`],
    ['lowercase+number+symbol', {lowercase: true, number: true, symbol: true}, `${P} and include lowercase letters, numbers, and special characters.`],
    ['uppercase+number+symbol', {uppercase: true, number: true, symbol: true}, `${P} and include uppercase letters, numbers, and special characters.`],
    ['all', {lowercase: true, uppercase: true, number: true, symbol: true}, `${P} and include both lowercase and uppercase letters, numbers, and special characters.`],
];

describe('components/admin_console/PasswordSettings error message preview', () => {
    test.each(cases)('renders the preview for requirements: %s', (_name, flags, text) => {
        renderSettings(flags);

        expect(screen.getByText(text)).toBeInTheDocument();
    });

    test('out of range minimum length shows the invalid-length notice instead', () => {
        renderSettings({lowercase: true}, Constants.MAX_PASSWORD_LENGTH + 1);

        expect(screen.getByText('Invalid minimum length, cannot show preview.')).toBeInTheDocument();
        expect(screen.queryByText(/characters long/)).not.toBeInTheDocument();
    });

    test('toggling checkboxes updates the preview', async () => {
        renderSettings({});

        await userEvent.click(screen.getByLabelText('At least one number'));
        expect(screen.getByText(`${P} and include numbers.`)).toBeInTheDocument();

        await userEvent.click(screen.getByLabelText('At least one lowercase letter'));
        expect(screen.getByText(`${P} and include lowercase letters and numbers.`)).toBeInTheDocument();

        await userEvent.click(screen.getByLabelText('At least one number'));
        expect(screen.getByText(`${P} and include lowercase letters.`)).toBeInTheDocument();
    });
});

describe('components/admin_console/audit_logging WithConditionalTooltip', () => {
    const TOOLTIP = 'A previous update is still in progress. Please wait.';

    // WithTooltip opens after a 400 ms delay, so absence is only meaningful once that has passed.
    const waitPastTooltipDelay = () => act(() => new Promise<void>((resolve) => setTimeout(resolve, 600)));

    function renderCert(disabled: boolean, status: string, value = '') {
        mockInstallationStatus.mockReturnValue(status);
        return renderWithContext(
            <AuditLoggingCertificateUploadSetting
                id='cert'
                value={value}
                onChange={jest.fn()}
                disabled={disabled}
                setByEnv={false}
                label='Certificate'
                helpText={<span>{'help'}</span>}
            />,
        );
    }

    test('shows tooltip on hover when an update is in progress and setting is enabled', async () => {
        renderCert(false, 'creation-requested');

        await userEvent.hover(screen.getByText('Certificate'));
        expect(await screen.findByText(TOOLTIP)).toBeInTheDocument();
    });

    test('shows tooltip for the remove variant when a certificate exists', async () => {
        renderCert(false, 'updating', 'cert.pem');

        await userEvent.hover(screen.getByText('Certificate'));
        expect(await screen.findByText(TOOLTIP)).toBeInTheDocument();
    });
    test('no tooltip when installation is stable', async () => {
        renderCert(false, 'stable');

        await userEvent.hover(screen.getByText('Certificate'));
        await waitPastTooltipDelay();
        expect(screen.queryByText(TOOLTIP)).not.toBeInTheDocument();
    });

    test('no tooltip when setting is disabled even if update in progress', async () => {
        renderCert(true, 'updating');

        await userEvent.hover(screen.getByText('Certificate'));
        await waitPastTooltipDelay();
        expect(screen.queryByText(TOOLTIP)).not.toBeInTheDocument();
    });
});
