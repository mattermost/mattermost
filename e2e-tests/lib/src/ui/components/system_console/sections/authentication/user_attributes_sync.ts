// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * The "User attributes sync" section of the AD/LDAP and SAML pages: one input per user attribute, holding the name of
 * the directory or identity-provider attribute it is synced from.
 */
export default class UserAttributesSync {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    /** The input of a user attribute, found by the attribute's name. */
    input(attributeName: string): Locator {
        return this.container.getByTestId(`custom_profile_attribute-${attributeName}input`);
    }

    /** The help text under the input of a user attribute. */
    helpText(attributeName: string): Locator {
        return this.container.getByTestId(`custom_profile_attribute-${attributeName}help-text`);
    }

    /** The note that an attribute is linked to a Global Attribute of the given type, so sync cannot populate it. */
    linkedNotice(attributeName: string, type: string): Locator {
        return this.helpText(attributeName).getByText(`linked to an attribute of type ${type}`);
    }
}
