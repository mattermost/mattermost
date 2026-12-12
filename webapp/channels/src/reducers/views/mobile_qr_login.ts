// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {combineReducers} from 'redux';

import {UserTypes} from 'mattermost-redux/action_types';

import {ActionTypes, ModalIdentifiers} from 'utils/constants';

import type {MMAction} from 'types/store';
import type {MobileQRLoginRedeemed} from 'types/store/views';

function redeemed(state: MobileQRLoginRedeemed | null = null, action: MMAction): MobileQRLoginRedeemed | null {
    switch (action.type) {
    case ActionTypes.MOBILE_QR_LOGIN_REDEEMED:
        return action.data;
    case ActionTypes.MODAL_OPEN:
    case ActionTypes.MODAL_CLOSE:
        return action.modalId === ModalIdentifiers.MOBILE_QR_LOGIN ? null : state;
    case UserTypes.LOGOUT_SUCCESS:
        return null;
    default:
        return state;
    }
}

export default combineReducers({
    redeemed,
});
