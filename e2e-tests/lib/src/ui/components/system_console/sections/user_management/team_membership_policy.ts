// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import PolicyDataGrid from '../system_attributes/policy_data_grid';
import {searchInputIn} from '../system_attributes/policy_modal';
import PolicyRuleEditor from '../system_attributes/policy_rule_editor';

import TeamsList from './teams_list';

/**
 * A webapp ConfirmModal on the team page, found by (part of) its title.
 */
export class TeamPolicyConfirmDialog {
    readonly container: Locator;

    constructor(page: Page, title: string) {
        this.container = page.locator('.ConfirmModal').filter({hasText: title});
    }

    /** Text inside the dialog body, by string or pattern. */
    text(matcher: string | RegExp): Locator {
        return this.container.getByText(matcher);
    }

    button(name: string): Locator {
        return this.container.getByRole('button', {name});
    }

    async toBeVisible(timeout?: number) {
        await expect(this.container).toBeVisible({timeout});
    }

    async toBeHidden(timeout?: number) {
        await expect(this.container).not.toBeVisible({timeout});
    }
}

/**
 * System Console -> User Management -> Teams: the teams list and the team's configuration page, whose
 * "Team Management" section hosts the membership policy panel (enforce toggle, linked policies,
 * team-specific rules, sync footer).
 */
export default class TeamMembershipPolicy {
    readonly page: Page;

    // Teams list
    readonly teamsList: TeamsList;
    readonly teamRows: Locator;
    readonly teamSearchInput: Locator;
    readonly teamManagementHeading: Locator;

    // Team page: policy panel
    readonly enforceToggle: Locator;
    readonly linkToPolicyButton: Locator;
    readonly policyPanel: Locator;
    readonly removePolicyButton: Locator;
    readonly goToPolicyButton: Locator;
    readonly policyListHeader: Locator;
    readonly policyListCheckboxes: Locator;
    readonly policyPickerModal: Locator;
    readonly policyPicker: PolicyDataGrid;
    readonly groupSyncedNotice: Locator;
    readonly noPolicyAssignedMessage: Locator;
    readonly mustSelectPolicyError: Locator;

    // Team page: custom rules panel
    readonly rulesPanel: Locator;
    readonly rulesTitle: Locator;
    readonly rules: PolicyRuleEditor;
    readonly autoAddCheckbox: Locator;
    readonly syncFooter: Locator;
    readonly syncFooterText: Locator;
    readonly syncFooterLink: Locator;

    // Page-level actions and dialogs
    readonly saveButton: Locator;
    readonly applyButton: Locator;
    readonly applyDialog: TeamPolicyConfirmDialog;
    readonly disconnectDialog: TeamPolicyConfirmDialog;

    // Policy editor reached from the team page
    readonly editPolicyHeading: Locator;
    readonly editorBackArrow: Locator;
    readonly discardChangesPrompt: Locator;

    constructor(page: Page) {
        this.page = page;

        this.teamsList = new TeamsList(page.locator('body'));
        this.teamRows = new PolicyDataGrid(page).rows;
        this.teamSearchInput = searchInputIn(page);
        this.teamManagementHeading = page.getByText('Team Management', {exact: true});

        this.enforceToggle = page.locator('[data-testid="policy-enforce-toggle-button"]');
        this.linkToPolicyButton = page.locator('[data-testid="link-to-a-policy"]');
        this.policyPanel = page.locator('#team_access_control_with_policy');
        this.removePolicyButton = page.getByLabel('Remove policy');
        this.goToPolicyButton = this.policyPanel.getByLabel('Go to the policy');
        this.policyListHeader = this.policyPanel.locator('.team-policy-list__header');
        this.policyListCheckboxes = this.policyPanel.locator('.team-policy-list input[type="checkbox"]');
        this.policyPickerModal = page.locator('[role="dialog"]').filter({hasText: 'Select a Membership Policy'});
        this.policyPicker = new PolicyDataGrid(this.policyPickerModal);
        this.groupSyncedNotice = page.getByText(/Group synced teams cannot use a membership policy/i);
        this.noPolicyAssignedMessage = page.getByText(/No membership policy assigned/i);
        this.mustSelectPolicyError = page.getByText(/must select a membership policy or define custom access rules/i);

        this.rulesPanel = page.locator('#team_level_access_rules');
        this.rulesTitle = this.rulesPanel.getByText('Team-specific membership rules');
        this.rules = new PolicyRuleEditor(page, this.rulesPanel);
        this.autoAddCheckbox = page.locator('[data-testid="team-auto-add-members-checkbox"]');
        this.syncFooter = this.rulesPanel.locator('.SyncStatusFooter');
        this.syncFooterText = this.syncFooter.locator('.SyncStatusFooter__text');
        this.syncFooterLink = this.syncFooter.locator('.SyncStatusFooter__link');

        this.saveButton = page.getByRole('button', {name: 'Save'});
        this.applyButton = page.getByRole('button', {name: 'Apply'});
        this.applyDialog = new TeamPolicyConfirmDialog(page, 'Apply membership policy');
        this.disconnectDialog = new TeamPolicyConfirmDialog(page, 'Remove this team from policy');

        this.editPolicyHeading = page.getByText('Edit Membership Policy');
        this.editorBackArrow = page.locator('.fa.fa-angle-left.back');
        this.discardChangesPrompt = page.getByText('Discard Changes?');
    }

