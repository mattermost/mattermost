// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import GenericConfirmModal from './generic_confirm_modal';

/**
 * The "Leave the team?" confirmation dialog, shown from the team menu's Leave team action.
 */
export default class LeaveTeamModal extends GenericConfirmModal {
    constructor(container: Locator) {
        super(container, 'Yes', 'No');
    }
}
