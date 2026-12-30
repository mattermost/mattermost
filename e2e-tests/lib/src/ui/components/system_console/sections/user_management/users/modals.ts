// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import BaseModal from '@/ui/components/system_console/base_modal';

/**
 * Manage Roles modal (System Console -> Users -> Action -> Manage roles)
 */
export class ManageRolesModal extends BaseModal {
    readonly saveButton: Locator;
    readonly systemAdminRadio: Locator;
    readonly delegatedRolesSection: Locator;
    readonly delegatedRolesTitle: Locator;

    constructor(container: Locator) {
        super(container);
        this.saveButton = container.getByRole('button', {name: 'Save'});
        this.systemAdminRadio = container.locator('input[name="systemadmin"]');
        this.delegatedRolesSection = container.locator('.manage-roles-modal__delegated-roles');
        this.delegatedRolesTitle = container.getByText('Delegated Administration Roles', {exact: true});
    }

    /**
     * Get the checkbox for a delegated administration role by its display name
     * (e.g. "User Manager", "System Manager", "Viewer").
     */
    getDelegatedRoleCheckbox(roleDisplayName: string): Locator {
        return this.delegatedRolesSection.locator('label').filter({hasText: roleDisplayName}).getByRole('checkbox');
    }

    async save() {
        await this.saveButton.click();
        await expect(this.container).not.toBeVisible();
    }
}

/**
 * Revoke All Sessions confirmation (System Console -> Users -> Revoke All Sessions)
 */
export class RevokeAllSessionsModal extends BaseModal {
    readonly titleText: Locator;
    readonly messageText: Locator;
    readonly revokeButton: Locator;

    constructor(container: Locator) {
        super(container);
        this.titleText = container.getByText('Revoke all sessions in the system');
        this.messageText = container.getByText(
            'This action revokes all sessions in the system. All users will be logged out from all devices, including your session. Are you sure you want to revoke all sessions?',
        );
        this.revokeButton = container.getByRole('button', {name: 'Revoke All Sessions'});
    }
}

/**
 * Reset Password modal (System Console -> Users -> Action -> Reset password)
 */
export class ResetPasswordModal extends BaseModal {
    readonly resetButton: Locator;
    readonly passwordInput: Locator;
    readonly currentPasswordInput: Locator;

    constructor(container: Locator) {
        super(container);
        this.resetButton = container.getByRole('button', {name: 'Reset'});
        this.passwordInput = container.getByLabel('New password');
        this.currentPasswordInput = container.getByLabel('Current password');
    }

    async reset() {
        await this.resetButton.click();
        await expect(this.container).not.toBeVisible();
    }

    /** Text of an error or hint shown in the modal. */
    text(text: string | RegExp): Locator {
        return this.container.getByText(text);
    }

    async fillPassword(password: string) {
        await this.passwordInput.fill(password);
    }
}

/**
 * Update Email modal (System Console -> Users -> Action -> Update email)
 */
export class UpdateEmailModal extends BaseModal {
    readonly updateButton: Locator;
    readonly emailInput: Locator;

    constructor(container: Locator) {
        super(container);
        this.updateButton = container.getByRole('button', {name: 'Update'});
        this.emailInput = container.getByLabel('New email');
    }

    async update() {
        await this.updateButton.click();
        await expect(this.container).not.toBeVisible();
    }

    /** Text of an error shown in the modal. */
    text(text: string | RegExp): Locator {
        return this.container.getByText(text);
    }

    async fillEmail(email: string) {
        await this.emailInput.fill(email);
    }
}
