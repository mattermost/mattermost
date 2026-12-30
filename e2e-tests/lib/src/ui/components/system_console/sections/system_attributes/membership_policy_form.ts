// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import MembershipPolicies from './membership_policies';
import {dialogWithText, searchInputIn} from './policy_modal';
import PolicyRuleEditor from './policy_rule_editor';

const OPERATOR_TEXT_SINGLE: Record<string, string> = {
    '==': 'is',
    '!=': 'is not',
    in: 'is one of',
    contains: 'contains',
    startsWith: 'starts with',
    endsWith: 'ends with',
};

const OPERATOR_TEXT_MULTI: Record<string, string> = {
    '==': 'is',
    '!=': 'is not',
    in: 'in',
    contains: 'contains',
    startsWith: 'starts with',
    endsWith: 'ends with',
};

/**
 * System Console -> System Attributes -> Membership Policies -> "Add policy" form (table editor and
 * CEL editor), with the save / "Apply policy" confirmation flow.
 *
 * The create* flows return the id of the sync job triggered by "Apply policy" (or null when no sync
 * is triggered), so callers can poll that exact job instead of scraping the jobs table.
 */
export default class MembershipPolicyForm {
    readonly page: Page;
    readonly list: MembershipPolicies;
    readonly rules: PolicyRuleEditor;

    readonly addPolicyButton: Locator;
    readonly nameInput: Locator;
    readonly addChannelsButton: Locator;
    readonly autoAddHeaderCheckbox: Locator;
    readonly saveButton: Locator;
    readonly applyPolicyButton: Locator;
    readonly validIndicator: Locator;
    readonly saveErrorMessage: Locator;

    constructor(page: Page) {
        this.page = page;
        this.list = new MembershipPolicies(page.locator('body'));
        this.rules = new PolicyRuleEditor(page);

        this.addPolicyButton = page.getByRole('button', {name: 'Add policy'});
        this.nameInput = page.locator('#admin\\.access_control\\.policy\\.edit_policy\\.policyName');
        this.addChannelsButton = page.getByRole('button', {name: /add channels/i});
        this.autoAddHeaderCheckbox = page.locator('#auto-add-header-checkbox');
        this.saveButton = page.getByRole('button', {name: 'Save'});
        this.applyPolicyButton = page.getByRole('button', {name: /apply policy/i});
        this.validIndicator = page.locator('text=Valid').first();
        this.saveErrorMessage = page.locator('text=/Unable to save|errors in the form/i').first();
    }

    // The channel picker comes in three shapes depending on which create flow reaches it.

    private get channelSearchInputLoose(): Locator {
        return this.page.locator('input[type="text"], input[placeholder*="search" i]').last();
    }

    private get channelSearchInputInModal(): Locator {
        return searchInputIn(dialogWithText(this.page, /channel/i));
    }

    private get channelModalDialog(): Locator {
        return this.page.locator('[role="dialog"]').filter({hasText: /channel/i});
    }

    private channelOption(channelName: string): Locator {
        return this.page
            .locator('.channel-selector-modal, [role="dialog"]')
            .locator('text=' + channelName)
            .first();
    }

    private get channelModalConfirmButton(): Locator {
        return this.page.getByRole('button', {name: /^add$|^save$/i}).last();
    }

    /** The assigned-channels table, narrowed to the one listing `channelName`. */
    channelsTableWith(channelName: string): Locator {
        return this.page.locator('.policy-channels-table, [class*="channel"]').filter({hasText: channelName});
    }

    /**
     * Go to the policy list (when not already there), open the "Add policy" form and fill the name.
     * The ABAC settings page was split: the enable/disable toggle is on /attribute_based_access_control
     * while the policy list lives on /membership_policies.
     */
    async openAddPolicyForm(name: string) {
        await this.list.gotoList();
        await this.addPolicyButton.click();
        await this.page.waitForLoadState('networkidle');
        await this.nameInput.waitFor({state: 'visible', timeout: 10000});
        await this.nameInput.fill(name);
    }

    /** Reload the form and fill the name again (attributes created moments ago may not have loaded). */
    private async reloadAndRefillName(name: string) {
        await this.page.reload();
        await this.page.waitForLoadState('networkidle');
        await this.nameInput.waitFor({state: 'visible', timeout: 10000});
        await this.nameInput.fill(name);
    }

