// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, newTestPassword, test} from '@mattermost/playwright-lib';

import {
    addAttributeRule,
    createPrivateTeam,
    enableTeamMembershipABACConfig,
    ensureDepartmentAttribute,
    setUserAttribute,
    waitForAttributeViewToInclude,
} from '../../../channels/team_settings/helpers';

import {createTeamMembershipParentPolicy, enableTeamMembershipPolicies} from './helpers';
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
test.describe('ABAC - Team Membership console', {tag: ['@abac', '@team_membership']}, () => {
    const cleanup = registerTeamIntegrationCleanup();

    /**
     * Assign a membership policy to a team from the per-team page, verify the team
     * becomes policy-enforced, then remove it and verify enforcement is cleared.
     *
     * @objective The toggle + "Link to a policy" flow persists an assignment, and the
     * trash + disable-toggle flow unassigns it — both reflected in team.policy_enforced.
     */
    test('assigns and removes a membership policy from the per-team page', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const policyName = `Team Console Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamMembershipPolicy: teamPage} = systemConsolePage;

        // --- Assign ---------------------------------------------------------
        // Set up before the navigation so the componentDidMount-fired
        // fetchAccessControlPolicies response is captured. For a fresh team the
        // server returns {policy: null, enforced: false}, which calls
        // setState({policyEnforced: false}). If that response arrives AFTER
        // setToggle it resets policyEnforced to false, hiding 'Link to a policy'.
        const policyFetchDone = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDone; // ensure the fetch has settled before toggling on
        await teamPage.setEnforceToggle(true);

        await teamPage.linkPolicy(policyName);

        // The linked policy is listed before saving (scoped to the panel to avoid
        // matching the still-mounted modal's own .policy-name rows).
        await expect(teamPage.linkedPolicy(policyName)).toBeVisible({timeout: 5000});

        // Assigning a new policy triggers a confirmation dialog ("Apply membership policy").
        // Confirm it so handleSubmit actually runs and the assignment is persisted.
        await teamPage.saveAndApply();

        await expect
            .poll(async () => (await adminClient.getTeam(team.id)).policy_enforced, {
                timeout: 15000,
                intervals: [500, 1000, 2000, 2000],
                message: 'team should become policy-enforced after assigning a policy',
            })
            .toBe(true);

        // --- Remove ---------------------------------------------------------
        // Set up the policy fetch waiter BEFORE navigating so we don't miss the
        // response that fires on componentDidMount — same pattern as the assign phase.
        const policyFetchDoneRemove = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneRemove;

        // Re-opened page hydrates the assigned policy from the server.
        await expect(teamPage.linkedPolicy(policyName)).toBeVisible({timeout: 15000});

        // Removing now requires confirming the disconnect dialog before it is staged.
        await teamPage.removeLinkedPolicy();

        // Removing the last policy auto-disables enforcement: Save goes straight through
        // with no "Apply membership policy" modal and no manual toggle-off.
        await teamPage.saveButton.click();
        await expect(teamPage.applyDialog.container).toHaveCount(0);
        await teamPage.waitForNetworkIdle();

        await expect
            .poll(async () => (await adminClient.getTeam(team.id)).policy_enforced, {
                timeout: 15000,
                intervals: [500, 1000, 2000, 2000],
                message: 'team should no longer be policy-enforced after removing the policy',
            })
            .toBe(false);
    });

    /**
     * @objective Removing a linked policy from a team that also has a custom rule saves
     * cleanly: enforcement stays on (the rule still governs) and no affected-count "Apply
     * membership policy" modal appears. Removal is not new criteria — regression for the
     * modal firing on an unedited, pre-existing custom rule.
     *
     * The webapp unit test mocks the rules editor, so it can't exercise the real
     * hasChanges signal that caused the bug; this drives the real editor end to end.
     */
    test('removing a policy while a custom rule remains saves without the apply modal', async ({pw}) => {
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

        const policyName = `Eng Policy ${suffix}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page, teamMembershipPolicy: teamPage} = systemConsolePage;

        // # Link the policy and add a custom rule, then persist both in one save
        const policyFetchDone = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDone;
        await teamPage.setEnforceToggle(true);

        await teamPage.linkPolicy(policyName);

        const rulesPanel = teamPage.rulesPanel;
        await expect(rulesPanel).toBeVisible({timeout: 10000});
        await addAttributeRule(rulesPanel, page, 'Engineering');

        await teamPage.saveAndConfirmApplyDialog();
        await teamPage.waitForNetworkIdle();

        // # Re-open and remove the policy; the custom rule stays
        const policyFetchDoneRemove = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneRemove;

        await expect(teamPage.linkedPolicy(policyName)).toBeVisible({timeout: 15000});

        await teamPage.removeLinkedPolicy();

        // * Custom rule still governs, so enforcement stays on
        await expect(teamPage.enforceToggle).toBeChecked();

        // * Save goes straight through: removal is not new criteria, so no apply modal
        await teamPage.saveButton.click();
        await expect(teamPage.applyDialog.container).toHaveCount(0);
        await teamPage.waitForNetworkIdle();

        // * Team stays policy-enforced: the custom rule survives the policy removal
        await expect
            .poll(async () => (await adminClient.getTeam(team.id)).policy_enforced, {
                timeout: 15000,
                intervals: [500, 1000, 2000, 2000],
                message: 'team should remain policy-enforced: a custom rule still governs after policy removal',
            })
            .toBe(true);
    });

    /**
     * @objective A group-synced team cannot use a membership policy: the ABAC toggle is
     * disabled with an explanatory notice, and becomes usable once group sync is off.
     */
    test('disables the membership-policy toggle with a notice for group-synced teams', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        // Mock group sync without LDAP by constraining the team directly.
        await adminClient.patchTeam({id: team.id, group_constrained: true} as any);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamMembershipPolicy: teamPage} = systemConsolePage;

        await teamPage.openTeamConfig(team.display_name);

        await teamPage.enforceToggle.waitFor({state: 'visible', timeout: 10000});
        await expect(teamPage.enforceToggle).toBeDisabled();
        await expect(teamPage.groupSyncedNotice).toBeVisible();

        // Turning group sync off unlocks the toggle.
        await adminClient.patchTeam({id: team.id, group_constrained: false} as any);
        await teamPage.reload();

        await teamPage.enforceToggle.waitFor({state: 'visible', timeout: 10000});
        await expect(teamPage.enforceToggle).toBeEnabled();
    });

    /**
     * @objective Enabling attribute-based access shows the empty state and the link
     * affordance. Saving with nothing defined (no linked policy, no custom rule) turns
     * ABAC back off cleanly rather than erroring — the team is never left enforced-but-empty.
     */
    test('enabling the toggle with nothing defined saves cleanly and leaves ABAC off', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamMembershipPolicy: teamPage} = systemConsolePage;

        const policyFetchDoneT5 = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneT5;
        await teamPage.setEnforceToggle(true);

        // Empty state + the link affordance are shown.
        await expect(teamPage.noPolicyAssignedMessage).toBeVisible({timeout: 5000});
        await expect(teamPage.linkToPolicyButton).toBeVisible();

        // Saving with nothing defined disables ABAC instead of blocking with an error.
        await teamPage.saveButton.click();
        await expect(teamPage.mustSelectPolicyError).toHaveCount(0);

        // Enforcement stays off on the server.
        await expect
            .poll(async () => (await adminClient.getTeam(team.id)).policy_enforced, {
                timeout: 15000,
                intervals: [500, 1000, 2000, 2000],
                message: 'team should remain not policy-enforced after saving an empty ABAC config',
            })
            .toBeFalsy();
    });

    /**
     * @objective The Membership Policies list "Applies to" column reflects assigned teams,
     * proving the channel/team count split (props.team_count) renders.
     */
    test('policy list shows the team count after assignment', async ({pw}) => {
        test.setTimeout(120000);
        await pw.skipIfNoLicense();

        const {adminUser, adminClient, team} = await pw.initSetup();
        cleanup.client = adminClient;
        await enableTeamMembershipPolicies(adminClient);

        const policyName = `Team Count Policy ${pw.random.id()}`;
        const policy = await createTeamMembershipParentPolicy(adminClient, policyName, 'true');
        cleanup.policyIds.push(policy.id);
        await adminClient.assignTeamsToAccessControlPolicy(policy.id, [team.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        await systemConsolePage.membershipPolicies.goto();

        // Filter to our policy so the assertion is stable under parallel runs.
        const policyRow = await systemConsolePage.membershipPolicies.findPolicyRow(policyName);
        await expect(policyRow).toContainText('1 team');
    });

    /**
     * @objective Custom-rules editor in the per-team page persists the rule and shows
     * the affected-count confirmation modal before applying.
     */
    test('custom access rules save shows the affected-count confirmation and persists', async ({pw}) => {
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

        // # Private team with one matching (Engineering) and one non-matching (Marketing) member
        // # so the confirm modal shows a non-zero count instead of the empty-team warning
        const team = await createPrivateTeam(adminClient, suffix);
        cleanup.teamIds.push(team.id);
        const matchUser = await adminClient.createUser(
            {
                email: `match${suffix}@sample.mattermost.com`,
                username: `match${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        cleanup.userIds.push(matchUser.id);
        await adminClient.addToTeam(team.id, matchUser.id);
        await setUserAttribute(adminClient, matchUser.id, 'Department', 'Engineering');

        const nonMatchUser = await adminClient.createUser(
            {
                email: `nomatch${suffix}@sample.mattermost.com`,
                username: `nomatch${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        cleanup.userIds.push(nonMatchUser.id);
        await adminClient.addToTeam(team.id, nonMatchUser.id);
        await setUserAttribute(adminClient, nonMatchUser.id, 'Department', 'Marketing');
        await waitForAttributeViewToInclude(adminClient, 'user.attributes.Department == "Engineering"', [matchUser.id]);
        await waitForAttributeViewToInclude(adminClient, 'user.attributes.Department == "Marketing"', [
            nonMatchUser.id,
        ]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page, teamMembershipPolicy: teamPage} = systemConsolePage;
        const policyFetchDoneT9 = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneT9;

        // # Enable the enforce toggle
        await teamPage.setEnforceToggle(true);

        // * Custom-rules panel appears
        const rulesPanel = teamPage.rulesPanel;
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        // # Add Engineering rule against the panel container
        await addAttributeRule(rulesPanel, page, 'Engineering');

        // # Save via page-level SaveChangesPanel
        await teamPage.saveButton.click();

        // * Save-confirm modal appears with the affected-count text
        const confirmModal = teamPage.applyDialog;
        await expect(confirmModal.container).toBeVisible({timeout: 15000});
        await expect(confirmModal.text(/\d+ members? do(?:es)? not currently meet the criteria/i)).toBeVisible();

        // # Click Apply
        await confirmModal.button('Apply').click();
        await expect(confirmModal.container).not.toBeVisible({timeout: 10000});

        // * Policy persisted with the Engineering rule
        const policy: any = await adminClient.getTeamAccessControlPolicy(team.id);
        expect(JSON.stringify(policy)).toContain('Engineering');
    });

    /**
     * @objective Auto-add checkbox in the custom-rules panel is disabled until a rule
     * exists, and enabling it triggers a team sync job.
     */
    test('auto-add checkbox is disabled until a rule exists and enabling it triggers a sync job', async ({pw}) => {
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
        const {page, teamMembershipPolicy: teamPage} = systemConsolePage;
        const policyFetchDoneT10 = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneT10;

        // # Enable enforce toggle
        await teamPage.setEnforceToggle(true);

        const rulesPanel = teamPage.rulesPanel;
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        const autoAddCheckbox = teamPage.autoAddCheckbox;

        // * Auto-add is disabled while editor is empty
        await expect(autoAddCheckbox).toBeDisabled({timeout: 5000});

        // # Add a rule — checkbox should enable
        await addAttributeRule(rulesPanel, page, 'Engineering');
        await expect(autoAddCheckbox).toBeEnabled({timeout: 5000});

        // # Enable auto-add and record time before save
        await autoAddCheckbox.click();
        await expect(autoAddCheckbox).toBeChecked();
        const testStartTime = Date.now();

        // # Save
        await teamPage.saveButton.click();
        const confirmModal = teamPage.applyDialog;
        await expect(confirmModal.container).toBeVisible({timeout: 15000});
        await confirmModal.button('Apply').click();
        await expect(confirmModal.container).not.toBeVisible({timeout: 10000});

        // * A sync job was created (auto-add ON)
        const jobs: any[] = await adminClient.getJobsByType('access_control_team_sync');
        const recentJobs = jobs.filter((j: any) => j.create_at >= testStartTime);
        expect(recentJobs.length).toBeGreaterThan(0);
    });

    /**
     * @objective When no current member matches the rule, the save-confirm modal surfaces
     * the empty-team warning text.
     */
    test('empty-team warning appears in the confirm modal when no member meets the criteria', async ({pw}) => {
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

        // # Private team; admin is NOT a member, only a Marketing user (doesn't match Engineering).
        // Remove the admin (auto-added on create). A shared system admin may have
        // Department=Engineering from another worker, which would hide the empty-team warning.
        const team = await createPrivateTeam(adminClient, suffix);
        cleanup.teamIds.push(team.id);
        await adminClient.removeFromTeam(team.id, adminUser.id).catch(() => {});
        const mktUser = await adminClient.createUser(
            {
                email: `mkt${suffix}@sample.mattermost.com`,
                username: `mkt${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        cleanup.userIds.push(mktUser.id);
        await adminClient.addToTeam(team.id, mktUser.id);
        await setUserAttribute(adminClient, mktUser.id, 'Department', 'Marketing');

        // # An Engineering user who is NOT on the team. This makes the "Engineering"
        // # attribute value indexed so the save-confirm count query resolves with data
        // # (a rule whose value was never attributed to anyone can otherwise fail to
        // # evaluate) — while keeping the team's sole member non-qualifying.
        const engUser = await adminClient.createUser(
            {
                email: `eng${suffix}@sample.mattermost.com`,
                username: `eng${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        cleanup.userIds.push(engUser.id);
        await setUserAttribute(adminClient, engUser.id, 'Department', 'Engineering');
        await waitForAttributeViewToInclude(adminClient, 'user.attributes.Department == "Marketing"', [mktUser.id]);
        await waitForAttributeViewToInclude(adminClient, 'user.attributes.Department == "Engineering"', [engUser.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page, teamMembershipPolicy: teamPage} = systemConsolePage;
        const policyFetchDoneT11 = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneT11;

        // # Enable enforce toggle
        await teamPage.setEnforceToggle(true);

        const rulesPanel = teamPage.rulesPanel;
        await expect(rulesPanel).toBeVisible({timeout: 10000});

        // # Add Engineering rule — no current member matches
        await addAttributeRule(rulesPanel, page, 'Engineering');

        await teamPage.saveButton.click();

        const confirmModal = teamPage.applyDialog;
        await expect(confirmModal.container).toBeVisible({timeout: 15000});

        // * Empty-team warning present
        await expect(confirmModal.text(/No current members meet the criteria/i)).toBeVisible({timeout: 10000});

        // # Cancel
        await confirmModal.button('Cancel').click();
        await expect(confirmModal.container).not.toBeVisible();
    });

    /**
     * @objective Linking a PARENT policy (no custom team rules) computes the affected
     * count against the linked policy's expression, not the raw member total.
     *
     * Regression guard: the affected count is derived client-side from
     * searchUsersForExpression, whose endpoint does NOT resolve a policy's imports.
     * When only a parent policy is linked, the team's own expression is empty, so a
     * naive implementation falls back to "all members affected". The count must
     * instead evaluate the linked policy's expression — here one of two members
     * matches (Engineering), so exactly one is affected, never both.
     */
    test('linked policy affected count evaluates the policy expression, not the member total', async ({pw}) => {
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

        // # Parent policy that admits only Engineering
        const policyName = `Linked Count Policy ${suffix}`;
        const policy = await createTeamMembershipParentPolicy(
            adminClient,
            policyName,
            'user.attributes.Department == "Engineering"',
        );
        cleanup.policyIds.push(policy.id);

        // # Private team whose only members are one match + one non-match. Remove the
        // # admin (auto-added on create) so the total is deterministically 2.
        const team = await createPrivateTeam(adminClient, suffix);
        cleanup.teamIds.push(team.id);
        await adminClient.removeFromTeam(team.id, adminUser.id).catch(() => {});

        const matchUser = await adminClient.createUser(
            {
                email: `match${suffix}@sample.mattermost.com`,
                username: `match${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        cleanup.userIds.push(matchUser.id);
        await adminClient.addToTeam(team.id, matchUser.id);
        await setUserAttribute(adminClient, matchUser.id, 'Department', 'Engineering');

        const nonMatchUser = await adminClient.createUser(
            {
                email: `nomatch${suffix}@sample.mattermost.com`,
                username: `nomatch${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        cleanup.userIds.push(nonMatchUser.id);
        await adminClient.addToTeam(team.id, nonMatchUser.id);
        await setUserAttribute(adminClient, nonMatchUser.id, 'Department', 'Marketing');
        await waitForAttributeViewToInclude(adminClient, 'user.attributes.Department == "Engineering"', [matchUser.id]);
        await waitForAttributeViewToInclude(adminClient, 'user.attributes.Department == "Marketing"', [
            nonMatchUser.id,
        ]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamMembershipPolicy: teamPage} = systemConsolePage;
        const policyFetchDoneT12 = teamPage.waitForPolicyFetch(team.id);
        await teamPage.openTeamConfig(team.display_name);
        await policyFetchDoneT12;

        // # Enable the toggle and link the parent policy (no custom rules added)
        await teamPage.setEnforceToggle(true);
        await teamPage.linkPolicy(policyName);

        await expect(teamPage.linkedPolicy(policyName)).toBeVisible({timeout: 5000});

        // # Save to open the affected-count confirmation
        await teamPage.saveButton.click();
        const confirmModal = teamPage.applyDialog;
        await expect(confirmModal.container).toBeVisible({timeout: 15000});

        // * Exactly one member (the non-matching Marketing user) is affected — not both.
        await expect(confirmModal.text(/1 member does not currently meet the criteria/i)).toBeVisible();
        await expect(confirmModal.text(/2 members do not currently meet the criteria/i)).toHaveCount(0);

        // * The qualifying member is counted, so the empty-team warning must NOT appear.
        await expect(confirmModal.text(/No current members meet the criteria/i)).toHaveCount(0);

        await confirmModal.button('Cancel').click();
        await expect(confirmModal.container).not.toBeVisible();
    });
});
