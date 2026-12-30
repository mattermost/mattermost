// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import JobTable from './job_table';

const TWO_MINUTES = 2 * 60 * 1000;

export type RetentionDuration = 'days' | 'years' | 'forever';

/**
 * System Console -> Compliance -> Data Retention Policies: the policies overview, the custom policy form
 * and the global policy editor.
 */
export default class DataRetention {
    readonly container: Locator;

    readonly header: Locator;
    readonly jobTable: JobTable;
    readonly runDeletionJobButton: Locator;

    // Overview tables
    readonly customPolicyTable: Locator;
    readonly customPolicyTableEmpty: Locator;
    readonly customPolicyFirstCell: Locator;
    readonly globalPolicyTable: Locator;
    readonly globalMessageRetentionValue: Locator;

    // Custom policy form
    readonly addPolicyButton: Locator;
    readonly policyNameInput: Locator;
    readonly addTeamsButton: Locator;
    readonly addChannelsButton: Locator;
    readonly teamSearchInput: Locator;
    readonly channelSearchInput: Locator;
    readonly saveButton: Locator;
    readonly policyTeamsList: Locator;
    readonly policyChannelsList: Locator;
    readonly policyTeamsSearchInput: Locator;
    readonly policyChannelsSearchInput: Locator;
    readonly firstGridCell: Locator;

    private readonly selectorModal: Locator;
    private readonly teamBlocks: Locator;
    private readonly channelBlocks: Locator;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.header = container.locator('.DataRetentionSettings .admin-console__header');
        this.jobTable = new JobTable(container);
        this.runDeletionJobButton = container.getByRole('button', {name: 'Run Deletion Job Now'});

        this.customPolicyTable = container.locator('#custom_policy_table .DataGrid');
        this.customPolicyTableEmpty = container.locator('#custom_policy_table .DataGrid .DataGrid_empty').first();
        this.customPolicyFirstCell = container
            .locator('#custom_policy_table .DataGrid .DataGrid_rows .DataGrid_cell')
            .first();
        this.globalPolicyTable = container.locator('#global_policy_table .DataGrid');
        this.globalMessageRetentionValue = container.getByTestId('global_message_retention_cell').locator('span');

        this.addPolicyButton = container.getByRole('button', {name: 'Add policy'});
        this.policyNameInput = container.getByRole('textbox', {name: 'Policy name'});
        this.addTeamsButton = container.getByRole('button', {name: 'Add teams'});
        this.addChannelsButton = container.getByRole('button', {name: 'Add channels'});
        this.teamSearchInput = page.getByRole('combobox', {name: 'Search and add teams'});
        this.channelSearchInput = page.getByRole('combobox', {name: 'Search and add channels'});
        this.saveButton = container.getByRole('button', {name: 'Save'});
        this.policyTeamsList = container.locator('.PolicyTeamsList .DataGrid');
        this.policyChannelsList = container.locator('.PolicyChannelsList .DataGrid');
        this.policyTeamsSearchInput = this.policyTeamsList.getByRole('textbox');
        this.policyChannelsSearchInput = this.policyChannelsList.getByRole('textbox');
        this.firstGridCell = container.locator('.DataGrid_row .DataGrid_cell').first();

