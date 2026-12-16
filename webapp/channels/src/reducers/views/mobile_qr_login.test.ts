// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {UserTypes} from 'mattermost-redux/action_types';

import {ActionTypes, ModalIdentifiers} from 'utils/constants';

import reducer from './mobile_qr_login';

describe('reducers/views/mobile_qr_login', () => {
    const redeemed = {sourceSessionId: 'source', sessionId: 'new', platform: 'iPhone', os: 'iOS 18'};
    const withRedeemed = reducer(undefined, {type: ActionTypes.MOBILE_QR_LOGIN_REDEEMED, data: redeemed});

    test('starts empty', () => {
        expect(reducer(undefined, {type: 'unknown'})).toEqual({redeemed: null});
    });

    test('stores the redeemed event data', () => {
        expect(withRedeemed).toEqual({redeemed});
    });

    test.each([
        [ActionTypes.MODAL_OPEN, ModalIdentifiers.MOBILE_QR_LOGIN, null],
        [ActionTypes.MODAL_CLOSE, ModalIdentifiers.MOBILE_QR_LOGIN, null],
        [ActionTypes.MODAL_OPEN, 'other_modal', redeemed],
        [ActionTypes.MODAL_CLOSE, 'other_modal', redeemed],
    ])('%s of %s leaves redeemed as %j', (type, modalId, expected) => {
        expect(reducer(withRedeemed, {type, modalId}).redeemed).toEqual(expected);
    });

    test('clears on logout', () => {
        expect(reducer(withRedeemed, {type: UserTypes.LOGOUT_SUCCESS}).redeemed).toBeNull();
    });
});