    /** The linked policy's row in the team's policy panel (scoped to avoid the picker modal's rows). */
    linkedPolicy(policyName: string): Locator {
        return this.policyPanel.locator('.policy-name').filter({hasText: policyName});
    }

    /** Text in the policy list header ("Policy Name", "Actions", "Auto-add"...). */
    policyListHeaderText(text: string, exact = false): Locator {
        return this.policyListHeader.getByText(text, {exact});
    }

    /**
     * Resolve when the team's policy fetch (fired on mount) has settled. Arm it BEFORE navigating so the
     * response is not missed; a 404 (no policy yet) or timeout is swallowed.
     */
    waitForPolicyFetch(teamId: string): Promise<void> {
        return this.page
            .waitForResponse((resp) => resp.url().includes(`/teams/${teamId}/access_control/policy`), {
                timeout: 20000,
            })
            .then(() => undefined)
            .catch(() => {});
    }

    async reload() {
        await this.page.reload();
        await this.page.waitForLoadState('networkidle');
    }

    async waitForNetworkIdle() {
        await this.page.waitForLoadState('networkidle');
    }

    // ── Teams list ──────────────────────────────────────────────────────

    async gotoTeamsList() {
        await this.page.goto('/admin_console/user_management/teams');
    }

    /** The "Management" cell of a team's row ("Attribute Based", "Invite Only"...), keyed by team name. */
    managementCell(teamName: string): Locator {
        return this.teamsList.managementCell(teamName);
    }

    /** Search the teams list and wait on the debounced server-side search instead of a fixed sleep. */
    async searchTeamsAndWait(term: string) {
        const searchDone = this.page
            .waitForResponse((resp) => resp.url().includes('/teams/search'), {timeout: 15000})
            .catch(() => {});
        await this.teamSearchInput.fill(term);
        await searchDone;
    }

    /** Navigate to a team's configuration page from the Teams list and wait for it to load. */
    async openTeamConfig(teamDisplayName: string) {
        await this.gotoTeamsList();

        // Let the unfiltered first load land, so it can't overwrite the search results.
        await expect(this.teamRows.first()).toBeVisible({timeout: 15_000});

        await this.teamSearchInput.fill(teamDisplayName);

        const row = this.teamRows.filter({hasText: teamDisplayName}).first();
        await expect(row).toBeVisible({timeout: 15_000});
        await row.getByText('Edit').click();

        await this.page.waitForURL(/\/admin_console\/user_management\/teams\/[a-z0-9]+$/, {timeout: 15_000});
        await expect(this.teamManagementHeading).toBeVisible({timeout: 15_000});
    }

    // ── Team page ───────────────────────────────────────────────────────

    async setEnforceToggle(on: boolean) {
        await this.enforceToggle.waitFor({state: 'visible', timeout: 10000});
        if (on) {
            await this.enforceToggle.check({force: true});
        } else {
            await this.enforceToggle.uncheck({force: true});
        }
    }

    /** Click "Link to a policy", wait for the picker modal and choose `policyName` in it. */
    async linkPolicy(policyName: string) {
        await this.linkToPolicyButton.click();
        await this.policyPickerModal.waitFor({state: 'visible', timeout: 5000});
        const policyRow = await this.policyPicker.findRow(policyName);
        await policyRow.click();
    }

    /** Click the row's Remove action and confirm the disconnect dialog. */
    async removeLinkedPolicy() {
        await this.removePolicyButton.click();
        await this.disconnectDialog.toBeVisible(5000);
        await this.disconnectDialog.button('Remove policy').click();
        await this.disconnectDialog.toBeHidden(5000);
    }

    /** Click Save, then Apply on the plain (non-dialog) "Apply" button. */
    async saveAndApply() {
        await this.saveButton.click();
        await expect(this.applyButton).toBeVisible({timeout: 5000});
        await this.applyButton.click();
        await this.page.waitForLoadState('networkidle');
    }

    /** Click Save and confirm the "Apply membership policy" dialog. */
    async saveAndConfirmApplyDialog() {
        await this.saveButton.click();
        await this.applyDialog.toBeVisible(15000);
        await this.applyDialog.button('Apply').click();
        await this.applyDialog.toBeHidden(10000);
    }

    // ── Team rules CEL editor ───────────────────────────────────────────

    async switchRulesMode() {
        const toggle = this.page.getByTestId('team-rules-editor-mode-toggle');
        await expect(toggle).toBeEnabled({timeout: 60_000});
        await toggle.click();
    }

    async typeRulesCel(expression: string) {
        await this.rules.monacoEditor.waitFor({state: 'visible', timeout: 10_000});
        await this.rules.monacoLines.click({force: true});
        await this.page.keyboard.press('ControlOrMeta+a');
        await this.page.keyboard.type(expression, {delay: 10});
    }

    async expectRulesValidation(state: 'validated' | 'error') {
        await expect(this.rules.celStatusBar).toHaveAttribute('data-validation-state', state, {timeout: 10_000});
    }
}
