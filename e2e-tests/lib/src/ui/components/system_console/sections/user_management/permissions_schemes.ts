// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import MultiSelectDialog from './multi_select_dialog';
import PermissionCheckboxes from './permission_checkboxes';

import {saveSettingButton} from '@/ui/components/system_console/base_components';
import ConfirmModal from '@/ui/components/confirm_modal';

/**
 * System Console -> User Management -> Permissions: the schemes overview and the
 * team override scheme form, including the permission checkboxes shared by every scheme page.
 */
export default class PermissionsSchemes {
    readonly container: Locator;

    // Overview
    readonly systemSchemeLink: Locator;
    readonly teamOverrideSchemesLink: Locator;

    // Scheme form
    readonly schemeNameInput: Locator;
    readonly schemeDescriptionInput: Locator;
    readonly addTeamsButton: Locator;
    readonly saveSchemeButton: Locator;
    readonly header: Locator;
    readonly resetToDefaultButton: Locator;
    readonly cancelSchemeButton: Locator;
    readonly schemeSummaries: Locator;
    readonly allUsersPostReactions: Locator;
    readonly guestPostReactions: Locator;
    readonly checkboxes: PermissionCheckboxes;
    readonly confirmModal: ConfirmModal;
    /** The team selector dialog of the team override scheme form. */
    readonly teamSelector: MultiSelectDialog;

    constructor(container: Locator) {
        this.container = container;

        this.systemSchemeLink = container.getByTestId('systemScheme-link');
        this.teamOverrideSchemesLink = container.getByTestId('team-override-schemes-link');

        this.schemeNameInput = container.locator('#scheme-name');
        this.schemeDescriptionInput = container.locator('#scheme-description');
        this.addTeamsButton = container.getByTestId('add-teams');
        this.saveSchemeButton = saveSettingButton(container);
        this.header = container.locator('.admin-console__header');
        this.resetToDefaultButton = container.getByTestId('resetPermissionsToDefault');
        this.cancelSchemeButton = container.getByTestId('permission-scheme-cancel-button');
        this.schemeSummaries = container.getByTestId('permissions-scheme-summary');
        this.allUsersPostReactions = container.locator('#all_users-posts-reactions');
        this.guestPostReactions = container.locator('.guest').getByText('Post Reactions');
        this.checkboxes = new PermissionCheckboxes(container);
        this.confirmModal = ConfirmModal.onPage(container.page());
        this.teamSelector = new MultiSelectDialog(container.page());
    }

    async goto() {
        await this.container.page().goto('/admin_console/user_management/permissions');
    }

    /** Opens the System Scheme page directly. */
    async gotoSystemScheme() {
        await this.container.page().goto('/admin_console/user_management/permissions/system_scheme');
        await expect(this.header).toHaveText('System Scheme');
    }

    /** Opens the new team override scheme form directly. */
    async gotoNewTeamOverrideScheme() {
        await this.container.page().goto('/admin_console/user_management/permissions/team_override_scheme');
    }

    /** Opens the editor of a team override scheme directly. */
    async gotoTeamScheme(schemeId: string) {
        await this.container.page().goto(`/admin_console/user_management/permissions/team_override_scheme/${schemeId}`);
    }

    /** Verifies the permission schemes overview is open (the scheme editors redirect back to it). */
    async toBeOnOverview() {
        await expect(this.container.page()).toHaveURL(/\/admin_console\/user_management\/permissions\/?$/);
    }

    /** The summary card of the team override scheme with that name (any card when no name is given). */
    schemeSummary(schemeName?: string): Locator {
        return schemeName ? this.schemeSummaries.filter({hasText: schemeName}) : this.schemeSummaries;
    }

    /** The name line of a scheme summary card. */
    schemeSummaryHeader(schemeName?: string): Locator {
        return this.schemeSummary(schemeName).locator('.permissions-scheme-summary--header');
    }

