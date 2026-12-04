// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {TimestampFormat} from '@mattermost/types/config';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';

import type {GlobalState} from 'types/store';

import {getSupportedTimeZone, mapStateToProps} from './index';

describe('mapStateToProps', () => {
    const currentUserId = 'user-id';

    const initialState = {
        entities: {
            preferences: {
                myPreferences: {},
            },
            users: {
                currentUserId,
                profiles: {
                    [currentUserId]: {
                        id: currentUserId,
                    },
                },
            },
        },
    } as unknown as GlobalState;

    describe('hourCycle', () => {
        test('hourCycle should be h12 when military time is false and the prop was not set', () => {
            const props = mapStateToProps(initialState, {});
            expect(props.hourCycle).toBe('h12');
        });

        test('hourCycle should be h23 when military time is true and the prop was not set', () => {
            const testState = mergeObjects(initialState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            'display_settings--use_military_time': {
                                category: 'display_settings',
                                name: 'use_military_time',
                                user_id: currentUserId,
                                value: 'true',
                            },
                        },
                    },
                },
            });

            const props = mapStateToProps(testState, {});
            expect(props.hourCycle).toBe('h23');
        });

        test('hourCycle should have the value of prop.hourCycle when given', () => {
            const testState = mergeObjects(initialState, {
                entities: {
                    preferences: {
                        myPreferences: {
                            'display_settings--use_military_time': {
                                category: 'display_settings',
                                name: 'use_military_time',
                                user_id: currentUserId,
                                value: 'true',
                            },
                        },
                    },
                },
            });

            const props = mapStateToProps(testState, {hourCycle: 'h24'});
            expect(props.hourCycle).toBe('h24');
        });
    });

    describe('timeZone', () => {
        test('timeZone should be the user TZ when the prop was not set', () => {
            const testState = mergeObjects(initialState, {
                entities: {
                    users: {
                        profiles: {
                            [currentUserId]: {
                                timezone: {
                                    useAutomaticTimezone: false,
                                    manualTimezone: 'Europe/Paris',
                                },
                            },
                        },
                    },
                },
            });

            const props = mapStateToProps(testState, {});
            expect(props.timeZone).toBe('Europe/Paris');
        });

        test('timeZone should be the value of prop.timeZone when given', () => {
            const testState = mergeObjects(initialState, {
                entities: {
                    users: {
                        profiles: {
                            [currentUserId]: {
                                timezone: {
                                    useAutomaticTimezone: false,
                                    manualTimezone: 'Europe/Paris',
                                },
                            },
                        },
                    },
                },
            });

            const props = mapStateToProps(testState, {timeZone: 'America/Phoenix'});
            expect(props.timeZone).toBe('America/Phoenix');
        });
    });

    describe('usePreferredFormat', () => {
        const configState = mergeObjects(initialState, {
            entities: {
                general: {
                    config: {
                        DateTimeDisplayFormat: TimestampFormat.DATE_AND_TIME,
                    },
                },
            },
        });

        test('derives no format props unless opted in', () => {
            const props = mapStateToProps(configState, {});

            expect(props).not.toHaveProperty('useDate');
            expect(props).not.toHaveProperty('useTime');
            expect(props).not.toHaveProperty('ranges');
        });

        test('derives format props when opted in', () => {
            const props = mapStateToProps(configState, {usePreferredFormat: true});

            expect(props).toHaveProperty('useDate');
            expect(props).toHaveProperty('useTime');
            expect(props).toHaveProperty('ranges');
        });

        test('yields shallow-equal props across calls', () => {
            // Timestamp is a PureComponent and connect compares stateProps shallowly.
            // If any derived value got a fresh identity here, every timestamp in the app
            // would re-render on every store change.
            const first = mapStateToProps(configState, {usePreferredFormat: true}) as Record<string, unknown>;
            const second = mapStateToProps(configState, {usePreferredFormat: true}) as Record<string, unknown>;

            expect(Object.keys(first)).toEqual(Object.keys(second));
            for (const key of Object.keys(first)) {
                expect(second[key]).toBe(first[key]);
            }
        });

        test('omits derived props the caller set explicitly', () => {
            const useTime = {hour: '2-digit'} as const;
            const props = mapStateToProps(configState, {usePreferredFormat: true, useTime}) as Record<string, unknown>;

            expect(props).not.toHaveProperty('useTime');
            expect(props).toHaveProperty('useDate');
        });
    });
});

describe('getSupportedTimeZone', () => {
    test('keeps zones Intl recognises and tolerates an empty value', () => {
        expect(getSupportedTimeZone('America/New_York')).toBe('America/New_York');
        expect(getSupportedTimeZone('UTC')).toBe('UTC');
        expect(getSupportedTimeZone(undefined)).toBeUndefined();
    });

    test('falls back to UTC for a zone Intl rejects', () => {
        expect(getSupportedTimeZone('Not/AZone')).toBe('UTC');
        expect(getSupportedTimeZone('Not/AZone')).toBe('UTC');
    });
});
