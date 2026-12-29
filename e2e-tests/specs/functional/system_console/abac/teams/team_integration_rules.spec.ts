// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    createPrivateTeam,
    enableTeamMembershipABACConfig,
    ensureDepartmentAttribute,
    getTeamAutoAddMode,
} from '../../../channels/team_settings/helpers';

import {
    createTeamMembershipParentPolicy,
    enableTeamMembershipPolicies,
    findPolicyRow,
    openTeamConfig,
    setToggle,
} from './helpers';
import {registerTeamIntegrationCleanup} from './team_integration_cleanup';

/**
 * ABAC — Team Membership (per-team System Console page)
 *
 * Covers the System Console > User Management > Teams > [Team] "Team Management"
 * surface added for team membership policies: the attribute-based access toggle,
 * linking/removing a parent policy, the group-sync mutual-exclusivity affordance,
 * the empty state, and the policy-list "Applies to" team count.
 *
 * Enforcement and sync (removal/auto-add) are exercised by the join/sync specs;
 * these tests assert the console management UI and the resulting server state
 * (team.policy_enforced) only.
 */
test.describe('ABAC - Team Membership console (rules and sync)', {tag: ['@abac', '@team_membership']}, () => {
    const cleanup = registerTeamIntegrationCleanup();

    /**
     * @objective The per-row Remove action opens a disconnect confirmation with the
     * policy name and non-destructive-cancel behavior; only confirming stages removal.
     */
    test('disconnecting a policy requires confirming a named dialog', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const policyName = `Disconnect Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT13 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT13;

        const policyPanel = page.locator('#team_access_control_with_policy');
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toBeVisible({timeout: 15000});

        // # Open the disconnect confirmation
        await page.getByLabel('Remove policy').click();
        const disconnectModal = page.locator('.ConfirmModal').filter({hasText: 'Remove this team from policy'});
        await expect(disconnectModal).toBeVisible({timeout: 5000});

        // * Dialog names the policy and explains members are retained
        await expect(disconnectModal.getByText(policyName)).toBeVisible();
        await expect(disconnectModal.getByText(/Existing members are retained/i)).toBeVisible();

        // # Cancel is non-destructive — the policy stays linked
        await disconnectModal.getByRole('button', {name: 'Cancel'}).click();
        await expect(disconnectModal).not.toBeVisible();
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toBeVisible();

        // # Confirming removes it from the list (staged until save)
        await page.getByLabel('Remove policy').click();
        await expect(disconnectModal).toBeVisible({timeout: 5000});
        await disconnectModal.getByRole('button', {name: 'Remove policy'}).click();
        await expect(disconnectModal).not.toBeVisible({timeout: 5000});
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toHaveCount(0);
    });

    /**
     * @objective The custom-rules table editor supports the full row mechanics: picking a
     * multi-value operator, entering multiple values as chips, adding a second row, and
     * deleting rows down to the empty blank state.
     *
     * Exercises editor interactions the existing single-value helper doesn't cover.
     */
    test('custom rules editor handles operator, multi-value, and row deletion', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient} = await pw.getAdminClient();
        if (!adminUser) {
            throw new Error('Admin user not found');
        }
        const suffix = pw.random.id();
        cleanup.client = adminClient;
        await enableTeamMembershipABACConfig(adminClient);
        await enableTeamMembershipPolicies(adminClient);
        await ensureDepartmentAttribute(adminClient);

        const team = await createPrivateTeam(adminClient, suffix);
        cleanup.teamIds.push(team.id);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT14 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT14;

        await setToggle(page, true);
        const rulesPanel = page.locator('#team_level_access_rules');
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        const addAttribute = async () => {
            await rulesPanel.getByRole('button', {name: /Add attribute/}).click();
            const attrMenu = page.locator('[id^="attribute-selector-menu"]');
            await attrMenu.waitFor({state: 'visible', timeout: 5000});
            await attrMenu.locator('li').filter({hasText: 'Department'}).first().click();
        };

        // # Add the first rule row (Department, default operator)
        await addAttribute();
        await expect(rulesPanel.locator('.table-editor__row')).toHaveCount(1);

        const row1 = rulesPanel.locator('.table-editor__row').first();

        // # Switch the operator to a multi-value operator ("in")
        await row1.locator('[data-testid="operatorSelectorMenuButton"]').click();
        await page.getByRole('menuitemradio', {name: 'in', exact: true}).click();

        // # Enter multiple values — each Enter creates a chip
        await row1.locator('[data-testid="valueSelectorMenuButton"]').click();
        const valueFilter = page.locator('#filter_values');
        await valueFilter.fill('Engineering');
        await valueFilter.press('Enter');
        await valueFilter.fill('Marketing');
        await valueFilter.press('Enter');

        // Close the value menu (click-away) so its overlay doesn't intercept later clicks.
        // Escape is swallowed by the filter input, so click a neutral spot instead.
        await page.mouse.click(5, 5);
        await expect(page.locator('#value-selector-menu')).toBeHidden({timeout: 5000});

        // * Two chips are present on the row
        await expect(row1.locator('.select__multi-value')).toHaveCount(2);
        await expect(row1.locator('.select__multi-value__label').filter({hasText: 'Engineering'})).toBeVisible();
        await expect(row1.locator('.select__multi-value__label').filter({hasText: 'Marketing'})).toBeVisible();

        // # Add a second rule row
        await addAttribute();
        await expect(rulesPanel.locator('.table-editor__row')).toHaveCount(2);

        // # Delete the first row
        await rulesPanel.locator('.table-editor__row-remove').first().click();
        await expect(rulesPanel.locator('.table-editor__row')).toHaveCount(1);

        // # Delete the remaining row — the editor returns to the blank state
        await rulesPanel.locator('.table-editor__row-remove').first().click();
        await expect(rulesPanel.locator('.table-editor__row')).toHaveCount(0);
        await expect(rulesPanel.locator('.table-editor__blank-state')).toBeVisible();
    });

    /**
     * @objective Linking a parent policy from the per-team page enqueues a team sync
     * job on save even with auto-add OFF — membership changes must apply on save, not
     * wait for the hourly scheduler. On a strict team the reconcile removes
     * non-qualifying members; the job must be created regardless of auto-add.
     *
     * Regression guard for the auto-add-only trigger: the console previously kicked a
     * sync only when custom rules existed or auto-add was on, so a linked-parent-only
     * strict team deferred removals to the periodic scheduler.
     */
    test('linking a parent policy triggers a sync job on save with auto-add off', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        // initSetup makes a strict team (type O, allow_open_invite false). Link a
        // parent policy that admits everyone so no member is actually removed — the
        // assertion is purely that a sync job is enqueued on save.
        const policyName = `Immediate Sync Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT15 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT15;

        const testStartTime = Date.now();

        // # Enable the toggle and link the parent policy — leave auto-add OFF.
        await setToggle(page, true);
        await page.locator('[data-testid="link-to-a-policy"]').click();
        const modal = page.locator('[role="dialog"]').filter({hasText: 'Select a Membership Policy'});
        await modal.waitFor({state: 'visible', timeout: 5000});
        const policyRow = await findPolicyRow(modal, policyName);
        await policyRow.click();

        const policyPanel = page.locator('#team_access_control_with_policy');
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toBeVisible({timeout: 5000});

        // # Save and confirm the apply dialog.
        await page.getByRole('button', {name: 'Save'}).click();
        const applyBtn = page.getByRole('button', {name: 'Apply'});
        await expect(applyBtn).toBeVisible({timeout: 5000});
        await applyBtn.click();
        await page.waitForLoadState('networkidle');

        // * A team sync job was enqueued for this team even though auto-add is off.
        await expect
            .poll(
                async () => {
                    const jobs: any[] = await adminClient.getJobsByType('access_control_team_sync');
                    return jobs.some((j: any) => j.data?.policy_id === team.id && j.create_at >= testStartTime);
                },
                {
                    timeout: 15000,
                    intervals: [500, 1000, 2000, 3000],
                    message: 'linking a parent policy should enqueue a team sync job on save',
                },
            )
            .toBe(true);
    });

    /**
     * @objective Sync status footer appears inside the Team-specific membership rules panel
     * for a team that already has a persisted membership policy, showing "Never synced."
     * and a "Sync now" link for a team that has not yet been synced.
     */
    test('sync footer appears for a team with a persisted membership policy', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        // # A team already governed by a saved policy (persisted server-side).
        const policyName = `Sync Footer Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT16 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT16;

        // * Team-specific membership rules panel is shown
        const rulesPanel = page.locator('#team_level_access_rules');
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        // * Sync footer is rendered inside the panel once the job-status fetch resolves
        const syncFooter = rulesPanel.locator('.SyncStatusFooter');
        await expect(syncFooter).toBeVisible({timeout: 10000});

        // * "Never synced." text is shown — no sync has run for this brand-new team
        await expect(syncFooter.locator('.SyncStatusFooter__text')).toContainText(/Never synced/i);

        // * "Sync now" link is present
        await expect(syncFooter.locator('.SyncStatusFooter__link')).toBeVisible();
    });

    /**
     * @objective The sync footer stays hidden until a membership policy is persisted:
     * enabling enforcement and staging a policy link (before the first Save) exposes
     * nothing to sync, so "Sync now" must not be offered.
     */
    test('sync footer is hidden before the first policy is saved', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const policyName = `Unsaved Footer Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT23 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT23;

        // # Enable enforcement and stage a policy link, but do NOT save.
        await setToggle(page, true);
        const rulesPanel = page.locator('#team_level_access_rules');
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        await page.locator('[data-testid="link-to-a-policy"]').click();
        const modal = page.locator('[role="dialog"]').filter({hasText: 'Select a Membership Policy'});
        await modal.waitFor({state: 'visible', timeout: 5000});
        const policyRow = await findPolicyRow(modal, policyName);
        await policyRow.click();

        const policyPanel = page.locator('#team_access_control_with_policy');
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toBeVisible({timeout: 5000});

        // * No persisted policy yet, so the sync footer (and its "Sync now") is withheld.
        await expect(rulesPanel.locator('.SyncStatusFooter')).toHaveCount(0);
    });

    /**
     * @objective Clicking "Sync now" in the Team-specific membership rules panel of the
     * Team Details admin page enqueues an access_control_team_sync job scoped
     * to the team.
     */
    test('clicking "Sync now" in Team Details Team-specific membership rules panel enqueues a team sync job', async ({
        pw,
    }) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        // # A team already governed by a saved policy so the sync footer is offered.
        const policyName = `Sync Now Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT17 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT17;

        const rulesPanel = page.locator('#team_level_access_rules');
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        const syncFooter = rulesPanel.locator('.SyncStatusFooter');
        await expect(syncFooter).toBeVisible({timeout: 10000});
        await expect(syncFooter.locator('.SyncStatusFooter__link')).toBeVisible();

        const testStartTime = Date.now();

        // # Click "Sync now" inside the Team-specific membership rules panel
        await syncFooter.locator('.SyncStatusFooter__link').click();

        // * A new team sync job scoped to this team is enqueued
        await expect
            .poll(
                async () => {
                    const jobs: any[] = await adminClient.getJobsByType('access_control_team_sync');
                    return jobs.some((j: any) => j.data?.policy_id === team.id && j.create_at >= testStartTime);
                },
                {
                    timeout: 15000,
                    intervals: [500, 1000, 2000, 3000],
                    message: 'clicking Sync now in Team Details should enqueue a team sync job for this team',
                },
            )
            .toBe(true);
    });

    /**
     * @objective The System Console Teams list distinguishes a policy-governed team from a
     * plain invite-only team: its Management column reads "Attribute Based", not "Invite Only".
     */
    test('Teams list shows an Attribute Based indicator for a policy-governed team', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient} = await pw.getAdminClient();
        if (!adminUser) {
            throw new Error('Admin user not found');
        }
        const suffix = pw.random.id();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        // # A private team governed by a membership policy
        const team = await createPrivateTeam(adminClient, suffix);
        cleanup.teamIds.push(team.id);
        const policyName = `Indicator Policy ${suffix}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;

        await page.goto('/admin_console/user_management/teams');
        await page.waitForLoadState('networkidle');

        // Wait on the debounced server-side search rather than a fixed sleep.
        const searchDone = page
            .waitForResponse((resp) => resp.url().includes('/teams/search'), {timeout: 15000})
            .catch(() => {});
        const search = page.locator('input[placeholder*="Search" i]').first();
        await search.fill(team.display_name);
        await searchDone;

        // * The governed team's Management cell reads "Attribute Based", not "Invite Only"
        const management = page.locator(`[data-testid="${team.name}Management"]`);
        await expect(management).toBeVisible({timeout: 10000});
        await expect(management).toHaveText('Attribute Based');
    });

    /**
     * @objective Opening a linked policy in the editor from the team page and navigating
     * back does not raise a spurious "Discard Changes?" prompt for the team page's leftover
     * unsaved state — the editor clears the stale navigation-block flag on entry.
     */
    test('opening a policy in the editor does not carry over a false discard prompt', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const policyName = `Editor Nav Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT19 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT19;

        const policyPanel = page.locator('#team_access_control_with_policy');
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toBeVisible({timeout: 15000});

        // # Stage a team-page edit so the navigation-block flag is set, then open the
        // # linked policy in the editor (a plain link that never resets that flag).
        // The auto-add checkbox is reachable because the team is governed by a parent policy.
        await page.locator('[data-testid="team-auto-add-members-checkbox"]').check();
        await policyPanel.getByLabel('Go to the policy').click();

        // * The policy editor loads
        await expect(page).toHaveURL(/membership_policies\/edit_policy\//, {timeout: 15000});
        await expect(page.getByText('Edit Membership Policy')).toBeVisible({timeout: 10000});

        // # Navigate back via the editor's back arrow
        await page.locator('.fa.fa-angle-left.back').click();

        // * No spurious discard prompt, and we land on the Membership Policies list
        await expect(page.getByText('Discard Changes?')).toHaveCount(0);
        await expect(page).toHaveURL(/membership_policies$/, {timeout: 10000});
    });

    /**
     * @objective The Membership policies table exposes only Policy Name and Actions —
     * auto-add is a single team-level flag owned by the rules section, not a per-policy
     * column, so the table carries no auto-add checkbox. The rules section is titled
     * "Team-specific membership rules".
     */
    test('membership policies table has no auto-add column and the rules section is renamed', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const policyName = `Table Layout Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT21 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT21;

        const policyPanel = page.locator('#team_access_control_with_policy');
        await expect(policyPanel.locator('.policy-name').filter({hasText: policyName})).toBeVisible({timeout: 15000});

        // * The header row has Policy Name and Actions, but no Auto-add column
        const header = policyPanel.locator('.team-policy-list__header');
        await expect(header.getByText('Policy Name')).toBeVisible();
        await expect(header.getByText('Actions')).toBeVisible();
        await expect(header.getByText('Auto-add', {exact: true})).toHaveCount(0);

        // * No per-policy auto-add checkbox lives in the policy list rows
        await expect(policyPanel.locator('.team-policy-list input[type="checkbox"]')).toHaveCount(0);

        // * The rules section carries the renamed title
        await expect(page.locator('#team_level_access_rules').getByText('Team-specific membership rules')).toBeVisible({
            timeout: 10000,
        });
    });

    /**
     * @objective A team governed only by an imported parent policy (no custom rule) can
     * still toggle auto-add — the rules-section checkbox is enabled even with an empty
     * custom expression — and toggling it persists the auto-add mode on the team child
     * policy's membership rule.
     */
    test('auto-add is interactive for a parent-only team and persists on save', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        // # A parent-governed team with no custom rule (assigned inactive by default).
        const policyName = `Parent Only Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        const policyFetchDoneT22 = page
            .waitForResponse((resp) => resp.url().includes(`/teams/${team.id}/access_control/policy`), {timeout: 20000})
            .catch(() => {});
        await openTeamConfig(page, team.display_name);
        await policyFetchDoneT22;

        const rulesPanel = page.locator('#team_level_access_rules');
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        const autoAddCheckbox = page.locator('[data-testid="team-auto-add-members-checkbox"]');

        // * Enabled purely because a parent policy governs the team (no custom expression),
        // * and off to start.
        await expect(autoAddCheckbox).toBeEnabled({timeout: 5000});
        await expect(autoAddCheckbox).not.toBeChecked();

        // # Turn auto-add on and save. Enabling auto-add backfills matching non-members,
        // # so the save raises the confirmation previewing the impact (UX spec §4.4).
        await autoAddCheckbox.click();
        await expect(autoAddCheckbox).toBeChecked();
        await page.getByRole('button', {name: 'Save'}).click();
        const confirmModal = page.locator('.ConfirmModal').filter({hasText: 'Apply membership policy'});
        await expect(confirmModal).toBeVisible({timeout: 15000});
        await confirmModal.getByRole('button', {name: 'Apply'}).click();
        await expect(confirmModal).not.toBeVisible({timeout: 10000});

        // * The team child policy's membership rule now carries the auto-add mode
        await expect
            .poll(async () => getTeamAutoAddMode(adminClient, team.id), {
                timeout: 15000,
                intervals: [500, 1000, 2000, 2000],
                message: 'team child policy auto-add mode should persist after enabling auto-add',
            })
            .toBe('always');
    });
});
