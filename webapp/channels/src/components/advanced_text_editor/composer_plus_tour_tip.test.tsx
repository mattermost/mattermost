// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {savePreferences} from 'mattermost-redux/actions/preferences';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import ComposerPlusTourTip, {COMPOSER_PLUS_TOUR_TIP_PREFERENCE} from './composer_plus_tour_tip';

jest.mock('mattermost-redux/actions/preferences', () => ({
    savePreferences: jest.fn(() => ({type: 'MOCK_SAVE_PREFERENCES'})),
}));

// The tip looks for the button inside the element it is given, the way the
// composer hands it that composer's own + wrapper.
const WithPlusButton = ({formattingBarOpen}: {formattingBarOpen: boolean}) => {
    const [wrapper, setWrapper] = React.useState<HTMLDivElement | null>(null);
    return (
        <div ref={setWrapper}>
            <button id='agentComposerMenuButton'>{'Message options'}</button>
            <ComposerPlusTourTip
                formattingBarOpen={formattingBarOpen}
                scope={wrapper}
            />
        </div>
    );
};

describe('ComposerPlusTourTip', () => {
    it('points the tour card at the top-right corner of the plus button', async () => {
        renderWithContext(
            <WithPlusButton formattingBarOpen={false}/>,
        );

        const tour = screen.getByTestId('composer-plus-tour');
        expect(tour).toHaveAttribute('data-anchor-id', 'agentComposerMenuButton');
        expect(tour).toHaveAttribute('data-pointer-position', 'bottom-left');
        expect(screen.queryByText('Message options moved here')).not.toBeInTheDocument();

        await userEvent.click(within(tour).getByRole('button', {name: 'Open tip'}));

        expect(screen.getByText('Message options moved here')).toBeInTheDocument();
    });

    it('says emoji, priority, and AI actions are in the formatting bar when that bar is open', async () => {
        renderWithContext(
            <WithPlusButton formattingBarOpen={true}/>,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open tip'}));

        expect(screen.getByText('Attach files from this button. Emoji, message priority, and AI actions are in the formatting bar.')).toBeInTheDocument();
    });

    it('saves that the tip was seen when it is dismissed', async () => {
        renderWithContext(
            <WithPlusButton formattingBarOpen={false}/>,
            {
                entities: {
                    users: {
                        currentUserId: 'user-id',
                    },
                },
            },
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open tip'}));
        await userEvent.click(screen.getByRole('button', {name: 'Got it'}));

        await waitFor(() => {
            expect(savePreferences).toHaveBeenCalledWith('user-id', [{
                user_id: 'user-id',
                category: COMPOSER_PLUS_TOUR_TIP_PREFERENCE,
                name: 'user-id',
                value: '1',
            }]);
        });
    });
});
