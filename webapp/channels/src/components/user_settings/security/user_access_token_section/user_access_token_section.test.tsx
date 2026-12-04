// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {render} from '@testing-library/react';
import React from 'react';
import {IntlProvider} from 'react-intl';

import type {UserProfile} from '@mattermost/types/users';

import {
    clampExpiresAtToMaxLifetime,
    deriveTokenStatus,
    endOfLocalDayFromIsoDate,
    endOfLocalDayPlusDays,
    mapServerErrorIdToMessage,
    PRESET_DAYS,
} from 'components/common/token_expiry_picker/token_expiry';

import {fireEvent, renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import UserAccessTokenSection from './user_access_token_section';

describe('user_access_token_section helpers', () => {
    // Freeze time so date arithmetic (Date.now, endOfLocalDayPlusDays) doesn't
    // flake across midnight boundaries. 2026-06-15T12:00 local sits in the
    // middle of a day with no DST transitions.
    const FROZEN_NOW = new Date(2026, 5, 15, 12, 0, 0).getTime();

    beforeAll(() => {
        jest.useFakeTimers().setSystemTime(FROZEN_NOW);
    });

    afterAll(() => {
        jest.useRealTimers();
    });

    describe('deriveTokenStatus', () => {
        test('inactive when is_active=false, regardless of expires_at', () => {
            expect(deriveTokenStatus({is_active: false})).toBe('inactive');
            expect(deriveTokenStatus({is_active: false, expires_at: FROZEN_NOW + 1_000_000})).toBe('inactive');
            expect(deriveTokenStatus({is_active: false, expires_at: FROZEN_NOW - 1_000_000})).toBe('inactive');
        });

        test('expired when active and expires_at is in the past', () => {
            expect(deriveTokenStatus({is_active: true, expires_at: FROZEN_NOW - 1_000})).toBe('expired');
        });

        test('active when no expires_at, expires_at=0, or future expires_at', () => {
            expect(deriveTokenStatus({is_active: true})).toBe('active');
            expect(deriveTokenStatus({is_active: true, expires_at: 0})).toBe('active');
            expect(deriveTokenStatus({is_active: true, expires_at: FROZEN_NOW + 1_000_000})).toBe('active');
        });
    });

    describe('mapServerErrorIdToMessage', () => {
        const renderNode = (node: React.ReactNode) => render(
            <IntlProvider locale='en'>{node as React.ReactElement<any>}</IntlProvider>,
        ).container.textContent;

        test('maps expires_at_required (short and app_error variants)', () => {
            expect(renderNode(mapServerErrorIdToMessage('expires_at_required'))).toBe('An expiry date is required.');
            expect(renderNode(mapServerErrorIdToMessage('app.user_access_token.expires_at_required.app_error'))).toBe('An expiry date is required.');
        });

        test('maps expires_at_in_past (short and app_error variants)', () => {
            expect(renderNode(mapServerErrorIdToMessage('expires_at_in_past'))).toBe('Expiry must be in the future.');
            expect(renderNode(mapServerErrorIdToMessage('app.user_access_token.expires_at_in_past.app_error'))).toBe('Expiry must be in the future.');
        });

        test('maps expires_at_too_far with the maxDays interpolated', () => {
            expect(renderNode(mapServerErrorIdToMessage('expires_at_too_far', 30))).toBe('Expiry can be at most 30 days from now.');
            expect(renderNode(mapServerErrorIdToMessage('expires_at_too_far', 1))).toBe('Expiry can be at most 1 day from now.');
            expect(renderNode(mapServerErrorIdToMessage('app.user_access_token.expires_at_too_far.app_error', 30))).toBe('Expiry can be at most 30 days from now.');
        });

        test('returns null for unknown or missing ids', () => {
            expect(mapServerErrorIdToMessage(undefined)).toBeNull();
            expect(mapServerErrorIdToMessage('some.unrelated.error')).toBeNull();
        });
    });

    describe('endOfLocalDayPlusDays', () => {
        test('returns end-of-local-day on the Nth future day', () => {
            const ts = endOfLocalDayPlusDays(7);
            const d = new Date(ts);
            expect(d.getHours()).toBe(23);
            expect(d.getMinutes()).toBe(59);
            expect(d.getSeconds()).toBe(59);

            const expected = new Date();
            expected.setDate(expected.getDate() + 7);
            expect(d.toDateString()).toBe(expected.toDateString());
        });

        test('handles 0 days as end of today', () => {
            const ts = endOfLocalDayPlusDays(0);
            const d = new Date(ts);
            expect(d.toDateString()).toBe(new Date().toDateString());
        });
    });

    describe('endOfLocalDayFromIsoDate', () => {
        test('parses YYYY-MM-DD as local end-of-day', () => {
            const ts = endOfLocalDayFromIsoDate('2026-12-31');
            const d = new Date(ts);
            expect(d.getFullYear()).toBe(2026);
            expect(d.getMonth()).toBe(11);
            expect(d.getDate()).toBe(31);
            expect(d.getHours()).toBe(23);
            expect(d.getMinutes()).toBe(59);
        });

        test('returns 0 for malformed input', () => {
            expect(endOfLocalDayFromIsoDate('')).toBe(0);
            expect(endOfLocalDayFromIsoDate('not-a-date')).toBe(0);
            expect(endOfLocalDayFromIsoDate('2026-13')).toBe(0);
        });
    });

    describe('PRESET_DAYS', () => {
        test('exposes the preset durations used by the UI', () => {
            expect(PRESET_DAYS).toEqual({'7d': 7, '30d': 30, '90d': 90, '1y': 365});
        });
    });

    describe('clampExpiresAtToMaxLifetime', () => {
        const MS_PER_DAY = 24 * 60 * 60 * 1000;

        test('returns the value unchanged when no maximum lifetime is set', () => {
            const sevenDays = endOfLocalDayPlusDays(7);
            expect(clampExpiresAtToMaxLifetime(sevenDays, 0)).toBe(sevenDays);
        });

        test('returns 0 (never-expiring) unchanged', () => {
            expect(clampExpiresAtToMaxLifetime(0, 30)).toBe(0);
        });

        test('leaves an in-range expiry below the cap unchanged', () => {
            const sevenDays = endOfLocalDayPlusDays(7);
            expect(clampExpiresAtToMaxLifetime(sevenDays, 30)).toBe(sevenDays);
        });

        test('clamps the end-of-day preset equal to the cap down to the server cap', () => {
            // endOfLocalDayPlusDays(30) is end-of-day, ~12h past the exact 30-day cap.
            expect(clampExpiresAtToMaxLifetime(endOfLocalDayPlusDays(30), 30)).toBe(FROZEN_NOW + (30 * MS_PER_DAY));
        });

        test('clamps an over-the-cap custom date down to the server cap', () => {
            expect(clampExpiresAtToMaxLifetime(endOfLocalDayFromIsoDate('2027-01-01'), 30)).toBe(FROZEN_NOW + (30 * MS_PER_DAY));
        });
    });
});

describe('UserAccessTokenSection component', () => {
    // Same frozen "now" as the helper tests so date arithmetic
    // (Date.now, custom-date comparisons) is deterministic.
    const FROZEN_NOW = new Date(2026, 5, 15, 12, 0, 0).getTime();
    const DAY_MS = 24 * 60 * 60 * 1000;

    afterEach(() => {
        Object.defineProperty(navigator, 'clipboard', {configurable: true, value: undefined});
    });

    beforeAll(() => {
        jest.useFakeTimers().setSystemTime(FROZEN_NOW);
    });

    afterAll(() => {
        jest.useRealTimers();
    });

    type SectionProps = React.ComponentProps<typeof UserAccessTokenSection>;

    const getBaseProps = (overrides: Partial<SectionProps> = {}): SectionProps => ({
        user: TestHelper.getUserMock({id: 'user_id', roles: ''}) as UserProfile,
        active: true,
        areAllSectionsInactive: false,
        updateSection: jest.fn(),
        userAccessTokens: {},
        maxLifetimeDays: 0,
        setRequireConfirm: jest.fn(),
        actions: {
            getUserAccessTokensForUser: jest.fn(),
            createUserAccessToken: jest.fn().mockResolvedValue({data: {}}),
            revokeUserAccessToken: jest.fn().mockResolvedValue({}),
            enableUserAccessToken: jest.fn().mockResolvedValue({}),
            disableUserAccessToken: jest.fn().mockResolvedValue({}),
            rotateUserAccessToken: jest.fn().mockResolvedValue({data: {}}),
            clearUserAccessTokens: jest.fn(),
        },
        ...overrides,
    });

    const renderSection = (overrides: Partial<SectionProps> = {}) => {
        const props = getBaseProps(overrides);
        const {container} = renderWithContext(<UserAccessTokenSection {...props}/>);
        return {props, container};
    };

    const startCreating = () => {
        fireEvent.click(screen.getByText('Create Token'));
    };

    const change = (container: HTMLElement, selector: string, value: string) => {
        fireEvent.change(container.querySelector(selector)!, {target: {value}});
    };

    // The expiry preset is a compass-ui Select: open its menu, then pick an option
    // (options select on pointer up).
    const openExpiryMenu = (id: string) => {
        fireEvent.click(document.querySelector(`#${id}`)!);
    };

    const choosePreset = (id: string, label: string) => {
        openExpiryMenu(id);
        fireEvent.pointerUp(screen.getByRole('option', {name: label}));
    };

    const clickSave = () => {
        fireEvent.click(screen.getByText('Save'));
    };

    describe('create form validation branches', () => {
        test('disables Save until a description is provided', () => {
            const {container} = renderSection();
            startCreating();

            expect(screen.getByText('Save').closest('button')).toBeDisabled();

            change(container, '#newTokenDescription', 'my token');
            expect(screen.getByText('Save').closest('button')).toBeEnabled();
        });

        test('keeps Save disabled for a whitespace-only description', () => {
            const {container} = renderSection();
            startCreating();
            change(container, '#newTokenDescription', '   ');
            expect(screen.getByText('Save').closest('button')).toBeDisabled();
        });

        test('requires a date when the custom preset is chosen but left empty', () => {
            const {container} = renderSection();
            startCreating();
            change(container, '#newTokenDescription', 'my token');
            choosePreset('newTokenExpiry', 'Custom date…');
            change(container, '#newTokenExpiryCustom', '');
            clickSave();
            expect(screen.getByText('An expiry date is required.')).toBeInTheDocument();
        });

        test('rejects a custom date in the past', () => {
            const {container} = renderSection();
            startCreating();
            change(container, '#newTokenDescription', 'my token');
            choosePreset('newTokenExpiry', 'Custom date…');
            change(container, '#newTokenExpiryCustom', '2020-01-01');
            clickSave();
            expect(screen.getByText('Expiry must be in the future.')).toBeInTheDocument();
        });

        test('rejects a custom date beyond maxLifetimeDays', () => {
            const {container} = renderSection({maxLifetimeDays: 30});
            startCreating();
            change(container, '#newTokenDescription', 'my token');
            choosePreset('newTokenExpiry', 'Custom date…');
            change(container, '#newTokenExpiryCustom', '2027-01-01');
            clickSave();
            expect(screen.getByText('Expiry can be at most 30 days from now.')).toBeInTheDocument();
        });

        test('does not submit when validation fails', () => {
            const {props} = renderSection();
            startCreating();
            clickSave();
            expect(props.actions.createUserAccessToken).not.toHaveBeenCalled();
        });

        test('announces a newly created token secret and copies it', async () => {
            const writeText = jest.fn().mockResolvedValue(undefined);
            Object.defineProperty(navigator, 'clipboard', {configurable: true, value: {writeText}});
            const createUserAccessToken = jest.fn().mockResolvedValue({data: {id: 'created-token-id', description: 'my token', is_active: true, token: 'created-secret'}});
            const {container} = renderSection({
                actions: {...getBaseProps().actions, createUserAccessToken},
            });

            startCreating();
            change(container, '#newTokenDescription', 'my token');
            clickSave();

            expect(await screen.findByText(/created-secret/)).toBeInTheDocument();
            expect(screen.getByText(/created-secret/).closest('[role="alert"]')).toHaveTextContent('Please copy the access token below');

            fireEvent.click(screen.getByRole('button', {name: 'Copy Token'}));

            expect(writeText).toHaveBeenCalledWith('created-secret');
            expect(await screen.findByRole('button', {name: 'Copied'})).toBeInTheDocument();
        });

        test('surfaces the expiry error inline and disables Save when a custom date is cleared, without clicking Save', () => {
            const {container} = renderSection();
            startCreating();
            change(container, '#newTokenDescription', 'my token');
            choosePreset('newTokenExpiry', 'Custom date…');
            change(container, '#newTokenExpiryCustom', '');

            // The error appears and Save is disabled without the user having to click
            // through Save and the create-confirmation modal first.
            expect(screen.getByText('An expiry date is required.')).toBeInTheDocument();
            expect(screen.getByText('Save').closest('button')).toBeDisabled();
        });

        test('re-enables Save and clears the inline error once a valid custom date is entered', () => {
            const {container} = renderSection({maxLifetimeDays: 30});
            startCreating();
            change(container, '#newTokenDescription', 'my token');
            choosePreset('newTokenExpiry', 'Custom date…');
            change(container, '#newTokenExpiryCustom', '');
            expect(screen.getByText('Save').closest('button')).toBeDisabled();

            change(container, '#newTokenExpiryCustom', '2026-06-20');
            expect(screen.queryByText('An expiry date is required.')).not.toBeInTheDocument();
            expect(screen.getByText('Save').closest('button')).toBeEnabled();
        });
    });

    describe('expiry enforcement (implied by maxLifetimeDays > 0)', () => {
        test('hides the "No expiry" option and shows the enforced hint when a maximum lifetime is set', () => {
            renderSection({maxLifetimeDays: 30});
            startCreating();
            openExpiryMenu('newTokenExpiry');
            expect(screen.queryByRole('option', {name: 'No expiry'})).not.toBeInTheDocument();
            expect(screen.getByText('Your administrator requires all personal access tokens to have an expiry date.')).toBeInTheDocument();
        });

        test('offers the "No expiry" option when no maximum lifetime is set', () => {
            renderSection({maxLifetimeDays: 0});
            startCreating();
            openExpiryMenu('newTokenExpiry');
            expect(screen.getByRole('option', {name: 'No expiry'})).toBeInTheDocument();
        });
    });

    describe('maxLifetimeDays preset filtering', () => {
        test('hides presets longer than the configured maximum and shows the hint', () => {
            renderSection({maxLifetimeDays: 30});
            startCreating();
            openExpiryMenu('newTokenExpiry');
            expect(screen.getByRole('option', {name: '7 days'})).toBeInTheDocument();
            expect(screen.getByRole('option', {name: '30 days'})).toBeInTheDocument();
            expect(screen.queryByRole('option', {name: '90 days'})).not.toBeInTheDocument();
            expect(screen.queryByRole('option', {name: '1 year'})).not.toBeInTheDocument();
            expect(screen.getByText('Tokens can be valid for up to 30 days.')).toBeInTheDocument();
        });

        test('shows all presets when no maximum is configured', () => {
            renderSection({maxLifetimeDays: 0});
            startCreating();
            openExpiryMenu('newTokenExpiry');
            expect(screen.getByRole('option', {name: '7 days'})).toBeInTheDocument();
            expect(screen.getByRole('option', {name: '30 days'})).toBeInTheDocument();
            expect(screen.getByRole('option', {name: '90 days'})).toBeInTheDocument();
            expect(screen.getByRole('option', {name: '1 year'})).toBeInTheDocument();
        });
    });

    describe('token list status display', () => {
        test('shows an Active badge and "Never" for an active token without expiry', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'desc', is_active: true}}});
            expect(screen.getByText('Active')).toBeInTheDocument();
            expect(screen.getByText(/Never/)).toBeInTheDocument();
        });

        test('shows an Expired badge for an active token whose expiry has passed', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'desc', is_active: true, expires_at: FROZEN_NOW - DAY_MS}}});
            expect(screen.getByText('Expired')).toBeInTheDocument();
        });

        test('shows a Disabled badge for an inactive token', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'desc', is_active: false, expires_at: FROZEN_NOW + DAY_MS}}});
            expect(screen.getByText('Disabled')).toBeInTheDocument();
        });

        test('shows an "expires soon" warning for a token within 7 days of expiry', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'desc', is_active: true, expires_at: FROZEN_NOW + (3 * DAY_MS)}}});
            expect(screen.getByText('Active')).toBeInTheDocument();
            expect(screen.getByText('Expires in 3 days')).toBeInTheDocument();
        });

        test('does not show a Regenerate link for a disabled token', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'desc', is_active: false}}});
            expect(screen.queryByText('Regenerate')).not.toBeInTheDocument();
        });
    });

    describe('regenerate token', () => {
        test('shows a confirmation modal naming the token before regenerating', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}}});

            fireEvent.click(screen.getByText('Regenerate'));

            expect(screen.getByText('Regenerate Token?')).toBeInTheDocument();
            expect(screen.getByText(/Are you sure you want to regenerate/)).toBeInTheDocument();
        });

        test('rotates the token and displays the new secret on confirmation', async () => {
            const rotateUserAccessToken = jest.fn().mockResolvedValue({data: {id: 't1', description: 'my token', is_active: true, token: 'new-secret'}});
            const setRequireConfirm = jest.fn();
            renderSection({
                userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}},
                setRequireConfirm,
                actions: {...getBaseProps().actions, rotateUserAccessToken},
            });

            fireEvent.click(screen.getByText('Regenerate'));
            fireEvent.click(screen.getByText('Yes, Regenerate'));

            expect(setRequireConfirm).toHaveBeenCalledWith(true, expect.any(Function));
            expect(await screen.findByText(/new-secret/)).toBeInTheDocument();
            expect(screen.getByLabelText('Copy Token')).toBeInTheDocument();
            expect(rotateUserAccessToken).toHaveBeenCalledWith('t1', undefined);
        });

        test('lets the user pick a new expiry before regenerating', async () => {
            const rotateUserAccessToken = jest.fn().mockResolvedValue({data: {id: 't1', description: 'my token', is_active: true, token: 'new-secret'}});
            renderSection({
                userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}},
                actions: {...getBaseProps().actions, rotateUserAccessToken},
            });

            fireEvent.click(screen.getByText('Regenerate'));
            choosePreset('regenerateTokenExpiry', '7 days');
            fireEvent.click(screen.getByText('Yes, Regenerate'));

            await screen.findByText(/new-secret/);
            expect(rotateUserAccessToken).toHaveBeenCalledWith('t1', endOfLocalDayPlusDays(7));
        });

        test('disables the confirm button until a required custom expiry date is chosen', () => {
            renderSection({
                maxLifetimeDays: 30,
                userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}},
            });

            fireEvent.click(screen.getByText('Regenerate'));
            choosePreset('regenerateTokenExpiry', 'Custom date…');
            change(document.body, '#regenerateTokenExpiryCustom', '');

            expect(screen.getByText('Yes, Regenerate').closest('button')).toBeDisabled();
        });

        test('shows the server error message when rotation fails', async () => {
            const rotateUserAccessToken = jest.fn().mockResolvedValue({error: {message: 'rotate failed'}});
            renderSection({
                userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}},
                actions: {...getBaseProps().actions, rotateUserAccessToken},
            });

            fireEvent.click(screen.getByText('Regenerate'));
            fireEvent.click(screen.getByText('Yes, Regenerate'));

            expect(await screen.findByText('rotate failed')).toBeInTheDocument();
        });
    });

    describe('section notices', () => {
        test('shows the one-time token warning with the token details after creating a token', async () => {
            const createUserAccessToken = jest.fn().mockResolvedValue({data: {id: 'created-token-id', description: 'my token', is_active: true, token: 'created-secret'}});
            const {container} = renderSection({
                actions: {...getBaseProps().actions, createUserAccessToken},
            });

            startCreating();
            change(container, '#newTokenDescription', 'my token');
            clickSave();

            expect(await screen.findByText("Please copy the access token below. You won't be able to see it again!")).toBeVisible();
            expect(screen.getByText(/Token Description:\s*my token/)).toBeVisible();
            expect(screen.getByText(/Token ID:\s*created-token-id/)).toBeVisible();
            expect(screen.getByText(/created-secret/)).toBeVisible();
        });

        test('warns before creating a token with System Admin permissions and only creates it once confirmed', async () => {
            const createUserAccessToken = jest.fn().mockResolvedValue({data: {id: 'created-token-id', description: 'admin token', is_active: true, token: 'admin-secret'}});
            const {container} = renderSection({
                user: TestHelper.getUserMock({id: 'user_id', roles: 'system_admin'}) as UserProfile,
                actions: {...getBaseProps().actions, createUserAccessToken},
            });

            startCreating();
            change(container, '#newTokenDescription', 'admin token');
            clickSave();

            expect(screen.getByText('Create System Admin Personal Access Token')).toBeVisible();
            expect(screen.getByText(/You are generating a personal access token with System Admin permissions/)).toBeVisible();
            expect(createUserAccessToken).not.toHaveBeenCalled();

            fireEvent.click(screen.getByText('Yes, Create'));

            expect(await screen.findByText(/admin-secret/)).toBeVisible();
            expect(createUserAccessToken).toHaveBeenCalledTimes(1);
        });

        test('creates the token without a System Admin warning for a regular user', async () => {
            const {props, container} = renderSection();

            startCreating();
            change(container, '#newTokenDescription', 'my token');
            clickSave();

            expect(screen.queryByText('Create System Admin Personal Access Token')).not.toBeInTheDocument();
            await waitFor(() => expect(props.actions.createUserAccessToken).toHaveBeenCalledTimes(1));
        });

        test('warns that deleting a token cannot be undone and names the token', async () => {
            const revokeUserAccessToken = jest.fn().mockResolvedValue({});
            renderSection({
                userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}},
                actions: {...getBaseProps().actions, revokeUserAccessToken},
            });

            fireEvent.click(screen.getByText('Delete'));

            expect(screen.getByText('Delete Token?')).toBeVisible();
            expect(screen.getByText(/Any integrations using this token will no longer be able to access the Mattermost API/)).toBeVisible();
            expect(screen.getByText(/Are you sure you want to delete the/)).toBeVisible();
            expect(screen.getByText('my token', {selector: 'b'})).toBeVisible();

            fireEvent.click(screen.getByText('Yes, Delete'));

            await waitFor(() => expect(revokeUserAccessToken).toHaveBeenCalledWith('t1'));
        });

        test('warns that regenerating a token invalidates the current secret', () => {
            renderSection({userAccessTokens: {t1: {id: 't1', description: 'my token', is_active: true}}});

            fireEvent.click(screen.getByText('Regenerate'));

            expect(screen.getByText(/The current secret for this token will stop working immediately/)).toBeVisible();
        });
    });
});
