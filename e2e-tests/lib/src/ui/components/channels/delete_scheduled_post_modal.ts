// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import GenericConfirmModal from './generic_confirm_modal';

export default class DeleteScheduledPostModal extends GenericConfirmModal {
    constructor(container: Locator) {
        super(container, 'Yes, delete');
    }
}
