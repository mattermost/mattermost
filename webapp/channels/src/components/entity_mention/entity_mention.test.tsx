// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, waitFor} from '@testing-library/react';
import React from 'react';

import type {EntityCard} from '@mattermost/types/posts';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext} from 'tests/react_testing_utils';

import EntityMention from './entity_mention';

const utcState = {
    entities: {
        general: {config: {}},
        users: {
            currentUserId: 'user1',
            profiles: {
                user1: {
                    id: 'user1',
                    timezone: {useAutomaticTimezone: false, manualTimezone: 'UTC', automaticTimezone: ''},
                },
            },
        },
    },
} as any;

describe('EntityMention time formatting', () => {
    afterEach(() => {
        jest.restoreAllMocks();
    });

    it('renders a single instant in the hover card', async () => {
        const card: EntityCard = {
            type_id: 'mm:time',
            value: '9:00 am ET',
            title: 'Timestamp',
            instant: Date.parse('2025-01-15T14:00:00Z'),
        };
        jest.spyOn(Client4, 'getEntityCard').mockResolvedValue(card);

        const {getByTestId} = renderWithContext(
            <EntityMention
                typeId='mm:time'
                value='9:00 am ET'
                hasCard={true}
            >
                {'9:00 am ET'}
            </EntityMention>,
            utcState,
        );

        fireEvent.focus(getByTestId('entity-mention'));
        await waitFor(() => {
            expect(getByTestId('entity-mention-card-primary').textContent).toContain('Jan 15');
        });
        expect(getByTestId('entity-mention-card-primary').textContent).not.toContain('–');
    });

    it('renders a same-day time range with shared date prefix', async () => {
        const card: EntityCard = {
            type_id: 'mm:time',
            value: '8:00-8:30 pm IST',
            title: 'Timestamp',
            instant: Date.parse('2025-01-15T14:30:00Z'),
            instant_end: Date.parse('2025-01-15T15:00:00Z'),
        };
        jest.spyOn(Client4, 'getEntityCard').mockResolvedValue(card);

        const {getByTestId} = renderWithContext(
            <EntityMention
                typeId='mm:time'
                value='8:00-8:30 pm IST'
                hasCard={true}
            >
                {'8:00-8:30 pm IST'}
            </EntityMention>,
            utcState,
        );

        fireEvent.focus(getByTestId('entity-mention'));
        await waitFor(() => {
            expect(getByTestId('entity-mention-card-primary').textContent).toContain('–');
        });
        const text = getByTestId('entity-mention-card-primary').textContent || '';
        expect(text.match(/Jan 15/g)).toHaveLength(1);
    });

    it('labels the start zone when a same-day range crosses a DST change', async () => {
        const card: EntityCard = {
            type_id: 'mm:time',
            value: '05:45-06:15 UTC',
            title: 'Timestamp',
            instant: Date.parse('2025-11-02T05:45:00Z'),
            instant_end: Date.parse('2025-11-02T06:15:00Z'),
        };
        jest.spyOn(Client4, 'getEntityCard').mockResolvedValue(card);

        const nyState = {
            ...utcState,
            entities: {
                ...utcState.entities,
                users: {
                    currentUserId: 'user1',
                    profiles: {
                        user1: {
                            id: 'user1',
                            timezone: {useAutomaticTimezone: false, manualTimezone: 'America/New_York', automaticTimezone: ''},
                        },
                    },
                },
            },
        };
        const {getByTestId} = renderWithContext(
            <EntityMention
                typeId='mm:time'
                value='05:45-06:15 UTC'
                hasCard={true}
            >
                {'05:45-06:15 UTC'}
            </EntityMention>,
            nyState as any,
        );

        fireEvent.focus(getByTestId('entity-mention'));
        await waitFor(() => {
            expect(getByTestId('entity-mention-card-primary').textContent).toContain('EST');
        });
        const text = getByTestId('entity-mention-card-primary').textContent || '';
        expect(text).toContain('EDT');
        expect(text.indexOf('EDT')).toBeLessThan(text.indexOf('EST'));
    });

    it('renders both dates for a cross-day time range', async () => {
        const card: EntityCard = {
            type_id: 'mm:time',
            value: '23:30-00:30 UTC',
            title: 'Timestamp',
            instant: Date.parse('2025-01-15T23:30:00Z'),
            instant_end: Date.parse('2025-01-16T00:30:00Z'),
        };
        jest.spyOn(Client4, 'getEntityCard').mockResolvedValue(card);

        const {getByTestId} = renderWithContext(
            <EntityMention
                typeId='mm:time'
                value='23:30-00:30 UTC'
                hasCard={true}
            >
                {'23:30-00:30 UTC'}
            </EntityMention>,
            utcState,
        );

        fireEvent.focus(getByTestId('entity-mention'));
        await waitFor(() => {
            expect(getByTestId('entity-mention-card-primary').textContent).toContain('Jan 16');
        });
        const text = getByTestId('entity-mention-card-primary').textContent || '';
        expect(text).toContain('Jan 15');
        expect(text).toContain('Jan 16');
        expect(text).toContain('–');
    });
});
