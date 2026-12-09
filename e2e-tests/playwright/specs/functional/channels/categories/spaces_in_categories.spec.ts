// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {CategorySorting} from '@mattermost/types/channel_categories';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const CHANNELS_CATEGORY = 'CHANNELS';
const SPACES_CATEGORY = 'SPACES';
const DROP_NOT_ALLOWED_NOTICE = "You don't have permission to add this channel to the space.";

function sidebarCategory(page: Page, name: string): Locator {
    return page
        .locator('#SidebarContainer .SidebarChannelGroup')
        .filter({has: page.getByRole('button', {name, exact: true})});
}

function sidebarRow(category: Locator, label: string): Locator {
    return category.locator('li.SidebarChannel').filter({hasText: label});
}

/**
 * The labels of the given rows of a category, top to bottom. Rows that are not listed (Town Square, Off-Topic) are
 * left out, so a test only states the order of what it created.
 */
async function rowLabels(category: Locator, only: string[]): Promise<string[]> {
    const labels = await category.locator('li.SidebarChannel .SidebarChannelLinkLabel').allTextContents();
    return labels.map((label) => label.trim()).filter((label) => only.includes(label));
}

async function nextFrame(page: Page) {
    await page.evaluate(() => new Promise<void>((resolve) => requestAnimationFrame(() => resolve())));
}

async function boxOf(locator: Locator) {
    const box = await locator.boundingBox();
    if (!box) {
        throw new Error('Expected the sidebar row to have a bounding box');
    }
    return box;
}

type Placement = 'before' | 'after' | 'onto';

/**
 * Drags a sidebar row with the mouse, the way a user does. @hello-pangea/dnd decides the drop from where the edges of
 * the dragged row are, not from the pointer, so the pointer is moved until the dragged row sits where the placement
 * asks for. The positions are measured once the drag has lifted, because lifting a space folds its channels away.
 * - 'before' / 'after': the dragged row lands just above / below the target row.
 * - 'onto': the dragged row is held over the middle of the target row, which combines the two. This waits for the
 *   highlight of the combine target before it lets go.
 */
async function dragSidebarRow(page: Page, source: Locator, target: Locator, placement: Placement) {
    const start = await boxOf(source);
    const pointerX = start.x + start.width / 3;
    const startY = start.y + start.height / 2;

    await page.mouse.move(pointerX, startY);
    await page.mouse.down();
    await page.mouse.move(pointerX, startY + 10, {steps: 4});
    await expect(source).toHaveClass(/dragging/);

    const lifted = await boxOf(source);
    const targetBox = await boxOf(target);
    const half = lifted.height / 2;
    const draggedCenterY = lifted.y + half;

    // Within the category the dragged row's leading edge counts, which depends on the side the target is on. In
    // another category only the top edge does.
    const sameCategory = await source.evaluate(
        (element, targetElement) =>
            element.closest('.SidebarChannelGroup') === (targetElement as Element).closest('.SidebarChannelGroup'),
        await target.elementHandle(),
    );
    const targetIsBelow = targetBox.y > lifted.y;
    const targetCenterY = targetBox.y + targetBox.height / 2;

    let desiredCenterY: number;
    if (placement === 'onto') {
        desiredCenterY = sameCategory && targetIsBelow ? targetCenterY - half : targetCenterY + half;
    } else if (placement === 'before') {
        desiredCenterY = sameCategory && targetIsBelow ? targetBox.y - half : targetBox.y + half;
    } else {
        const targetBottom = targetBox.y + targetBox.height;
        desiredCenterY = sameCategory && targetIsBelow ? targetBottom - half : targetBottom + half;
    }

    await page.mouse.move(pointerX, startY + 10 + (desiredCenterY - draggedCenterY), {steps: 30});
    await nextFrame(page);

    if (placement === 'onto') {
        await expect(page.locator('.SidebarSpaceRow--combineTarget')).toBeVisible();
    }

    await page.mouse.up();
}

async function createChannelInTeam(adminClient: Client4, team: Team, user: UserProfile, displayName: string) {
    const channel = await adminClient.createChannel({
        team_id: team.id,
        name: displayName.toLowerCase().replace(/\s+/g, '-'),
        display_name: displayName,
        type: 'O',
    });
    await adminClient.addToChannel(user.id, channel.id);
    return channel;
}

async function createSpaceInTeam(client: Client4, team: Team, displayName: string) {
    return client.createSpace(team.id, {
        name: displayName.toLowerCase().replace(/\s+/g, '-'),
        display_name: displayName,
        type: 'O',
    });
}

