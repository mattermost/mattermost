// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import ComposerPlusTourTip from './composer_plus_tour_tip';

describe('ComposerPlusTourTip', () => {
    it('opens when the pulsing dot is clicked and adapts copy to formattingBarOpen', async () => {
        const onDismiss = jest.fn();
        const onOpenMenu = jest.fn();
        const {rerender} = renderWithContext(
            <div>
                <button id='plus-1'>{'Message options'}</button>
                <div id='menu-1'>{'Menu'}</div>
                <ComposerPlusTourTip
                    anchorId='plus-1'
                    menuId='menu-1'
                    formattingBarOpen={false}
                    onDismiss={onDismiss}
                    onOpenMenu={onOpenMenu}
                />
            </div>,
        );

        expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
        expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('pulsating_dot'));
        expect(screen.getByText('Message options moved here')).toBeInTheDocument();
        expect(screen.getByText(/Attach files, add an emoji, set a priority/)).toBeInTheDocument();
        expect(onOpenMenu).toHaveBeenCalledTimes(1);

        rerender(
            <div>
                <button id='plus-1'>{'Message options'}</button>
                <div id='menu-1'>{'Menu'}</div>
                <ComposerPlusTourTip
                    anchorId='plus-1'
                    menuId='menu-1'
                    formattingBarOpen={true}
                    onDismiss={onDismiss}
                    onOpenMenu={onOpenMenu}
                />
            </div>,
        );
        expect(screen.getByText('Attach files from this button. Emoji, message priority, and AI actions are in the formatting bar.')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Got it'}));
        expect(onDismiss).toHaveBeenCalledTimes(1);
    });

    it('shows series chrome when multiple composer tips remain', async () => {
        const onDismiss = jest.fn();
        const onPrevious = jest.fn();
        const onAdvance = jest.fn();
        renderWithContext(
            <div>
                <button id='plus-series'>{'Message options'}</button>
                <div id='menu-series'>{'Menu'}</div>
                <ComposerPlusTourTip
                    anchorId='plus-series'
                    menuId='menu-series'
                    formattingBarOpen={false}
                    onDismiss={onDismiss}
                    expandTip={true}
                    series={{
                        tourSteps: {plus: 0, wysiwyg: 1, burn: 2, FINISHED: 999},
                        step: 0,
                        singleTip: false,
                        isLastStep: false,
                        onPrevious,
                        onAdvance,
                    }}
                />
            </div>,
        );

        expect(screen.getByText('Message options moved here')).toBeInTheDocument();
        expect(document.getElementById('tipNextButton')).toHaveTextContent('Next');
        expect(document.querySelectorAll('.tour-tip__dot')).toHaveLength(3);

        await userEvent.click(document.getElementById('tipNextButton')!);
        expect(onAdvance).toHaveBeenCalledTimes(1);
        expect(onDismiss).toHaveBeenCalledTimes(1);
    });

    it('ends the whole series on Close instead of advancing to the next tip', async () => {
        const onDismiss = jest.fn();
        const onDismissSeries = jest.fn();
        renderWithContext(
            <div>
                <button id='plus-series-x'>{'Message options'}</button>
                <div id='menu-series-x'>{'Menu'}</div>
                <ComposerPlusTourTip
                    anchorId='plus-series-x'
                    menuId='menu-series-x'
                    formattingBarOpen={false}
                    onDismiss={onDismiss}
                    expandTip={true}
                    series={{
                        tourSteps: {plus: 0, wysiwyg: 1, burn: 2, FINISHED: 999},
                        step: 0,
                        singleTip: false,
                        isLastStep: false,
                        onDismissSeries,
                    }}
                />
            </div>,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Close'}));
        expect(onDismissSeries).toHaveBeenCalledTimes(1);
        expect(onDismiss).not.toHaveBeenCalled();
    });

    it('expands the tip card when expandTip becomes true', () => {
        const onDismiss = jest.fn();
        const {rerender} = renderWithContext(
            <div>
                <button id='plus-2'>{'Message options'}</button>
                <div id='menu-2'>{'Menu'}</div>
                <ComposerPlusTourTip
                    anchorId='plus-2'
                    menuId='menu-2'
                    formattingBarOpen={false}
                    onDismiss={onDismiss}
                    expandTip={false}
                />
            </div>,
        );

        expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();

        rerender(
            <div>
                <button id='plus-2'>{'Message options'}</button>
                <div id='menu-2'>{'Menu'}</div>
                <ComposerPlusTourTip
                    anchorId='plus-2'
                    menuId='menu-2'
                    formattingBarOpen={false}
                    onDismiss={onDismiss}
                    expandTip={true}
                />
            </div>,
        );

        expect(screen.getByText('Message options moved here')).toBeInTheDocument();
    });
});
