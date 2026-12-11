// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {dmGmDenialFromError} from './dm_gm_access';

describe('dmGmDenialFromError', () => {
    const recorded = (serverErrorId: string, channelId?: string) => {
        const action = dmGmDenialFromError({server_error_id: serverErrorId, message: ''}, channelId);
        return action && {resourceId: action.data.resourceId, actions: action.data.actions};
    };

    test.each([
        ['api.channel.dm_gm_read_access.recipient_denied.app_error', 'dm_gm_read_access'],
        ['api.channel.dm_gm_write_access.recipient_denied.app_error', 'dm_gm_write_access'],
    ])('records %s for its conversation only', (id, action) => {
        expect(recorded(id, 'dm1')).toEqual({resourceId: 'dm1', actions: {[action]: {allowed: false, evaluated: true}}});
        expect(recorded(id)).toBeUndefined();
    });

    test('records a denial of the session for the session', () => {
        expect(recorded('api.channel.dm_gm_read_access.abac_denied.app_error', 'dm1')).toEqual({resourceId: '', actions: {dm_gm_read_access: {allowed: false, evaluated: true}}});
    });
});