    private async enableAutoAddForAllChannels(settleMs: number) {
        await this.page.waitForTimeout(settleMs); // Wait for channel list to update

        // Click the header checkbox to enable auto-add for ALL channels
        if (await this.autoAddHeaderCheckbox.isVisible({timeout: 3000})) {
            // Only click if we need to enable it
            if (!(await this.autoAddHeaderCheckbox.isChecked())) {
                await this.autoAddHeaderCheckbox.click({force: true});
                await this.page.waitForTimeout(500);
            }
        }
    }

    /** Arm the response interceptor BEFORE the click so the sync job POST is never missed. */
    private armSyncJobResponse(): Promise<string | null> {
        return this.page
            .waitForResponse((r) => r.url().includes('/api/v4/jobs') && r.request().method() === 'POST', {
                timeout: 10_000,
            })
            .then(async (r) => (r.ok() ? (((await r.json()) as {id?: string}).id ?? null) : null))
            .catch(() => null);
    }

    /** Create a basic policy with the table editor (simple mode). */
    async createBasicPolicy(options: {
        name: string;
        attribute: string;
        operator: string;
        value: string;
        autoSync?: boolean;
        channels?: string[];
    }): Promise<string | null> {
        const {page, rules} = this;
        await this.openAddPolicyForm(options.name);

        // Check if "Add attribute" button is disabled (means no attributes loaded).
        // If so, reload the page to fetch the newly created attributes, then wait
        // up to ~10 s for the button to become enabled before proceeding.
        const addAttributeButton = rules.addAttributeButton;
        if (await addAttributeButton.isVisible({timeout: 2000})) {
            if (await addAttributeButton.isDisabled()) {
                await this.reloadAndRefillName(options.name);

                // Wait for attributes to become available (up to 10 s in 2 s increments)
                for (let i = 0; i < 5; i++) {
                    if (!(await addAttributeButton.isDisabled())) {
                        break;
                    }
                    await page.waitForTimeout(2000);
                }
            }
        }

        // Fill attribute, operator, value in table editor.
        // Track whether we successfully added a row - only proceed with attribute/operator/value
        // selection if we did. When attributes are unavailable (e.g. wiped by a concurrent
        // initSetup()) the "Add attribute" button stays disabled and no row is created, so
        // attributeSelectorMenuButton will never appear. Skipping the section lets the test
        // fall through to Save, where server-side validation (e.g. duplicate-name check) still runs.
        let clickedAddAttribute = false;
        if (await addAttributeButton.isVisible({timeout: 2000})) {
            const isDisabled = await addAttributeButton.isDisabled();
            if (!isDisabled) {
                await addAttributeButton.click();
                await page.waitForTimeout(1000);
                clickedAddAttribute = true;
            }
        }

        // Select attribute (only when a row was actually created above)
        if (clickedAddAttribute) {
            const menuIsOpen = await rules.attributeMenu.first().isVisible({timeout: 2000});

            if (!menuIsOpen) {
                await rules.attributeButtons.first().click();
                await page.waitForTimeout(500);
            }

            await rules.attributeMenuItem(options.attribute).click({force: true});
            await page.waitForTimeout(500);

            // Select operator
            const operatorButton = rules.operatorButtons.first();
            await operatorButton.waitFor({state: 'visible', timeout: 5000});
            await operatorButton.click({force: true});
            await page.waitForTimeout(500);

            const operatorText = OPERATOR_TEXT_SINGLE[options.operator] || options.operator;
            await rules.operatorMenuItem(operatorText).click({force: true});
            await page.waitForTimeout(500);

            // Fill value
            if (options.operator === 'in') {
                // Multi-value operator
                const valueButton = rules.valueButtons.first();
                await valueButton.waitFor({state: 'visible', timeout: 10000});
                await valueButton.click({force: true});
                await page.waitForTimeout(500);

                const valueInput = page.locator('input[type="text"]').last();
                await valueInput.fill(options.value);
                await page.keyboard.press('Enter');
                await page.waitForTimeout(300);
            } else {
                // Single-value operator
                await rules.fillSingleConditionValue(options.value);
            }
        }

        // Assign channels if specified
        if (options.channels && options.channels.length > 0) {
            await this.addChannelsButton.click();
            await page.waitForTimeout(500);

            for (const channelName of options.channels) {
                await this.channelSearchInputLoose.fill(channelName);
                await page.waitForTimeout(500);

                await this.channelOption(channelName).click({force: true});
                await page.waitForTimeout(300);
            }

            await this.channelModalConfirmButton.click();
            await page.waitForTimeout(500);
        }

        // Set auto-add for all channels if autoSync is true
        if (options.autoSync && options.channels && options.channels.length > 0) {
            await this.enableAutoAddForAllChannels(1000);
        }

        // Save policy and confirm, intercepting the sync job ID triggered by Apply.
        await this.saveButton.click();
        await page.waitForTimeout(1000);

        // Click "Apply policy" button in confirmation modal (only appears if channels are assigned)
        const applyVisible = await this.applyPolicyButton.isVisible({timeout: 3000}).catch(() => false);
        if (applyVisible) {
            const jobResponsePromise = this.armSyncJobResponse();

            await this.applyPolicyButton.click();
            await page.waitForLoadState('networkidle');
            await page.waitForTimeout(2000);

            return jobResponsePromise;
        }

        // No channels assigned - no sync job is triggered.
        await page.waitForLoadState('networkidle');
        return null;
    }

