// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * Start Direct and Group Messages (dm_gm_start): a denied session can't start a new
 * conversation, while existing ones keep working. The ways in stay offered, since they also
 * reach existing conversations; the pick itself is refused and explained.
 *
 * The test first proves the affordances work, so the refusals asserted after the denial
 * aren't vacuous. It denies one user only (denyOnly).
 */

import {expect, getRandomId, test} from '@mattermost/playwright-lib';

import {
    DM_GM_START,
    createConversations,
    deletePolicyById,
    denyOnly,
    ensureABACEnabled,
    prepareDmGmTest,
    upsertDmGmPolicy,
} from './helpers';

// The direct messages modal and the switcher show this under the people picked.
const START_DENIED_MESSAGE = "You can't start a conversation with this person.";

let policyId = '';
let savedAdminClient: any;

test.afterEach(async () => {
    if (savedAdminClient) {
        await deletePolicyById(savedAdminClient, policyId);
    }
    policyId = '';
});

/**
 * @objective Verify a Start denial refuses every way to start a conversation (the direct
 * messages modal reached by the +, the shortcut and the menus, the profile popover, the switcher
 * and DM links) while an existing DM stays reachable.
 *
 * @precondition
 * PermissionPolicies and ChannelPermissionActions feature flags on, an Enterprise Advanced licence, and attribute-based
 * access control enabled.
 */
test(
    'offers no way to start a conversation while Start is denied, and keeps existing ones',
    {tag: '@abac_dm_gm'},
    async ({pw}) => {
        await prepareDmGmTest(pw);
        test.setTimeout(pw.duration.four_min);

        const {adminClient, user, userClient, team} = await pw.initSetup();
        savedAdminClient = adminClient;
        await ensureABACEnabled(adminClient);

        // # A partner the user already has a DM with, and a stranger they have never messaged
        const [partner, stranger, gmMember1, gmMember2] = await adminClient.createUsers(team.id, 4, 'dmgmstart');
        await createConversations(userClient, user, partner, [gmMember1, gmMember2]);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const sidebar = channelsPage.sidebarLeft;
        const directChannelsModal = channelsPage.directChannelsModal;

        // # Before the policy: open the direct messages modal with the shortcut, then the +
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press('ControlOrMeta+Shift+K');

        // * Verify the shortcut opens it
        await directChannelsModal.toBeVisible();
        await page.keyboard.press('Escape');
        await expect(directChannelsModal.container).not.toBeVisible();

        await sidebar.openDirectMessageButton.click();

        // * Verify the + opens it
        await directChannelsModal.toBeVisible();
        await page.keyboard.press('Escape');
        await expect(directChannelsModal.container).not.toBeVisible();

        // # Deny Start to this user only, and reload so the decision is fetched on load
        policyId = await upsertDmGmPolicy(adminClient, {
            name: `DM/GM Start ${getRandomId()}`,
            actions: [DM_GM_START],
            expression: denyOnly(user.email),
        });
        await ensureABACEnabled(adminClient);
        await page.reload();
        await channelsPage.toBeVisible();

        // # Open the direct messages modal with the +, and pick the stranger
        await sidebar.openDirectMessageButton.click();
        await directChannelsModal.toBeVisible();
        await directChannelsModal.selectUser(stranger);

        // * Verify the pick is refused and explained, and Go does nothing
        await expect(directChannelsModal.container.getByText(START_DENIED_MESSAGE)).toBeVisible();
        await directChannelsModal.goButton.click();
        await directChannelsModal.toBeVisible();
        await page.keyboard.press('Escape');
        await expect(directChannelsModal.container).not.toBeVisible();

        // * Verify the shortcut still opens the modal, which also reaches existing conversations
        await channelsPage.centerView.postCreate.input.focus();
        await page.keyboard.press('ControlOrMeta+Shift+K');
        await directChannelsModal.toBeVisible();
        await page.keyboard.press('Escape');
        await expect(directChannelsModal.container).not.toBeVisible();

        // # Open the browse-or-create menu
        await sidebar.browseOrCreateChannelButton.click();

        // * Verify it still offers "Open a direct message"
        await expect(page.getByRole('menuitem', {name: /Open a direct message/})).toBeVisible();
        await page.keyboard.press('Escape');

        // # Open the Direct Messages category menu, whose button shows on hover. The header's
        // accessible name is its upper-case display name.
        await sidebar.container.getByRole('button', {name: 'DIRECT MESSAGES', exact: true}).hover();
        await sidebar.container.getByRole('button', {name: 'Direct Messages category options'}).click();

        // * Verify it still offers "Open a direct message" too
        await expect(page.getByRole('menuitem', {name: /Open a direct message/})).toBeVisible();
        await page.keyboard.press('Escape');

        // # Mention both people in town-square and open the stranger's profile popover
        await channelsPage.postMessage(`@${stranger.username} @${partner.username}`);
        const lastPost = await channelsPage.getLastPost();
        await lastPost.container.getByText(`@${stranger.username}`, {exact: true}).click();
        const popover = channelsPage.userProfilePopover;
        await popover.toBeVisible();

        // * Verify messaging the stranger is disabled and explained
        await expect(
            popover.container.getByRole('button', {
                name: `Cannot message ${stranger.username}. You can't start new direct messages.`,
            }),
        ).toBeDisabled();
        await popover.close();

        // # Open the partner's profile popover
        await lastPost.container.getByText(`@${partner.username}`, {exact: true}).click();
        await popover.toBeVisible();

        // * Verify messaging the partner, who already has a DM, is still enabled
        await expect(
            popover.container.getByRole('button', {name: `Send message to ${partner.username}`}),
        ).toBeEnabled();
        await popover.close();

        // # Search for both people in the channel switcher
        await page.keyboard.press('ControlOrMeta+K');
        const switcher = channelsPage.findChannelsModal;
        await switcher.toBeVisible();
        await switcher.input.fill(partner.username);

        // * Verify the partner is found, so the search itself works
        await expect(switcher.container.getByText(partner.username).first()).toBeVisible();

        // # Pick the stranger
        await switcher.input.fill(stranger.username);
        await switcher.searchList.filter({hasText: stranger.username}).first().click();

        // * Verify the switcher stays open and explains the refusal
        await expect(switcher.container.getByText(START_DENIED_MESSAGE)).toBeVisible();
        await switcher.toBeVisible();
        await page.keyboard.press('Escape');

        // # Follow a link to a DM with the stranger
        await channelsPage.goto(team.name, `@${stranger.username}`);

        // * Verify it falls back to town-square instead of creating the DM
        await channelsPage.expectOnTeamChannel(team.name, 'town-square');

        // # Pick the partner in the direct messages modal
        await sidebar.openDirectMessageButton.click();
        await directChannelsModal.toBeVisible();
        await directChannelsModal.selectUser(partner);

        // * Verify the existing DM opens
        await expect(directChannelsModal.container.getByText(START_DENIED_MESSAGE)).toHaveCount(0);
        await directChannelsModal.goToChannel();
        await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${partner.username}(?:[/?#]|$)`));
    },
);
