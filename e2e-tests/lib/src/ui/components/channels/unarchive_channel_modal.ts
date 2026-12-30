// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import GenericConfirmModal from './generic_confirm_modal';
import RequiredAttributesForm from './required_attributes_form';

/**
 * The Unarchive Channel confirmation modal. It asks for the required channel
 * attribute values the channel lacks and the person can set ("Set and
 * unarchive"), or shows a notice when only a channel admin can set them.
 */
export default class UnarchiveChannelModal extends GenericConfirmModal {
    readonly requiredAttributes: Locator;
    readonly flaggedNotice: Locator;
    readonly attributes: RequiredAttributesForm;

    constructor(container: Locator) {
        super(container, /^(Unarchive|Set and unarchive)$/);
        this.requiredAttributes = container.getByTestId('unarchiveChannelModalRequiredAttributes');
        this.flaggedNotice = container.getByTestId('unarchiveChannelModalFlaggedNotice');
        this.attributes = new RequiredAttributesForm(this.requiredAttributes);
    }
}