/**
 * Puts the given channels in the user's Spaces and Channels categories, in that order, and sorts both manually so
 * that dragging reorders them.
 */
async function arrangeSidebar(
    userClient: Client4,
    user: UserProfile,
    team: Team,
    layout: {spaces: string[]; channels: string[]},
) {
    const {categories} = await userClient.getChannelCategories(user.id, team.id);
    const channelsCategory = categories.find((category) => category.type === 'channels');
    const spacesCategory = categories.find((category) => category.type === 'spaces');
    if (!channelsCategory || !spacesCategory) {
        throw new Error('Expected the Channels and Spaces categories to exist');
    }

    const placed = new Set([...layout.spaces, ...layout.channels]);
    const remaining = channelsCategory.channel_ids.filter((id) => !placed.has(id));
    await userClient.updateChannelCategories(user.id, team.id, [
        {...spacesCategory, sorting: 'manual' as CategorySorting, channel_ids: layout.spaces},
        {...channelsCategory, sorting: 'manual' as CategorySorting, channel_ids: [...layout.channels, ...remaining]},
    ]);
}

type SpacesFixture = {
    adminClient: Client4;
    userClient: Client4;
    user: UserProfile;
    team: Team;
    suffix: string;
    label: (name: string) => string;
};

async function initSpacesSetup(pw: PlaywrightExtended): Promise<SpacesFixture> {
    await pw.ensureFeatureFlag('Spaces', true);
    const {adminClient, userClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    return {adminClient, userClient, user, team, suffix, label: (name) => `${name} ${suffix}`};
}

/**
 * The initial loading screen fades out over the app after it renders, and catches the mouse until it is gone.
 */
async function waitForLoadingScreen(page: Page) {
    await expect(page.locator('#initialPageLoadingScreen')).toBeHidden();
}

async function openSidebar(pw: PlaywrightExtended, user: UserProfile, team: Team) {
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await waitForLoadingScreen(page);
    return {channelsPage, page};
}

function nestedLabels(category: Locator): Locator {
    return category.locator('li.SidebarChannel--nested .SidebarChannelLinkLabel');
}

async function getSpaceId(adminClient: Client4, channel: Channel) {
    const loaded = await adminClient.getChannel(channel.id);
    return (loaded as Channel & {space_id?: string}).space_id ?? '';
}

test.describe('Spaces in sidebar categories', () => {
    /**
     * @objective Verify a space created from the sidebar appears as a row of the SPACES category.
     */
    test('shows a newly created space in the SPACES category', {tag: '@channel_sidebar'}, async ({pw}) => {
        const {user, team, label} = await initSpacesSetup(pw);
        const spaceName = label('Roadmap');

        // # Log in and create a space from the sidebar menu
        const {channelsPage, page} = await openSidebar(pw, user, team);
        await channelsPage.sidebarLeft.browseOrCreateChannelButton.click();
        await page.locator('#createNewSpaceMenuItem').click();
        const newSpaceModal = page.locator('#new-space-modal');
        await expect(newSpaceModal).toBeVisible();
        await newSpaceModal.getByLabel('Space name').fill(spaceName);
        await newSpaceModal.getByRole('button', {name: 'Create space'}).click();

        // # Dismiss the dialog that offers to add channels to the new space
        await expect(page.locator('#add-to-space-modal')).toBeVisible();
        await page.keyboard.press('Escape');
        await expect(page.locator('#add-to-space-modal')).not.toBeVisible();

        // * Verify the space is a row of the SPACES category and not of the CHANNELS category
        const spaces = sidebarCategory(page, SPACES_CATEGORY);
        await expect(spaces).toBeVisible();
        await expect(sidebarRow(spaces, spaceName)).toBeVisible();
        await expect(sidebarRow(sidebarCategory(page, CHANNELS_CATEGORY), spaceName)).toHaveCount(0);
    });

    /**
     * @objective Verify a space, with its channels, can be dragged into the CHANNELS category between two channels.
     */
    test(
        'moves a space and its channels between two channels of the CHANNELS category',
        {tag: '@channel_sidebar'},
        async ({pw}) => {
            const {adminClient, userClient, user, team, label} = await initSpacesSetup(pw);
            const [alphaName, bravoName, spaceName, childName] = [
                label('Alpha'),
                label('Bravo'),
                label('Charlie space'),
                label('Charlie child'),
            ];

            // # Create two channels, and a space of the user's with one channel in it
            const alpha = await createChannelInTeam(adminClient, team, user, alphaName);
            const bravo = await createChannelInTeam(adminClient, team, user, bravoName);
            const space = await createSpaceInTeam(userClient, team, spaceName);
            const child = await createChannelInTeam(adminClient, team, user, childName);
            await userClient.addSpaceChildren(space.id, [child.id]);
            await arrangeSidebar(userClient, user, team, {
                spaces: [space.id, child.id],
                channels: [alpha.id, bravo.id],
            });

            const {page} = await openSidebar(pw, user, team);
            const spaces = sidebarCategory(page, SPACES_CATEGORY);
            const channels = sidebarCategory(page, CHANNELS_CATEGORY);
            const all = [alphaName, bravoName, spaceName, childName];

            // * Verify the space and its channel start in the SPACES category, the channel nested under the space
            await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName, childName]);
            await expect(nestedLabels(spaces)).toHaveText(childName);
            await expect.poll(() => rowLabels(channels, all)).toEqual([alphaName, bravoName]);

            // # Drag the space between the two channels
            await dragSidebarRow(page, sidebarRow(spaces, spaceName), sidebarRow(channels, alphaName), 'after');

            // * Verify the space is interleaved with the channels, and its own channel moved with it
            await expect.poll(() => rowLabels(channels, all)).toEqual([alphaName, spaceName, childName, bravoName]);
            await expect(nestedLabels(channels)).toHaveText(childName);

            // * Verify the SPACES category is gone as it has nothing left
            await expect(sidebarCategory(page, SPACES_CATEGORY)).toHaveCount(0);

            // * Verify the order is kept on reload
            await page.reload();
            await waitForLoadingScreen(page);
            await expect
                .poll(() => rowLabels(sidebarCategory(page, CHANNELS_CATEGORY), all))
                .toEqual([alphaName, spaceName, childName, bravoName]);
        },
    );

    /**
     * @objective Verify the channels of a space can be reordered by dragging one above another.
     */
    test('reorders the channels of a space', {tag: '@channel_sidebar'}, async ({pw}) => {
        const {adminClient, userClient, user, team, label} = await initSpacesSetup(pw);
        const [spaceName, firstName, secondName] = [label('Delta space'), label('Delta one'), label('Delta two')];

        // # Create a space of the user's with two channels in it, in the order one, two
        const space = await createSpaceInTeam(userClient, team, spaceName);
        const first = await createChannelInTeam(adminClient, team, user, firstName);
        const second = await createChannelInTeam(adminClient, team, user, secondName);
        await userClient.addSpaceChildren(space.id, [first.id, second.id]);
        await arrangeSidebar(userClient, user, team, {spaces: [space.id, first.id, second.id], channels: []});

        const {page} = await openSidebar(pw, user, team);
        const spaces = sidebarCategory(page, SPACES_CATEGORY);
        const all = [spaceName, firstName, secondName];
        await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName, firstName, secondName]);

        // # Drag the second channel above the first
        await dragSidebarRow(page, sidebarRow(spaces, secondName), sidebarRow(spaces, firstName), 'before');

        // * Verify the second channel is now first, and both are still under the space
        await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName, secondName, firstName]);
        await expect(nestedLabels(spaces)).toHaveText([secondName, firstName]);
        expect(await getSpaceId(adminClient, first)).toBe(space.id);
        expect(await getSpaceId(adminClient, second)).toBe(space.id);

        // * Verify the order is kept on reload
        await page.reload();
        await waitForLoadingScreen(page);
        await expect
            .poll(() => rowLabels(sidebarCategory(page, SPACES_CATEGORY), all))
            .toEqual([spaceName, secondName, firstName]);
    });

    /**
     * @objective Verify a user who can manage a channel and its space adds the channel to the space by dropping it on
     * the space row, and takes a channel out of the space by dragging it to another category.
     */
    test('adds a channel to a space and takes it out again', {tag: '@channel_sidebar'}, async ({pw}) => {
        const {adminClient, userClient, user, team, label} = await initSpacesSetup(pw);
        const [alphaName, bravoName, spaceName, looseName] = [
            label('Echo alpha'),
            label('Echo bravo'),
            label('Echo space'),
            label('Echo loose'),
        ];

        // # Create two channels and one more in the Channels category, and an empty space of the user's
        const alpha = await createChannelInTeam(adminClient, team, user, alphaName);
        const bravo = await createChannelInTeam(adminClient, team, user, bravoName);
        const loose = await createChannelInTeam(adminClient, team, user, looseName);
        const space = await createSpaceInTeam(userClient, team, spaceName);
        await arrangeSidebar(userClient, user, team, {
            spaces: [space.id],
            channels: [alpha.id, loose.id, bravo.id],
        });

        const {page} = await openSidebar(pw, user, team);
        const spaces = sidebarCategory(page, SPACES_CATEGORY);
        const channels = sidebarCategory(page, CHANNELS_CATEGORY);
        const all = [alphaName, bravoName, spaceName, looseName];
        await expect.poll(() => rowLabels(channels, all)).toEqual([alphaName, looseName, bravoName]);
        await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName]);

        // # Drop the loose channel on the space row
        await dragSidebarRow(page, sidebarRow(channels, looseName), sidebarRow(spaces, spaceName), 'onto');

        // * Verify the channel is nested under the space and left the CHANNELS category
        await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName, looseName]);
        await expect(nestedLabels(spaces)).toHaveText(looseName);
        await expect.poll(() => rowLabels(channels, all)).toEqual([alphaName, bravoName]);
        await expect.poll(() => getSpaceId(adminClient, loose)).toBe(space.id);

        // # Drag the channel out of the space, between the two channels
        await dragSidebarRow(page, sidebarRow(spaces, looseName), sidebarRow(channels, alphaName), 'after');

        // * Verify the channel is an ordinary channel again, between the two
        await expect.poll(() => rowLabels(channels, all)).toEqual([alphaName, looseName, bravoName]);
        await expect(nestedLabels(channels)).toHaveCount(0);
        await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName]);
        await expect.poll(() => getSpaceId(adminClient, loose)).toBe('');
    });

    /**
     * @objective Verify a user without permission to manage the channel and the space is told so and nothing changes
     * when they drop a channel on a space.
     */
    test(
        'refuses to add a channel to a space without permission to manage it',
        {tag: '@channel_sidebar'},
        async ({pw}) => {
            const {adminClient, userClient, user, team, label} = await initSpacesSetup(pw);
            const [spaceName, childName, looseName] = [
                label('Foxtrot space'),
                label('Foxtrot child'),
                label('Foxtrot loose'),
            ];

            // # Take the permission to manage channel properties away from the members of the team
            await pw.ensurePhase2MigrationCompleted();
            const scheme = await adminClient.createScheme({
                display_name: `Spaces no manage ${pw.random.id()}`,
                scope: 'team',
            });
            const channelUserRole = await adminClient.getRoleByName(scheme.default_channel_user_role);
            await adminClient.patchRole(channelUserRole.id, {
                permissions: channelUserRole.permissions.filter((permission) => !permission.includes('properties')),
            });
            await adminClient.updateTeamScheme(team.id, scheme.id);

            // # Create a space of the admin's that the user is a plain member of, with a channel in it, and a loose channel
            const space = await createSpaceInTeam(adminClient, team, spaceName);
            await adminClient.addToChannel(user.id, space.id);
            const child = await createChannelInTeam(adminClient, team, user, childName);
            await adminClient.addSpaceChildren(space.id, [child.id]);
            const loose = await createChannelInTeam(adminClient, team, user, looseName);
            await arrangeSidebar(userClient, user, team, {spaces: [space.id, child.id], channels: [loose.id]});

            const {page} = await openSidebar(pw, user, team);
            const spaces = sidebarCategory(page, SPACES_CATEGORY);
            const channels = sidebarCategory(page, CHANNELS_CATEGORY);
            const all = [spaceName, childName, looseName];
            await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName, childName]);
            await expect.poll(() => rowLabels(channels, all)).toEqual([looseName]);

            // # Drop the loose channel on the space row
            await dragSidebarRow(page, sidebarRow(channels, looseName), sidebarRow(spaces, spaceName), 'onto');

            // * Verify the user is told they may not add the channel to the space
            await expect(page.getByText(DROP_NOT_ALLOWED_NOTICE)).toBeVisible();

            // * Verify the space still holds its own channel only, and the loose channel did not move
            await expect.poll(() => rowLabels(spaces, all)).toEqual([spaceName, childName]);
            await expect.poll(() => rowLabels(channels, all)).toEqual([looseName]);
            expect(await getSpaceId(adminClient, loose)).toBe('');
        },
    );
});
