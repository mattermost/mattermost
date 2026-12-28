// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {createIntl} from 'react-intl';

import type {HealthFinding} from '@mattermost/types/health';

import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import Trend, {formatDuration} from './trend';

const minute = 60000;
const hour = 60 * minute;
const day = 24 * hour;

describe('components/admin_console/health_dashboard/trend', () => {
    const {formatMessage} = createIntl({locale: 'en', defaultLocale: 'en', onError: () => {}});

    test.each([
        [0, '1 minute'],
        [30000, '1 minute'],
        [5 * minute, '5 minutes'],
        [45 * minute, '45 minutes'],
        [59 * minute, '59 minutes'],
        [(59 * minute) + 40000, '1 hour'],
        [125 * minute, '2 hours'],
        [(21 * hour) + (33 * minute), '22 hours'],
        [(23 * hour) + (40 * minute), '1 day'],
        [28 * hour, '1 day'],
        [(2 * day) + (20 * minute), '2 days'],
        [(3 * day) + (2 * hour), '3 days'],
        [(3 * day) + (13 * hour), '4 days'],
        [40 * day, '40 days'],
    ])('formatDuration(%i) is %s', (ms, expected) => {
        expect(formatDuration(ms, formatMessage)).toBe(expected);
    });

    describe('Trend', () => {
        beforeEach(() => {
            jest.useFakeTimers();
            jest.setSystemTime(new Date('2026-05-03T12:00:00Z'));
        });

        afterEach(() => {
            jest.useRealTimers();
        });

        // One act per step, so each tick's re-render schedules the next timer.
        function advance(ms: number, step: number) {
            for (let elapsed = 0; elapsed < ms; elapsed += step) {
                act(() => {
                    jest.advanceTimersByTime(step);
                });
            }
        }

        function finding(overrides: Partial<HealthFinding>): HealthFinding {
            return {state: 'firing', state_since: Date.now(), ...overrides} as HealthFinding;
        }

        test('an open duration keeps counting while the page stays open', () => {
            const loadedAt = Date.now();
            const {container} = renderWithContext(
                <Trend
                    finding={finding({state_since: loadedAt - (58 * minute)})}
                    now={loadedAt}
                />,
            );

            expect(container.textContent).toBe('Open for 58 minutes');

            advance(minute, 15000);

            expect(container.textContent).toBe('Open for 59 minutes');

            advance(minute, 15000);

            expect(container.textContent).toBe('Open for 1 hour');
        });

        test("a couldn't-run duration rolls over from hours to days", () => {
            const loadedAt = Date.now();
            const {container} = renderWithContext(
                <Trend
                    finding={finding({state: 'unknown', state_since: loadedAt - (23 * hour)})}
                    now={loadedAt}
                />,
            );

            expect(container.textContent).toBe("Couldn't run for 23 hours");

            advance(hour, 5 * minute);

            expect(container.textContent).toBe("Couldn't run for 1 day");
        });

        test('keeps counting after the browser clock is set back', () => {
            const loadedAt = Date.now();
            const {container} = renderWithContext(
                <Trend
                    finding={finding({state_since: loadedAt - (58 * minute)})}
                    now={loadedAt}
                />,
            );

            jest.setSystemTime(loadedAt - (2 * minute));
            advance(15000, 15000);

            expect(container.textContent).toBe('Open for 58 minutes');

            advance(3 * minute, 15000);

            expect(container.textContent).toBe('Open for 59 minutes');
        });

        test('reloaded findings restart the count from their own load time', () => {
            const loadedAt = Date.now();
            const open = finding({state_since: loadedAt - (10 * minute)});
            const {container, rerender} = renderWithContext(
                <Trend
                    finding={open}
                    now={loadedAt}
                />,
            );

            jest.setSystemTime(loadedAt + (3 * hour));
            rerender(
                <Trend
                    finding={open}
                    now={Date.now()}
                />,
            );

            expect(container.textContent).toBe('Open for 3 hours');
        });

        test('a row mounted after the page has been open shows the current duration', () => {
            const loadedAt = Date.now();
            const open = finding({state_since: loadedAt - (2 * hour)});

            jest.setSystemTime(loadedAt + (3 * hour));
            const {container} = renderWithContext(
                <Trend
                    finding={open}
                    now={loadedAt}
                />,
            );

            expect(container.textContent).toBe('Open for 5 hours');
        });

        async function hover(element: Element) {
            await userEvent.setup({advanceTimers: jest.advanceTimersByTime}).hover(element);
            return screen.findByRole('tooltip');
        }

        test.each([
            ['firing' as const, 'Open for 2 hours', 'Open since Sunday, May 3, 2026 at 10:00:15 AM UTC'],
            ['unknown' as const, "Couldn't run for 2 hours", "Couldn't run since Sunday, May 3, 2026 at 10:00:15 AM UTC"],
        ])('hovering a %s duration shows the exact time it started, which stays put as the duration counts', async (state, shown, tooltip) => {
            const loadedAt = Date.now();
            renderWithContext(
                <Trend
                    finding={finding({state, state_since: (loadedAt - (2 * hour)) + 15000})}
                    now={loadedAt}
                />,
            );

            expect(await hover(screen.getByText(shown))).toHaveTextContent(tooltip);

            advance(hour, 5 * minute);

            expect(screen.getByText(shown.replace('2 hours', '3 hours'))).toBeInTheDocument();
            expect(screen.getByRole('tooltip')).toHaveTextContent(tooltip);
        });

        test.each([
            [
                'Resolved 2 hours ago',
                {state: 'resolved' as const},
                'Sunday, May 3, 2026 at 10:00:00 AM UTC',
            ],
            [
                'Last seen 3 hours ago',
                {state: 'resolved' as const, resolved_reason: 'node_left' as const, last_seen_at: Date.parse('2026-05-03T09:00:00Z')},
                'Sunday, May 3, 2026 at 9:00:00 AM UTC',
            ],
        ])('hovering the time in "%s" shows its exact time', async (shown, overrides, tooltip) => {
            const {container} = renderWithContext(
                <Trend
                    finding={finding({state_since: Date.parse('2026-05-03T10:00:00Z'), ...overrides})}
                    now={Date.now()}
                />,
            );

            expect(container.textContent).toBe(shown);
            expect(await hover(container.querySelector('time')!)).toHaveTextContent(tooltip);
        });
    });
});
