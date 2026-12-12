// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ActionTypes} from 'utils/constants';

import type {MobileQRLoginRedeemed} from 'types/store/views';

export function mobileQRLoginRedeemed(redeemed: MobileQRLoginRedeemed) {
    return {
        type: ActionTypes.MOBILE_QR_LOGIN_REDEEMED,
        data: redeemed,
    };
}
