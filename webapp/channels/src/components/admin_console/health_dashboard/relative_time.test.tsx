// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {createIntl} from 'react-intl';

import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import RelativeTime from './relative_time';
import {formatDuration} from './trend';

const minute = 60000;
const hour = 60 * minute;
const day = 24 * hour;

describe('components/admin_console/health_dashboard/relative_time', () => {
    beforeEach(() => {
        jest.useFakeTimers();
        jest.setSystemTime(new Date('2026-05-03T12:00:00Z'));
    });

    afterEach(() => {
        jest.useRealTimers();
    });

    test('just now turns into minutes ago as time passes', () => {
        const {container} = renderWithContext(<RelativeTime value={Date.now() - 40000}/>);

        expect(container.textContent).toEqual('just now');

        act(() => {
            jest.advanceTimersByTime(15000);
        });

        expect(container.textContent).toEqual('1 minute ago');
    });

    test.each([
        [3000],
        [5 * minute],
    ])('a time %i ms in the future, from a browser clock behind the server, reads as just now', (ahead) => {
        const {container} = renderWithContext(<RelativeTime value={Date.now() + ahead}/>);

        expect(container.textContent).toEqual('just now');
    });

    test.each([
        [45 * minute, '45 minutes ago'],
        [(59 * minute) + 40000, '1 hour ago'],
        [(21 * hour) + (33 * minute), '22 hours ago'],
        [(23 * hour) + (40 * minute), '1 day ago'],
        [(2 * day) + (20 * minute), '2 days ago'],
        [(3 * day) + (13 * hour), '4 days ago'],
        [40 * day, '40 days ago'],
    ])('%i ms ago reads as %s, in the same unit and rounding as a duration', (ago, expected) => {
        const {container} = renderWithContext(<RelativeTime value={Date.now() - ago}/>);
        const {formatMessage} = createIntl({locale: 'en', defaultLocale: 'en', onError: () => {}});

        expect(container.textContent).toEqual(expected);
        expect(`${formatDuration(ago, formatMessage)} ago`).toEqual(expected);
    });

    describe('exact time', () => {
        const value = new Date('2026-05-01T13:30:15Z').getTime();

        function viewer({timezone = 'America/New_York', militaryTime = false} = {}) {
            return {
                entities: {
                    users: {
                        currentUserId: 'viewer',
                        profiles: {viewer: {id: 'viewer', timezone: {useAutomaticTimezone: 'false', automaticTimezone: '', manualTimezone: timezone}}},
                    },
                    preferences: {
                        myPreferences: {'display_settings--use_military_time': {category: 'display_settings', name: 'use_military_time', value: String(militaryTime)}},
                    },
                },
            };
        }

        function user() {
            return userEvent.setup({advanceTimers: jest.advanceTimersByTime});
        }

        async function hover(element: Element) {
            await user().hover(element);
            return screen.findByRole('tooltip');
        }

        test.each([
            ['12-hour', false, 'Friday, May 1, 2026 at 9:30:15 AM EDT'],
            ['24-hour', true, 'Friday, May 1, 2026 at 09:30:15 EDT'],
        ])('hovering shows the full date and time with seconds in the viewer\'s timezone and %s clock', async (_, militaryTime, expected) => {
            const {container} = renderWithContext(<RelativeTime value={value}/>, viewer({militaryTime}));

            expect(container.textContent).toEqual('2 days ago');
            expect(await hover(container.querySelector('time')!)).toHaveTextContent(expected);
            expect(container.textContent).toEqual('2 days ago');
        });

        test('a time ahead of a browser clock that runs behind reads as just now, but the tooltip has the server time', async () => {
            const ahead = Date.now() + (5 * minute);
            const {container} = renderWithContext(<RelativeTime value={ahead}/>, viewer({timezone: 'UTC'}));

            expect(container.textContent).toEqual('just now');
            expect(await hover(container.querySelector('time')!)).toHaveTextContent('Sunday, May 3, 2026 at 12:05:00 PM UTC');
        });

        test('a focusable time opens its tooltip from the keyboard', async () => {
            renderWithContext(
                <RelativeTime
                    value={value}
                    focusable={true}
                />,
                viewer(),
            );

            await user().tab();

            expect(screen.getByText('2 days ago').closest('[tabindex="0"]')).toHaveFocus();
            expect(await screen.findByRole('tooltip')).toHaveTextContent('Friday, May 1, 2026 at 9:30:15 AM EDT');
        });

        test('a time is not a tab stop unless it is focusable', async () => {
            renderWithContext(<RelativeTime value={value}/>, viewer());

            await user().tab();

            expect(document.body).toHaveFocus();
            expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
        });
    });
});
