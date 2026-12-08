// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import ComposerPlusTourTip from './composer_plus_tour_tip';

describe('ComposerPlusTourTip', () => {
    it('opens when the pulsing dot is clicked and adapts copy to formattingBarOpen', async () => {
        const onDismiss = jest.fn();
        const {rerender} = renderWithContext(
            <div>
                <button id='plus-1'>{'Message options'}</button>
                <ComposerPlusTourTip
                    anchorId='plus-1'
                    formattingBarOpen={false}
                    onDismiss={onDismiss}
                />
            </div>,
        );

        expect(screen.getByTestId('composer-plus-tour')).toBeInTheDocument();
        expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('pulsating_dot'));
        expect(screen.getByText('Message options moved here')).toBeInTheDocument();
        expect(screen.getByText(/Attach files, add an emoji, set a priority/)).toBeInTheDocument();

        rerender(
            <div>
                <button id='plus-1'>{'Message options'}</button>
                <ComposerPlusTourTip
                    anchorId='plus-1'
                    formattingBarOpen={true}
                    onDismiss={onDismiss}
                />
            </div>,
        );
        expect(screen.getByText('Attach files from this button. Emoji, message priority, and AI actions are in the formatting bar.')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Got it'}));
        expect(onDismiss).toHaveBeenCalledTimes(1);
    });
});
