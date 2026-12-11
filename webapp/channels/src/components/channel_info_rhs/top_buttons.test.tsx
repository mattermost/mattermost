// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import Constants from 'utils/constants';

import TopButtons from './top_buttons';
import type {Props} from './top_buttons';

const mockOnCopyTextClick = jest.fn();
jest.mock('../common/hooks/useCopyText', () => {
    return jest.fn(() => {
        return {
            copiedRecently: false,
            copyError: '',
            onClick: mockOnCopyTextClick,
        };
    });
});

describe('channel_info_rhs/top_buttons', () => {
    const topButtonDefaultProps: Props = {
        channelType: Constants.OPEN_CHANNEL,
        channelURL: 'https://test.com',
        isFavorite: false,
        isMuted: false,
        isInManagedCategory: false,
        canAddPeople: true,
        actions: {
            addPeople: jest.fn(),
            toggleFavorite: jest.fn(),
            toggleMute: jest.fn(),
        },
    };

    test('should display and toggle Favorite', async () => {
        const toggleFavorite = jest.fn();

        // Unpressed
        const testProps: Props = {
            ...topButtonDefaultProps,
            actions: {
                ...topButtonDefaultProps.actions,
                toggleFavorite,
            },
        };

        const {rerender} = renderWithContext(
            <TopButtons
                {...testProps}
            />,
        );

        expect(screen.getByText('Favorite')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Favorite'})).toHaveAttribute('aria-pressed', 'false');
        await userEvent.click(screen.getByText('Favorite'));
        expect(toggleFavorite).toHaveBeenCalled();

        // Pressed: the name stays the same, only aria-pressed changes
        toggleFavorite.mockReset();
        testProps.isFavorite = true;
        rerender(
            <TopButtons
                {...testProps}
            />,
        );

        expect(screen.getByText('Favorite')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Favorite'})).toHaveAttribute('aria-pressed', 'true');
        await userEvent.click(screen.getByText('Favorite'));
        expect(toggleFavorite).toHaveBeenCalled();
    });

    test('should display and toggle Mute', async () => {
        const toggleMute = jest.fn();

        // Unpressed
        const testProps: Props = {
            ...topButtonDefaultProps,
            actions: {
                ...topButtonDefaultProps.actions,
                toggleMute,
            },
        };

        const {rerender} = renderWithContext(
            <TopButtons
                {...testProps}
            />,
        );

        expect(screen.getByText('Mute')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Mute'})).toHaveAttribute('aria-pressed', 'false');
        await userEvent.click(screen.getByText('Mute'));
        expect(toggleMute).toHaveBeenCalled();

        // Pressed: the name stays the same, only aria-pressed changes
        toggleMute.mockReset();
        testProps.isMuted = true;
        rerender(
            <TopButtons
                {...testProps}
            />,
        );

        expect(screen.getByText('Mute')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Mute'})).toHaveAttribute('aria-pressed', 'true');
        await userEvent.click(screen.getByText('Mute'));
        expect(toggleMute).toHaveBeenCalled();
    });

    test('should display Add People as a dialog trigger, not a toggle', async () => {
        const addPeople = jest.fn();

        const testProps = {
            ...topButtonDefaultProps,
            actions: {
                ...topButtonDefaultProps.actions,
                addPeople,
            },
        };

        renderWithContext(
            <TopButtons
                {...testProps}
            />,
        );

        const addPeopleButton = screen.getByRole('button', {name: 'Add People'});
        expect(addPeopleButton).toBeInTheDocument();
        expect(addPeopleButton).toHaveAttribute('aria-haspopup', 'dialog');
        expect(addPeopleButton).not.toHaveAttribute('aria-expanded');
        expect(addPeopleButton).not.toHaveAttribute('aria-pressed');
        await userEvent.click(addPeopleButton);
        expect(addPeople).toHaveBeenCalled();
    });
    test('should not Add People in DM', () => {
        const testProps: Props = {
            ...topButtonDefaultProps,
            channelType: Constants.DM_CHANNEL,
        };

        renderWithContext(
            <TopButtons
                {...testProps}
            />,
        );

        expect(screen.queryByText('Add People')).not.toBeInTheDocument();
    });

    test.each([
        ['allowed', true],
        ['denied', false],
    ])('should offer Add People in a GM only while starting conversations is %s', (_, allowed) => {
        renderWithContext(
            <TopButtons
                {...topButtonDefaultProps}
                channelType={Constants.GM_CHANNEL}
                canAddPeople={false}
            />,
            {
                entities: {
                    general: {config: {FeatureFlagPermissionPolicies: 'true'}},
                    renderPermissions: {byResource: {permission: {'': {dm_gm_start: {allowed, evaluated: true, generation: 1}}}}},
                },
            },
        );

        expect(Boolean(screen.queryByText('Add People'))).toBe(allowed);
    });

    test('should not Add People without permission', () => {
        const testProps: Props = {
            ...topButtonDefaultProps,
            canAddPeople: false,
        };

        renderWithContext(
            <TopButtons
                {...testProps}
            />,
        );

        expect(screen.queryByText('Add People')).not.toBeInTheDocument();
    });

    test('can copy link', async () => {
        renderWithContext(
            <TopButtons
                {...topButtonDefaultProps}
            />,
        );

        expect(screen.getByText('Copy Link')).toBeInTheDocument();
        await userEvent.click(screen.getByText('Copy Link'));
        expect(mockOnCopyTextClick).toHaveBeenCalled();
    });

    test('should disable favorite button when channel is in a managed category', () => {
        const toggleFavorite = jest.fn();
        const testProps: Props = {
            ...topButtonDefaultProps,
            isInManagedCategory: true,
            actions: {
                ...topButtonDefaultProps.actions,
                toggleFavorite,
            },
        };

        renderWithContext(
            <TopButtons
                {...testProps}
            />,
        );

        const favoriteButton = screen.getByRole('button', {name: 'Favorite'});
        expect(favoriteButton).toBeDisabled();
    });

    test('cannot copy link in DM or GM', () => {
        [
            Constants.GM_CHANNEL,
            Constants.DM_CHANNEL,
        ].forEach((channelType) => {
            const localProps: Props = {
                ...topButtonDefaultProps,
                channelType,
            };
            renderWithContext(
                <TopButtons
                    {...localProps}
                />,
            );

            expect(screen.queryByText('Copy Link')).not.toBeInTheDocument();
        });
    });

    test('says board in the tooltips for a board', async () => {
        renderWithContext(
            <TopButtons
                {...topButtonDefaultProps}
                channelKind='board'
            />,
        );

        await userEvent.hover(screen.getByRole('button', {name: 'Mute'}));
        await waitFor(() => {
            expect(screen.getByText('Mute notifications for this board')).toBeInTheDocument();
        });
        expect(screen.queryByText('Mute notifications for this channel')).not.toBeInTheDocument();

        await userEvent.hover(screen.getByRole('button', {name: 'Copy Link'}));
        await waitFor(() => {
            expect(screen.getByText('Copy link to this board')).toBeInTheDocument();
        });
        expect(screen.queryByText('Copy link to this channel')).not.toBeInTheDocument();
    });
});
