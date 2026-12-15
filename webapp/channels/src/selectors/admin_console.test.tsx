// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import AdminDefinition from 'components/admin_console/admin_definition';

import type {GlobalState} from 'types/store';

import {getAdminDefinition, getConsoleAccess} from './admin_console';

type TestReducerState = {
    something?: string;
    otherThing?: string;
};

describe('Selectors.AdminConsole', () => {
    describe('get admin definitions', () => {
        it('should return the default admin definition if there is not plugins', () => {
            const state = {plugins: {adminConsoleReducers: {}}} as GlobalState;
            expect(getAdminDefinition(state)).toEqual(AdminDefinition);
        });

        it('should allow to remove everything with a plugin', () => {
            const result = getAdminDefinition({
                plugins: {
                    adminConsoleReducers: {clean: () => ({})},
                },
            } as unknown as GlobalState);
            expect(result).toEqual({});
        });

        it('should allow to add a value to the existing definition', () => {
            const result = getAdminDefinition({
                plugins: {
                    adminConsoleReducers: {
                        'add-something': (data: TestReducerState) => {
                            return {
                                ...data,
                                something: 'test',
                            };
                        },
                    },
                },
            } as unknown as GlobalState);
            expect(result.something).toEqual('test');
        });

        it('should allow to use multiple plugins', () => {
            type TestReducerState = {
                something?: string;
                otherThing?: string;
            };
            const result = getAdminDefinition({
                plugins: {
                    adminConsoleReducers: {
                        'add-something': (data: TestReducerState) => {
                            return {
                                ...data,
                                something: 'test',
                            };
                        },
                        'add-other-thing': (data: TestReducerState) => {
                            return {
                                ...data,
                                otherThing: 'other-thing',
                            };
                        },
                    },
                },
            } as unknown as GlobalState);
            expect(result.something).toEqual('test');
            expect(result.otherThing).toEqual('other-thing');
        });
    });

    describe('getConsoleAccess', () => {
        it('populates actions from delegated admin action decisions', () => {
            const state = {
                plugins: {adminConsoleReducers: {}},
                entities: {
                    users: {
                        currentUserId: 'user1',
                        profiles: {
                            user1: {id: 'user1', roles: 'system_user'},
                        },
                    },
                    roles: {
                        roles: {
                            system_user: {permissions: []},
                        },
                    },
                    renderPermissions: {
                        byResource: {
                            permission: {
                                '': {
                                    run_compliance_export: {allowed: true, evaluated: true, generation: 1},
                                    sysconsole_write_compliance: {allowed: false, evaluated: true, generation: 1},
                                },
                            },
                        },
                        invalidatedAt: 0,
                        invalidatedAtByResource: {},
                    },
                },
            } as unknown as GlobalState;

            const access = getConsoleAccess(state);
            expect(access.actions).toEqual({
                run_compliance_export: true,
                sysconsole_write_compliance: false,
            });
        });

        it('returns empty actions map when delegated admin decisions have not been loaded', () => {
            const state = {
                plugins: {adminConsoleReducers: {}},
                entities: {
                    users: {
                        currentUserId: 'user1',
                        profiles: {
                            user1: {id: 'user1', roles: 'system_user'},
                        },
                    },
                    roles: {
                        roles: {
                            system_user: {permissions: []},
                        },
                    },
                    renderPermissions: {
                        byResource: {},
                        invalidatedAt: 0,
                        invalidatedAtByResource: {},
                    },
                },
            } as unknown as GlobalState;

            expect(getConsoleAccess(state).actions).toEqual({});
        });
    });
});
