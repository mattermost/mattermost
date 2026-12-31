// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import ConfirmModal from '../confirm_modal';

import RequiredAttributesForm from './required_attributes_form';

/**
 * The confirmation shown before a public channel becomes private, from Channel
 * Settings or the System Console channel page. It also asks for any required
 * attribute values the channel still lacks.
 */
export default class ConvertPrivateConfirmModal extends ConfirmModal {
    readonly attributes: RequiredAttributesForm;

    constructor(page: Page) {
        super(page.locator('#confirmModal'));
        this.attributes = new RequiredAttributesForm(this.container.getByTestId('channelAttributesForm'));
    }
}
