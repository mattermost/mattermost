// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import PolicyRuleEditor from './policy_rule_editor';

export const PERMISSION_POLICIES_PATH = '/admin_console/system_attributes/permission_policies';

export type PermissionPolicyPermission =
    | 'Download Files'
    | 'Upload Files'
    | 'Channel Read Access'
    | 'Channel Write Access'
    | 'Manage Channel'
    | 'Create Burn-on-Read Message';

export type PermissionPolicyRole = 'system_guest' | 'system_user' | 'system_admin' | 'system_bot';

// Menu items are keyed by their action value, e.g. pp-add-permission-download_file_attachment.
const PERMISSION_OPTION_IDS: Record<PermissionPolicyPermission, string> = {
    'Download Files': 'pp-add-permission-download_file_attachment',
    'Upload Files': 'pp-add-permission-upload_file_attachment',
    'Channel Read Access': 'pp-add-permission-channel_read_access',
    'Channel Write Access': 'pp-add-permission-channel_write_access',
    'Manage Channel': 'pp-add-permission-channel_management_access',
    'Create Burn-on-Read Message': 'pp-add-permission-create_burn_on_read_post',
};

/**
 * System Console -> System Attributes -> Permission Policies: the policy list and the "Add policy"
 * form (role, CEL expression, permissions).
 */
export default class PermissionPolicyForm {
    readonly page: Page;
    readonly rules: PolicyRuleEditor;

    readonly addPolicyButton: Locator;
    readonly nameInput: Locator;
    readonly roleSelectorButton: Locator;
    readonly switchToAdvancedButton: Locator;
    readonly addPermissionButton: Locator;
    readonly saveButton: Locator;
    readonly channelAccessConfirmModal: Locator;
    readonly channelAccessConfirmSaveButton: Locator;

    constructor(page: Page) {
        this.page = page;
        this.rules = new PolicyRuleEditor(page);

        this.addPolicyButton = page.getByRole('button', {name: 'Add policy'});
        this.nameInput = page.getByPlaceholder('Add a unique policy name');
        this.roleSelectorButton = page.locator('#pp-role-selector-btn');
        this.switchToAdvancedButton = page.getByRole('button', {name: 'Switch to Advanced Mode'});
        this.addPermissionButton = page.getByRole('button', {name: 'Add permission'});
        this.saveButton = page.getByRole('button', {name: 'Save'}).last();
        this.channelAccessConfirmModal = page.locator('#channel-access-confirm-modal');
        this.channelAccessConfirmSaveButton = this.channelAccessConfirmModal.getByRole('button', {
            name: 'Save policy',
        });
    }

    roleOption(role: PermissionPolicyRole): Locator {
        return this.page.locator(`#pp-role-option-${role}`);
    }

    permissionOption(permission: PermissionPolicyPermission): Locator {
        return this.page.locator(`#${PERMISSION_OPTION_IDS[permission]}`);
    }

    /**
     * Open Permission Policies and ensure the route is available. Throws a clear error when the webapp
     * bundle does not include this page.
     */
    async goto() {
        const {page} = this;
        await page.goto(PERMISSION_POLICIES_PATH);
        await page.waitForLoadState('networkidle');

        if (page.url().includes('/admin_console/about/license')) {
            throw new Error(
                'Permission Policies page is unavailable and redirected to License. Rebuild and run webapp from a branch that includes the permission policies route before running ABAC tests.',
            );
        }
    }

    /** Open the "Add policy" form from the (already open) list page. */
    async openAddPolicyForm() {
        await this.addPolicyButton.waitFor({state: 'visible', timeout: 15000});
        await this.addPolicyButton.click();
        await this.page.waitForLoadState('networkidle');
    }

    /** Fill the name and, unless it is the default (system_user), pick the role. */
    async fillNameAndRole(name: string, role?: PermissionPolicyRole) {
        await this.nameInput.fill(name);

        // Set role if not the default (system_user) using the role dropdown
        if (role && role !== 'system_user') {
            await this.roleSelectorButton.click();
            await this.roleOption(role).click();
        }
    }

    /**
     * Create a permission policy using the CEL (Advanced) editor. `ensureAttributes` re-creates the user
     * attributes when the "Switch to Advanced Mode" button is disabled (a parallel test may have deleted
     * all CPA fields), and the form is reloaded before clicking.
     */
    async createPolicy(options: {
        name: string;
        celExpression: string;
        permissions: PermissionPolicyPermission[];
        role?: PermissionPolicyRole;
        ensureAttributes?: () => Promise<void>;
    }): Promise<void> {
        const {page, rules} = this;

        await this.goto();
        await this.openAddPolicyForm();

        await this.fillNameAndRole(options.name, options.role);

        // Switch to Advanced (CEL) mode and enter expression.
        // The button is disabled when no user-attribute fields exist. If another test's
        // afterEach deleted all CPA fields between the caller's ensure call and now,
        // re-create them and reload the "Add policy" form before clicking.
        if (await this.switchToAdvancedButton.isDisabled()) {
            if (options.ensureAttributes) {
                await options.ensureAttributes();
            }
            await this.goto();
            await this.openAddPolicyForm();
            // Re-fill policy name and role after the form reload.
            await this.fillNameAndRole(options.name, options.role);
        }
        await expect(this.switchToAdvancedButton).toBeEnabled({timeout: 10000});
        await this.switchToAdvancedButton.click();

        await rules.focusCelEditor();
        await page.waitForTimeout(300);

        const isMac = process.platform === 'darwin';
        await rules.replaceCelExpression(options.celExpression, isMac ? 'Meta+a' : 'Control+a');

        // Add each permission via the menu.
        for (const permission of options.permissions) {
            await this.addPermissionButton.click();
            await this.permissionOption(permission).click();
        }

        await this.saveButton.click();

        // A policy with Channel Read Access or Manage Channel shows a confirmation dialog
        // before saving. Channel Write Access and file-only policies save straight through,
        // so the dialog is optional.
        if (options.permissions.includes('Channel Read Access') || options.permissions.includes('Manage Channel')) {
            await this.channelAccessConfirmModal.waitFor({state: 'visible'});
            await this.channelAccessConfirmSaveButton.click();
        }

        await page.waitForLoadState('networkidle');
    }
}
