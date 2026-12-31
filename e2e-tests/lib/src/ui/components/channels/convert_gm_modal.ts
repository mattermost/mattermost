// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import GenericConfirmModal from './generic_confirm_modal';
import RequiredAttributesForm from './required_attributes_form';

/**
 * The "Convert to Private Channel" dialog opened from a group message's header menu.
 */
export default class ConvertGmModal extends GenericConfirmModal {
    readonly nameInput: Locator;
    readonly attributes: RequiredAttributesForm;

    constructor(container: Locator) {
        super(container, 'Convert to private channel');
        this.nameInput = container.getByPlaceholder('Channel name', {exact: true});
        this.attributes = new RequiredAttributesForm(container.getByTestId('channelAttributesForm'));
    }

    async fillName(name: string) {
        await this.nameInput.fill(name);
    }
}
