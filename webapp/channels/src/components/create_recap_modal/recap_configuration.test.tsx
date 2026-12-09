// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import RecapConfiguration from './recap_configuration';

describe('RecapConfiguration', () => {
    const mockUnreadChannels: Channel[] = [
        {
            id: 'channel1',
            name: 'channel-1',
            display_name: 'Channel 1',
            type: 'O',
        } as Channel,
        {
            id: 'channel2',
            name: 'channel-2',
            display_name: 'Channel 2',
            type: 'P',
        } as Channel,
    ];

    const defaultProps = {
        recapName: '',
        setRecapName: jest.fn(),
        recapType: null as 'selected' | 'all_unreads' | null,
        setRecapType: jest.fn(),
        unreadChannels: mockUnreadChannels,
        runOnce: false,
        setRunOnce: jest.fn(),
    };

    describe('Recap Name Input', () => {
        it('should render name input field', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.getByPlaceholderText('Give your recap a name')).toBeInTheDocument();
        });

        it('should display current recap name value', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapName='My Test Recap'
                />,
            );

            const input = screen.getByPlaceholderText('Give your recap a name') as HTMLInputElement;
            expect(input.value).toBe('My Test Recap');
        });

        it('should call setRecapName when name is changed', async () => {
            const setRecapName = jest.fn();
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    setRecapName={setRecapName}
                />,
            );

            const input = screen.getByPlaceholderText('Give your recap a name');
            await userEvent.type(input, 'New Recap');

            expect(setRecapName).toHaveBeenCalled();
        });

        it('should enforce maxLength of 100 characters', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            const input = screen.getByPlaceholderText('Give your recap a name') as HTMLInputElement;
            expect(input.maxLength).toBe(100);
        });
    });

    describe('Recap Type Selection', () => {
        it('should render both recap type options', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.getByText('Recap selected channels')).toBeInTheDocument();
            expect(screen.getByText('Recap all my unreads')).toBeInTheDocument();
        });

        it('should call setRecapType when selected channels option is clicked', async () => {
            const setRecapType = jest.fn();
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    setRecapType={setRecapType}
                />,
            );

            const selectedChannelsButton = screen.getByText('Recap selected channels').closest('button');
            await userEvent.click(selectedChannelsButton!);

            expect(setRecapType).toHaveBeenCalledWith('selected');
        });

        it('should call setRecapType when all unreads option is clicked', async () => {
            const setRecapType = jest.fn();
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    setRecapType={setRecapType}
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            await userEvent.click(allUnreadsButton!);

            expect(setRecapType).toHaveBeenCalledWith('all_unreads');
        });

        it('should show selected state for selected channels option', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='selected'
                />,
            );

            const selectedButton = screen.getByText('Recap selected channels').closest('button');
            expect(selectedButton).toHaveClass('selected');
        });

        it('should show selected state for all unreads option', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='all_unreads'
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            expect(allUnreadsButton).toHaveClass('selected');
        });

        it('should show check icon when selected channels is selected', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='selected'
                />,
            );

            const selectedButton = screen.getByText('Recap selected channels').closest('button');
            const checkIcon = selectedButton?.querySelector('.selected-icon');
            expect(checkIcon).toBeInTheDocument();
        });

        it('should show check icon when all unreads is selected', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='all_unreads'
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            const checkIcon = allUnreadsButton?.querySelector('.selected-icon');
            expect(checkIcon).toBeInTheDocument();
        });
    });

    describe('Unread Channels Handling', () => {
        it('should allow selecting all unreads even when no unread channels exist', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    unreadChannels={[]}
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            expect(allUnreadsButton).not.toBeDisabled();
        });

        it('should enable all unreads option when unread channels exist', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            expect(allUnreadsButton).not.toBeDisabled();
        });

        it('should call setRecapType when all unreads is clicked with no unread channels', async () => {
            const setRecapType = jest.fn();
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    setRecapType={setRecapType}
                    unreadChannels={[]}
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            await userEvent.click(allUnreadsButton!);

            expect(setRecapType).toHaveBeenCalledWith('all_unreads');
        });

        it('should force runOnce off when selecting all unreads with no unread channels', async () => {
            const setRecapType = jest.fn();
            const setRunOnce = jest.fn();
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    setRecapType={setRecapType}
                    setRunOnce={setRunOnce}
                    unreadChannels={[]}
                    runOnce={true}
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            await userEvent.click(allUnreadsButton!);

            expect(setRecapType).toHaveBeenCalledWith('all_unreads');
            expect(setRunOnce).toHaveBeenCalledWith(false);
        });

        it('should not force runOnce off when selecting all unreads with unread channels', async () => {
            const setRunOnce = jest.fn();
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    setRunOnce={setRunOnce}
                    runOnce={true}
                />,
            );

            const allUnreadsButton = screen.getByText('Recap all my unreads').closest('button');
            await userEvent.click(allUnreadsButton!);

            expect(setRunOnce).not.toHaveBeenCalled();
        });

        it('should disable run once toggle when all unreads is selected with no unread channels', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='all_unreads'
                    unreadChannels={[]}
                />,
            );

            const toggle = screen.getByRole('switch', {name: /run once/i});
            expect(toggle).toBeDisabled();
        });

        it('should not disable run once toggle when all unreads is selected with unread channels', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='all_unreads'
                />,
            );

            const toggle = screen.getByRole('switch', {name: /run once/i});
            expect(toggle).not.toBeDisabled();
        });

        it('should not disable run once toggle when selected channels type is chosen with no unreads', () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapType='selected'
                    unreadChannels={[]}
                />,
            );

            const toggle = screen.getByRole('switch', {name: /run once/i});
            expect(toggle).not.toBeDisabled();
        });
    });

    describe('Auto-focus', () => {
        it('should auto-focus the name input on mount', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            const input = screen.getByPlaceholderText('Give your recap a name');
            expect(input).toHaveFocus();
        });
    });

    describe('Name Validation', () => {
        it('should not show error before input is blurred', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.queryByText('This field is required')).not.toBeInTheDocument();
        });

        it('should show error message when input is blurred with empty name', async () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            const input = screen.getByPlaceholderText('Give your recap a name');
            await userEvent.click(input);
            await userEvent.tab();

            expect(screen.getByText('This field is required')).toBeInTheDocument();
        });

        it('should not show error when blurred with a valid name', async () => {
            renderWithContext(
                <RecapConfiguration
                    {...defaultProps}
                    recapName='My Recap'
                />,
            );

            const input = screen.getByPlaceholderText('Give your recap a name');
            await userEvent.click(input);
            await userEvent.tab();

            expect(screen.queryByText('This field is required')).not.toBeInTheDocument();
        });

        it('should add input-error class when error is shown', async () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            const input = screen.getByPlaceholderText('Give your recap a name');
            await userEvent.click(input);
            await userEvent.tab();

            expect(input).toHaveClass('input-error');
        });

        it('should set aria-invalid when error is shown', async () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            const input = screen.getByPlaceholderText('Give your recap a name');
            await userEvent.click(input);
            await userEvent.tab();

            expect(input).toHaveAttribute('aria-invalid', 'true');
        });
    });

    describe('Form Labels', () => {
        it('should display name label', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.getByText('Give your recap a name')).toBeInTheDocument();
        });

        it('should display type selection label', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.getByText('What type of recap would you like?')).toBeInTheDocument();
        });
    });

    describe('Type Descriptions', () => {
        it('should show description for selected channels option', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.getByText('Choose the channels you would like included in your recap')).toBeInTheDocument();
        });

        it('should show description for all unreads option', () => {
            renderWithContext(<RecapConfiguration {...defaultProps} />);

            expect(screen.getByText('Create a recap of all unread messages across your channels.')).toBeInTheDocument();
        });
    });
});
