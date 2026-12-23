// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {savePreferences} from 'mattermost-redux/actions/preferences';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import BurnOnReadTourTip from './burn_on_read_tour_tip';

jest.mock('mattermost-redux/actions/preferences', () => ({
    savePreferences: jest.fn(() => ({type: 'MOCK_SAVE_PREFERENCES'})),
}));

jest.mock('selectors/burn_on_read', () => ({
    ...jest.requireActual('selectors/burn_on_read'),
    hasSeenBurnOnReadTourTip: () => false,
    getBurnOnReadDurationMinutes: () => 10,
}));

describe('BurnOnReadTourTip', () => {
    const currentUserId = 'current_user_id';
    const state = {
        entities: {
            users: {currentUserId},
            preferences: {myPreferences: {}},
        },
    };

    beforeEach(() => {
        jest.mocked(savePreferences).mockClear();
    });

    it('keeps Try it out for a standalone tip', async () => {
        const onTryItOut = jest.fn();
        renderWithContext(
            <BurnOnReadTourTip onTryItOut={onTryItOut}/>,
            state,
        );

        await userEvent.click(document.querySelector('.tour-tip__pulsating-dot-ctr')!);
        expect(screen.getByRole('button', {name: 'Try it out'})).toBeInTheDocument();
        await userEvent.click(screen.getByRole('button', {name: 'Try it out'}));
        expect(onTryItOut).toHaveBeenCalledTimes(1);
    });

    it('shows Done in a series and does not enable burn-on-read', async () => {
        const onTryItOut = jest.fn();
        renderWithContext(
            <BurnOnReadTourTip
                onTryItOut={onTryItOut}
                series={{
                    tourSteps: {plus: 0, burn: 1, FINISHED: 999},
                    step: 1,
                    singleTip: false,
                    isLastStep: true,
                    startOpen: true,
                }}
            />,
            state,
        );

        expect(screen.getByText('Burn-on-read messages')).toBeInTheDocument();
        expect(document.getElementById('tipNextButton')).toHaveTextContent('Done');
        expect(document.getElementById('tipPreviousButton')).toHaveTextContent('Previous');

        await userEvent.click(document.getElementById('tipNextButton')!);
        expect(onTryItOut).not.toHaveBeenCalled();
        expect(savePreferences).toHaveBeenCalled();
    });
});