    /** The teams line of a scheme summary card. */
    schemeSummaryTeams(schemeName?: string): Locator {
        return this.schemeSummary(schemeName).locator('.permissions-scheme-summary--teams');
    }

    /** The Delete link of a team override scheme in the overview list. */
    deleteSchemeLink(schemeName: string): Locator {
        return this.container.getByTestId(`${schemeName}-delete`);
    }

    /** Opens the System Scheme editor from the overview. */
    async openSystemScheme() {
        await this.systemSchemeLink.click();
    }

    /** Opens the new team override scheme form from the overview. */
    async openNewTeamOverrideScheme() {
        await this.teamOverrideSchemesLink.click();
    }

    /** Resets the system scheme to its defaults and confirms. */
    async resetToDefaults() {
        await this.resetToDefaultButton.scrollIntoViewIfNeeded();
        await this.resetToDefaultButton.click();
        await this.confirmModal.confirmButton.click();
    }

    /**
     * Saves a scheme. System scheme stays on the page and the button turns back to "Save";
     * team override schemes redirect to the permissions page (waitUntilConfigSaved = false).
     */
    async saveConfigForScheme(waitUntilConfigSaved = true, confirm = false) {
        // The team scheme page also renders the "Add" button of its team selector with the same test id
        if (await this.saveSchemeButton.isEnabled()) {
            await this.saveSchemeButton.click();
        }
        if (confirm) {
            await this.confirmModal.confirmButton.click();
        }
        if (waitUntilConfigSaved) {
            await expect(this.saveSchemeButton).toHaveText('Save');
        } else {
            await this.toBeOnOverview();
        }
    }

    /** Creates a team override scheme that applies to the team. */
    async createTeamOverrideScheme(schemeName: string, teamDisplayName: string) {
        await this.goto();
        await this.openNewTeamOverrideScheme();
        await this.schemeNameInput.fill(schemeName);
        await this.addTeam(teamDisplayName);
        await this.saveConfigForScheme(false);
    }

    /** Opens the permissions page and clicks edit or delete (confirming it) for a team override scheme. */
    async editOrDeleteTeamScheme(schemeName: string, editOrDelete: 'edit' | 'delete') {
        await this.goto();
        if (editOrDelete === 'edit') {
            await this.editSchemeLink(schemeName).click();
        } else {
            await this.deleteSchemeLink(schemeName).click();
            await this.confirmModal.confirmButton.click();
        }
    }

    async toBeVisible() {
        await expect(this.systemSchemeLink).toBeVisible();
    }

    /** The checkbox of a permission, e.g. 'all_users-private_channel-create_private_channel-checkbox'. */
    permission(permissionId: string): Locator {
        return this.container.getByTestId(permissionId);
    }

    /** The Edit link of a team override scheme in the overview list. */
    editSchemeLink(schemeName: string): Locator {
        return this.container.getByTestId(`${schemeName}-edit`);
    }

    /** Opens the new team override scheme form and enters its name and description. */
    async startTeamOverrideScheme(name: string, description: string) {
        await this.teamOverrideSchemesLink.click();
        await this.schemeNameInput.fill(name);
        await this.schemeDescriptionInput.fill(description);
    }

    /** Adds the team with the given display name to the scheme being edited. */
    async addTeam(teamDisplayName: string) {
        await this.addTeamsButton.click();
        await this.teamSelector.addFirstMatch(teamDisplayName);
    }

    /** Whether the permission is currently checked. */
    async isPermissionChecked(permissionId: string): Promise<boolean> {
        return /checked/.test((await this.permission(permissionId).getAttribute('class')) ?? '');
    }

    /** Clicks the permission checkbox only when its state differs from the wanted one. */
    async setPermission(permissionId: string, value: boolean) {
        const permission = this.permission(permissionId);
        await expect(permission).toBeVisible();
        if ((await this.isPermissionChecked(permissionId)) !== value) {
            await permission.click();
        }
    }

    async saveScheme() {
        await this.saveSchemeButton.click();
    }
}