        this.selectorModal = page.getByRole('dialog');
        this.teamBlocks = page.locator('.team-info-block');
        this.channelBlocks = page.locator('.channel-info-block');
    }

    async goto() {
        await this.container.page().goto('/admin_console/compliance/data_retention_settings');
        await expect(this.header).toContainText('Data Retention Policies', {timeout: TWO_MINUTES});
    }

    /** The range label of a data grid (e.g. '1 - 3 of 3'). */
    rangeLabel(range: string): Locator {
        return this.container.getByText(range);
    }

    /** The range label of the policy's teams list (e.g. '1 - 3 of 3'). */
    teamsRangeLabel(range: string): Locator {
        return this.policyTeamsList.getByText(range);
    }

    /** The range label of the policy's channels list (e.g. '1 - 3 of 3'). */
    channelsRangeLabel(range: string): Locator {
        return this.policyChannelsList.getByText(range);
    }

    // Custom policy table rows

    customPolicyDescription(policyId: string): Locator {
        return this.container.locator(`#customDescription-${policyId}`);
    }

    customPolicyDuration(policyId: string): Locator {
        return this.container.locator(`#customDuration-${policyId}`);
    }

    customPolicyAppliedTo(policyId: string): Locator {
        return this.container.locator(`#customAppliedTo-${policyId}`);
    }

    /** The name cell of a team in the policy's teams list. */
    teamNameCell(teamId: string): Locator {
        return this.policyTeamsList.locator(`#team-name-${teamId}`);
    }

    /** The name cell of a channel in the policy's channels list. */
    channelNameCell(channelId: string): Locator {
        return this.policyChannelsList.locator(`#channel-name-${channelId}`);
    }

    /** The Remove links of the policy's teams list. */
    get removeTeamLinks(): Locator {
        return this.policyTeamsList.getByRole('link', {name: 'Remove'});
    }

    /** The Remove links of the policy's channels list. */
    get removeChannelLinks(): Locator {
        return this.policyChannelsList.getByRole('link', {name: 'Remove'});
    }

    /** Reveals the hover-only row menu of a custom policy and opens it. */
    async openCustomPolicyRowMenu(policyId: string) {
        await this.container.locator(`#customWrapper-${policyId}`).hover();
        await this.container.locator(`#custom-retention-policy-menu-${policyId}`).click();
    }

    async clickDeleteCustomPolicyRow(policyId: string) {
        await this.openCustomPolicyRowMenu(policyId);
        await this.container.page().getByRole('menuitem', {name: 'Delete'}).click();
    }

    async clickEditCustomPolicyRow(policyId: string) {
        await this.openCustomPolicyRowMenu(policyId);
        await this.container.page().getByRole('menuitem', {name: /edit/i}).click();
        await expect(this.header).toContainText('Custom Retention Policy', {timeout: TWO_MINUTES});
    }

    // Custom policy form

    async clickCreatePolicy() {
        await this.addPolicyButton.click();
        await expect(this.header).toContainText('Custom Retention Policy', {timeout: TWO_MINUTES});
    }

    async fillOutCustomPolicyFields(name: string, durationOption: RetentionDuration, durationText = '') {
        await this.policyNameInput.fill(name);
        await this.container.locator('.CustomPolicy__fields #DropdownInput_message_retention').click();
        await this.container
            .page()
            .locator(`.message_retention__menu .message_retention__option span.option_${durationOption}`)
            .click();
        if (durationText) {
            await this.container.locator('.CustomPolicy__fields input#message_retention_input').fill(durationText);
        }
    }

    private async submitSelectorModal() {
        await this.selectorModal.getByRole('button', {name: 'Add', exact: true}).click();
    }

    /** Selects named teams in the "Add teams" modal. */
    async addTeams(teamNames: string[]) {
        await this.addTeamsButton.click();
        for (const teamName of teamNames) {
            await this.teamSearchInput.fill(teamName);
            await this.teamBlocks.filter({hasText: teamName}).first().click();
        }
        await this.submitSelectorModal();
    }

    /** Selects named channels in the "Add channels" modal. */
    async addChannels(channelNames: string[]) {
        await this.addChannelsButton.click();
        for (const channelName of channelNames) {
            await this.channelSearchInput.fill(channelName);
            await this.channelBlocks.filter({hasText: channelName}).first().click();
        }
        await this.submitSelectorModal();
    }

    private async addFirstOptions(openButton: Locator, blocks: Locator, count: number) {
        await openButton.click();
        for (let i = 0; i < count; i++) {
            // The picked entry leaves the list, so the first entry changes after every pick
            const picked = await blocks.first().innerText();
            await blocks.first().click();
            if (i < count - 1) {
                await expect(blocks.first()).not.toHaveText(picked);
            }
        }
        await this.submitSelectorModal();
    }

    async addRandomTeams(numberOfTeams = 1) {
        await this.addFirstOptions(this.addTeamsButton, this.teamBlocks, numberOfTeams);
    }

    async addRandomChannels(numberOfChannels = 1) {
        await this.addFirstOptions(this.addChannelsButton, this.channelBlocks, numberOfChannels);
    }

    /** Saves the custom policy and waits for the editor to close, so the policy list is showing again. */
    async saveCustomPolicy() {
        await this.saveButton.click();
        await expect(this.saveButton).toBeHidden({timeout: TWO_MINUTES});
    }

    /** Starts listening for the create-policy request; await the returned promise after clicking Save. */
    waitForCreatePolicy() {
        return this.container
            .page()
            .waitForResponse(
                (response) =>
                    response.request().method() === 'POST' &&
                    new URL(response.url()).pathname.endsWith('/api/v4/data_retention/policies'),
            );
    }

    // Global policy

    async gotoGlobalPolicy() {
        await this.container.locator('#global_policy_table .DataGrid_row').first().hover();
        await this.container.locator('#global-retention-policy-menu').click();
        await this.container.page().getByRole('menuitem', {name: /edit/i}).click();
        await expect(this.container.page()).toHaveURL(/data_retention_settings\/global_policy/, {
            timeout: TWO_MINUTES,
        });
        await expect(this.header).toContainText('Global Retention Policy');
    }

    /**
     * Sets the global policy's message retention to the number of days and saves it.
     * @param messageDeletionEnabled - whether a message retention is already set; then "Keep forever" is picked
     * first so the Days option is re-picked
     */
    async editGlobalPolicyMessageRetention(days: string, messageDeletionEnabled: boolean) {
        const dropDown = this.container.locator(
            '.DataRetentionSettings #global_direct_message_dropdown #DropdownInput_channel_message_retention',
        );
        const options = this.container
            .page()
            .locator('.channel_message_retention_dropdown__menu .channel_message_retention_dropdown__option');
        if (messageDeletionEnabled) {
            await dropDown.click();
            await options.locator('span.option_forever').click();
        }
        await dropDown.click();
        await options.locator('span.option_days').click();
        await this.container
            .locator('.DataRetentionSettings #global_direct_message_dropdown input#channel_message_retention_input')
            .fill(days);
        await this.saveButton.click();
    }
}