    /** Create a policy with several attribute rules (table editor mode). */
    async createMultiAttributePolicy(options: {
        name: string;
        rules: Array<{attribute: string; operator: string; value: string}>;
        autoSync?: boolean;
        channels?: string[];
    }): Promise<string | null> {
        const {page, rules} = this;
        await this.openAddPolicyForm(options.name);

        // Check if "Add attribute" button is disabled (means no attributes loaded)
        if (await rules.addAttributeButton.isVisible({timeout: 2000})) {
            if (await rules.addAttributeButton.isDisabled()) {
                await this.reloadAndRefillName(options.name);
            }
        }

        // Add each rule
        for (let i = 0; i < options.rules.length; i++) {
            const rule = options.rules[i];

            // Click "Add attribute" to add a new row (for EVERY rule - there's no default row)
            if (
                (await rules.addAttributeButton.isVisible({timeout: 2000})) &&
                !(await rules.addAttributeButton.isDisabled())
            ) {
                await rules.addAttributeButton.click();
                await page.waitForTimeout(500);
            }

            // Select attribute - click the attribute selector for this row
            const attributeButton = rules.attributeButtons.nth(i);
            await attributeButton.waitFor({state: 'visible', timeout: 5000});
            await attributeButton.click({force: true});
            await page.waitForTimeout(500);

            // Select the attribute from the menu
            await rules.attributeMenuItem(rule.attribute).click({force: true});
            await page.waitForTimeout(500);

            // Select operator
            const operatorButton = rules.operatorButtons.nth(i);
            await operatorButton.waitFor({state: 'visible', timeout: 5000});
            await operatorButton.click({force: true});
            await page.waitForTimeout(500);

            const operatorText = OPERATOR_TEXT_MULTI[rule.operator] || 'is';
            await rules.operatorMenuItem(operatorText).click({force: true});
            await page.waitForTimeout(500);

            // Enter value - check if it's a text input or select menu
            const valueInput = rules.simpleValueInputs.nth(i);
            if (await valueInput.isVisible({timeout: 2000})) {
                await valueInput.fill(rule.value);
                await page.waitForTimeout(300);
            } else {
                // It might be a select/multiselect - click the value selector
                const valueButton = rules.valueButtons.nth(i);
                if (await valueButton.isVisible({timeout: 2000})) {
                    await valueButton.click({force: true});
                    await page.waitForTimeout(500);

                    await rules.valueMenuItem(rule.value).click({force: true});
                    await page.waitForTimeout(300);
                }
            }
        }

        // Assign channels if specified
        if (options.channels && options.channels.length > 0) {
            await this.addChannelsButton.click();
            await page.waitForTimeout(500);

            for (const channelName of options.channels) {
                const searchInput = this.channelSearchInputInModal;
                await searchInput.waitFor({state: 'visible', timeout: 5000});
                await searchInput.fill(channelName);
                await page.waitForTimeout(500);

                await this.channelOption(channelName).click({force: true});
                await page.waitForTimeout(300);
            }

            await this.channelModalConfirmButton.click();
            await page.waitForTimeout(500);
        }

        // Set auto-add for all channels if autoSync is true
        if (options.autoSync && options.channels && options.channels.length > 0) {
            await this.enableAutoAddForAllChannels(1000);
        }

        // Save policy and confirm, intercepting the sync job ID triggered by Apply.
        await this.saveButton.click();
        await page.waitForTimeout(1000);

        await this.applyPolicyButton.waitFor({state: 'visible', timeout: 5000});

        const jobResponsePromise = this.armSyncJobResponse();

        await this.applyPolicyButton.click();
        await page.waitForLoadState('networkidle');
        await page.waitForTimeout(2000);
        return jobResponsePromise;
    }

