// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {fakeNow} from 'tests/helpers/date';
import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import DndCustomTimePicker from './dnd_custom_time_picker_modal';

describe('components/dnd_custom_time_picker_modal', () => {
    const now = '2025-06-08T10:00:00Z';

    function renderModal() {
        const setStatus = jest.fn();
        const onExited = jest.fn();
        renderWithContext(
            <DndCustomTimePicker
                userId='user_id'
                currentDate={new Date(now)}
                timezone='UTC'
                onExited={onExited}
                actions={{setStatus}}
            />,
        );
        return {setStatus, onExited};
    }

    beforeEach(() => {
        fakeNow(now);
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('should open the time menu instead of disabling notifications when Enter is pressed on the time button', async () => {
        const {setStatus, onExited} = renderModal();

        screen.getByRole('button', {name: 'Time 10:00 AM'}).focus();
        await userEvent.keyboard('{Enter}');

        expect(await screen.findByRole('menu', {name: 'Choose a time'})).toBeInTheDocument();
        expect(screen.getByRole('menuitemradio', {name: '10:00 AM'})).toHaveFocus();
        expect(setStatus).not.toHaveBeenCalled();
        expect(onExited).not.toHaveBeenCalled();
    });

    test('should pick a time with the keyboard and disable notifications until that time', async () => {
        const {setStatus} = renderModal();

        screen.getByRole('button', {name: 'Time 10:00 AM'}).focus();
        await userEvent.keyboard('{Enter}');
        await screen.findByRole('menu', {name: 'Choose a time'});
        await userEvent.keyboard('{ArrowDown}{Enter}');

        expect(await screen.findByRole('button', {name: 'Time 10:30 AM'})).toBeInTheDocument();
        expect(setStatus).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Disable Notifications'}));

        await waitFor(() => expect(setStatus).toHaveBeenCalledTimes(1));
        expect(setStatus).toHaveBeenCalledWith(expect.objectContaining({
            status: 'dnd',
            dnd_end_time: Date.parse('2025-06-08T10:30:00Z') / 1000,
        }));
    });
});