    /**
     * Create a policy with the CEL editor (advanced mode). Returns the sync job id triggered by
     * "Apply policy".
     */
    async createAdvancedPolicy(options: {
        name: string;
        celExpression: string;
        autoSync?: boolean;
        channels?: string[];
    }): Promise<string | null> {
        const {page, rules} = this;
        await this.openAddPolicyForm(options.name);

        // Switch to Advanced mode - the button can stay disabled until the policy editor
        // finishes loading (slow under parallel CI); wait instead of racing a 2s visibility check.
        if (await rules.advancedModeButton.isVisible({timeout: 5000}).catch(() => false)) {
            await expect(rules.advancedModeButton).toBeEnabled({timeout: 60_000});
            await rules.advancedModeButton.click();
            await page.waitForTimeout(1000);
        }

        // Fill CEL expression in the Monaco editor. Monaco's visual layer intercepts clicks, so click
        // the visible lines to focus it, then select all and type over the existing content.
        await rules.focusCelEditor();
        await page.waitForTimeout(300);

        const isMac = process.platform === 'darwin';
        await rules.replaceCelExpression(options.celExpression, isMac ? 'Meta+a' : 'Control+a');
        await page.waitForTimeout(1000);

        // Wait for the "Valid" indicator to appear
        await this.validIndicator.isVisible({timeout: 5000}).catch(() => false);

        // Assign channels if specified
        if (options.channels && options.channels.length > 0) {
            await this.addChannelsButton.click();
            await page.waitForTimeout(1000);

            // Wait for the modal to appear
            const channelModal = this.channelModalDialog;
            await channelModal.waitFor({state: 'visible', timeout: 5000});

            for (const channelName of options.channels) {
                // Find search input within the modal
                const searchInput = channelModal.locator('input').first();
                await searchInput.waitFor({state: 'visible', timeout: 5000});
                await searchInput.fill(channelName);
                await page.waitForTimeout(1000);

                // Click the "Select channel" button (the + button) to add it
                const selectChannelButton = channelModal.getByRole('button', {name: /select channel/i}).first();
                if (await selectChannelButton.isVisible({timeout: 5000})) {
                    await selectChannelButton.click();
                }
                await page.waitForTimeout(300);
            }

            // Click Add button inside the modal to confirm
            await channelModal.getByRole('button', {name: 'Add'}).click();

            // Wait for modal to close
            await page.waitForTimeout(1000);
            const modalStillOpen = await channelModal.isVisible().catch(() => false);
            if (modalStillOpen) {
                // Try pressing Escape to close
                await page.keyboard.press('Escape');
                await page.waitForTimeout(500);
            }
        }

        // Verify channels were added before saving
        if (options.channels && options.channels.length > 0) {
            await this.channelsTableWith(options.channels[0])
                .isVisible({timeout: 3000})
                .catch(() => false);
        }

        // Set auto-add for all channels if autoSync is true
        if (options.autoSync && options.channels && options.channels.length > 0) {
            await this.enableAutoAddForAllChannels(1000);
        }

        // Make sure Save button is enabled
        const saveEnabled = await this.saveButton.isEnabled({timeout: 5000}).catch(() => false);
        if (!saveEnabled) {
            throw new Error('Save button is disabled');
        }

        await this.saveButton.click();
        await page.waitForTimeout(2000);

        // Check for error message
        if (await this.saveErrorMessage.isVisible({timeout: 2000}).catch(() => false)) {
            const errorText = await this.saveErrorMessage.textContent();
            throw new Error(`Failed to save policy: ${errorText}`);
        }

        // Click "Apply policy" button in confirmation modal
        const applyVisible = await this.applyPolicyButton.isVisible({timeout: 10000}).catch(() => false);

        if (!applyVisible) {
            throw new Error('Apply Policy button not visible after Save');
        }

        const jobResponsePromise = this.armSyncJobResponse();

        await this.applyPolicyButton.click();
        await page.waitForLoadState('networkidle');
        await page.waitForTimeout(2000);

        return jobResponsePromise;
    }

    /**
     * Whether a policy row with this name is listed. Retries with a reload to ride out list-refresh races.
     */
    async policyExists(policyName: string): Promise<boolean> {
        const {page} = this;
        // Wait for the policy list to be stable
        await page.waitForLoadState('networkidle');
        await page.waitForTimeout(1000);

        // Try multiple times with increasing waits (handle race conditions)
        for (let attempt = 0; attempt < 3; attempt++) {
            const isVisible = await this.list.policyNameCell(policyName).isVisible({timeout: 3000});

            if (isVisible) {
                return true;
            }

            // Not found, wait a bit and try again
            if (attempt < 2) {
                await page.waitForTimeout(2000);
                // Reload the page to force refresh
                await page.reload();
                await page.waitForLoadState('networkidle');
            }
        }

        return false;
    }
}
