// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test, optionId} from '@mattermost/playwright-lib';

import {
    DISPLAY_BANNER_TOP,
    DISPLAY_LABEL_HEADER,
    DISPLAY_LABEL_INFO,
    assertNoForeignRequiredAttributes,
    attributeName,
    createAttribute,
    createChannelForAttributes,
    deleteAttributes,
    purgeAttributes,
    setChannelValue,
    unarchiveWithoutRequiredValues,
} from './helpers';

test.describe('Channel attribute display and editing', {tag: ['@channel_attributes']}, () => {
    test.describe.configure({mode: 'serial'});

    /**
     * @objective Verify a designated attribute renders in both header slots, and that an
     * undesignated one still reaches the Channel Info panel, read-only, for a channel member.
     */
    test('shows a designated attribute in both header slots and Channel Info', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();

        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            const program = await createAttribute(adminClient, attributeName('shown', suffix), {
                options: ['AURORA'],
                actions: [DISPLAY_LABEL_HEADER, DISPLAY_LABEL_INFO],
                optionColors: {AURORA: '#1e325c'},
            });

            // Undesignated: never a chip, but still reachable in Channel Info.
            const hidden = await createAttribute(adminClient, attributeName('undesignated', suffix), {
                options: ['QUIET'],
            });
            created.push(program, hidden);

            const channel = await adminClient.createChannel({
                team_id: team.id,
                name: `attr-display-${suffix}`,
                display_name: `Attr Display ${suffix}`,
                type: 'O',
            } as Parameters<typeof adminClient.createChannel>[0]);

            await adminClient.addToChannel(user.id, channel.id);
            await setChannelValue(adminClient, channel.id, program, optionId(program, 'AURORA'));
            await setChannelValue(adminClient, channel.id, hidden, optionId(hidden, 'QUIET'));

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // Visible to an ordinary member, not just whoever set it. Undesignated
            // values never become chips.
            const {attributes} = channelsPage.centerView.header;
            await expect(attributes.chip('AURORA')).toBeVisible();
            await expect(attributes.chip('QUIET')).toHaveCount(0);

            // Channel Info lists what the channel holds regardless of display
            // designation -- it is the only surface a value can be edited from, so a
            // display setting must not be able to strand one.
            await page.locator('#channel-info-btn').click();
            await expect(page.getByTestId('channelInfoAttributes')).toBeVisible();
            await expect(page.getByTestId(`channelInfoAttributeRow-${program.name}`)).toBeVisible();
            await expect(page.getByTestId(`channelInfoAttributeRow-${hidden.name}`)).toBeVisible();

            // A member reads, never writes.
            await expect(page.getByTestId(`channelInfoAttributeEdit-${hidden.name}`)).toHaveCount(0);
            await expect(page.getByTestId('channelInfoAddAttributeButton')).toHaveCount(0);
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a thread carries the channel's header chips whether it is opened
     * from the channel or from the global Threads view.
     *
     * Global Threads never mounts the channel header, so the thread pane is the only
     * thing that can say which channel's markings a reply is about.
     */
    test('shows the channel chips on a thread opened from the channel and from global Threads', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            // Global Threads only exists with collapsed reply threads on, and other
            // specs turn it off without putting it back.
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.ALWAYS_ON}});

            // One per slot: the thread header merges them, so an info-designated
            // attribute has to reach it too.
            const program = await createAttribute(adminClient, attributeName('threadheader', suffix), {
                options: ['AURORA'],
                actions: [DISPLAY_LABEL_HEADER],
                optionColors: {AURORA: '#1e325c'},
            });
            const caveat = await createAttribute(adminClient, attributeName('threadinfo', suffix), {
                options: ['NOFORN'],
                actions: [DISPLAY_LABEL_INFO],
            });
            created.push(program, caveat);

            const channel = await createChannelForAttributes(adminClient, team, `thread-${suffix}`);
            await adminClient.addToChannel(user.id, channel.id);
            await setChannelValue(adminClient, channel.id, program, optionId(program, 'AURORA'));
            await setChannelValue(adminClient, channel.id, caveat, optionId(caveat, 'NOFORN'));

            // Authored by the viewer, so the thread is followed and appears in Threads.
            const root = await userClient.createPost({
                channel_id: channel.id,
                message: `Root ${suffix}`,
            });
            await userClient.createPost({
                channel_id: channel.id,
                root_id: root.id,
                message: 'Reply',
            });

            const {page, channelsPage, threadsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Open the thread from the channel
            const post = await channelsPage.centerView.getLastPost();
            await post.reply();
            await channelsPage.sidebarRight.toBeVisible();

            // * Both chips are on the thread header, scoped to the thread chrome since
            // the channel header behind it carries the same merged row
            await expect(channelsPage.sidebarRight.threadAttributes.chip('AURORA')).toBeVisible();
            await expect(channelsPage.sidebarRight.threadAttributes.chip('NOFORN')).toBeVisible();

            // # Open the same thread from global Threads, which never mounts the channel header
            await threadsPage.goto(team.name);
            await threadsPage.toBeVisible();
            await threadsPage.selectThread(`Root ${suffix}`);

            // * The chips follow the thread rather than the view it was opened from, and
            // the channel name they belong to is still legible beside them
            await expect(threadsPage.threadPane).toContainText(channel.display_name);
            await expect(threadsPage.attributes.chip('AURORA')).toBeVisible();
            await expect(threadsPage.attributes.chip('NOFORN')).toBeVisible();

            // * Here they are labels only: Channel Info is bound to the channel being
            // viewed, and this route has none, so a chip must not open a panel that
            // would sit there loading forever
            await threadsPage.attributes.chip('AURORA').click();
            await expect(page.locator('#sidebar-right')).toHaveCount(0);
            await expect(threadsPage.attributes.chip('AURORA')).toBeVisible();
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a channel admin can reach and fill an attribute that is designated
     * for no display location at all.
     *
     * Channel Info is the only surface a value can be edited from, so gating it on the
     * display locations would leave a required attribute permanently unset with no way to
     * fix it. The panel therefore lists by role, not by designation.
     */
    test('keeps an undesignated required attribute editable in Channel Info for a channel admin', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        // required: true below needs the kill switch on; the server refuses to mark
        // any field required while it is off (model.IsChannelAttributesRequiredEnabled).
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            // The channel comes first: a required attribute is refused at create time
            // unless the call carries a value for it. Marking an attribute required
            // after the fact is what leaves an existing channel incomplete, which is
            // the case that needs a way out.
            const channel = await createChannelForAttributes(adminClient, team, `nodisplay-${suffix}`);

            const channelAdmin = await pw.createNewUserProfile(adminClient, {prefix: 'chanadmin'});
            await adminClient.addToTeam(team.id, channelAdmin.id);
            await adminClient.addToChannel(channelAdmin.id, channel.id);
            await adminClient.updateChannelMemberSchemeRoles(channel.id, channelAdmin.id, true, true);
            await adminClient.addToChannel(user.id, channel.id);
            await adminClient.deleteChannel(channel.id);

            const undesignated = await createAttribute(adminClient, attributeName('nodisplay', suffix), {
                options: ['FILLED'],
                actions: [],
                required: true,
            });
            created.push(undesignated);
            await unarchiveWithoutRequiredValues(pw, adminClient, team.id, channel.id);

            // # Look at the incomplete channel as an ordinary member
            const asMember = await pw.testBrowser.login(user);
            await asMember.channelsPage.goto(team.name, channel.name);
            await asMember.channelsPage.toBeVisible();

            // * The member is told nothing: an unset required attribute is not theirs
            // to fix, and an empty row they cannot fill only reads as a broken channel
            await asMember.channelsPage.openChannelInfo();
            await expect(asMember.page.getByTestId(`channelInfoAttributeRow-${undesignated.name}`)).toHaveCount(0);

            // # Look at the same channel as the channel admin
            const {channelsPage} = await pw.testBrowser.login(channelAdmin);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // * No chips in the header, because nothing was designated
            await expect(channelsPage.centerView.header.attributes.container).toHaveCount(0);

            // * But the row is there, saying the channel is incomplete, and it can be filled
            const info = await channelsPage.openChannelInfo();
            await expect(info.attributes.missingValue(undesignated.name)).toHaveText('Select a value');
            await info.attributes.select(undesignated.name, 'FILLED');
            await expect(info.attributes.chip(undesignated.name)).toHaveText('FILLED');

            // * And once filled it reaches the member too, still read-only
            const asMemberAgain = await pw.testBrowser.login(user);
            await asMemberAgain.channelsPage.goto(team.name, channel.name);
            await asMemberAgain.channelsPage.toBeVisible();
            const memberInfo = await asMemberAgain.channelsPage.openChannelInfo();
            await expect(memberInfo.attributes.chip(undesignated.name)).toHaveText('FILLED');
            await expect(memberInfo.attributes.editButton(undesignated.name)).toHaveCount(0);
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a locked attribute renders read-only with its reason, and that the lock is enforced server-side.
     *
     * `editable: false` with no change_policy reads as "never", so the lock is a
     * server-side invariant and not only a hidden pencil.
     */
    test('renders a locked attribute read-only and validates the lock key server-side', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            const locked = await createAttribute(adminClient, attributeName('locked', suffix), {
                options: ['FIXED', 'OTHER'],
                actions: [DISPLAY_LABEL_INFO],
                editable: false,
            });
            created.push(locked);

            const channel = await adminClient.createChannel({
                team_id: team.id,
                name: `attr-locked-${suffix}`,
                display_name: `Attr Locked ${suffix}`,
                type: 'O',
            } as Parameters<typeof adminClient.createChannel>[0]);
            await adminClient.addToChannel(user.id, channel.id);
            await setChannelValue(adminClient, channel.id, locked, optionId(locked, 'FIXED'));

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await page.locator('#channel-info-btn').click();

            // Shown with the reason: hiding it looks like a missing marking.
            await expect(page.getByTestId(`channelInfoAttributeRow-${locked.name}`)).toBeVisible();
            await expect(page.getByTestId(`channelInfoAttributeEdit-${locked.name}`)).toHaveCount(0);

            // The key is type-validated, so a truthy string cannot smuggle past it.
            await expect(
                adminClient.patchPropertyField('access_control', 'channel', locked.id, {
                    attrs: {...locked.attrs, editable: 'yes'},
                } as never),
            ).rejects.toThrow();

            // Refused for a system admin too: the lock is a property of the attribute,
            // not a permission tier.
            await expect(setChannelValue(adminClient, channel.id, locked, optionId(locked, 'OTHER'))).rejects.toThrow();

            const values = await adminClient.getPropertyValues('access_control', 'channel', channel.id);
            expect(values?.find((value) => value.field_id === locked.id)?.value).toBe(optionId(locked, 'FIXED'));
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify an optional attribute is absent from creation, addable from Channel Info, and produces no chip.
     */
    test('adds an optional attribute from Channel Info', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            const optional = await createAttribute(adminClient, attributeName('optional', suffix), {
                options: ['LATER'],
                actions: [DISPLAY_LABEL_INFO],
            });
            created.push(optional);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name);
            await channelsPage.toBeVisible();

            const modal = await channelsPage.openNewChannelModal();
            const displayName = `Attr Optional ${suffix}`;
            await modal.fillDisplayName(displayName);

            // Optional attributes are not asked for at creation.
            await expect(page.getByTestId(`channelAttributeRow-${optional.name}`)).toHaveCount(0);

            await modal.create();
            await expect(modal.container).not.toBeVisible();

            const info = await channelsPage.openChannelInfo();
            await info.attributes.add(optional.name, 'LATER');

            await expect(page.getByTestId(`channelInfoAttributeRow-${optional.name}`)).toContainText('LATER');

            const channel = await adminClient.getChannelByName(team.id, displayName.toLowerCase().replace(/\s+/g, '-'));
            await expect
                .poll(async () => {
                    const values = await adminClient.getPropertyValues('access_control', 'channel', channel.id);
                    return values?.find((value) => value.field_id === optional.id)?.value;
                })
                .toBe(optionId(optional, 'LATER'));
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a banner-designated attribute drives the channel banner.
     */
    test('renders a banner from a banner-designated attribute', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            const marking = await createAttribute(adminClient, attributeName('banner', suffix), {
                options: ['RESTRICTED'],
                actions: [DISPLAY_BANNER_TOP],
                optionColors: {RESTRICTED: '#c8102e'},
            });
            created.push(marking);

            const channel = await adminClient.createChannel({
                team_id: team.id,
                name: `attr-banner-${suffix}`,
                display_name: `Attr Banner ${suffix}`,
                type: 'O',
            } as Parameters<typeof adminClient.createChannel>[0]);
            await adminClient.addToChannel(user.id, channel.id);
            await setChannelValue(adminClient, channel.id, marking, optionId(marking, 'RESTRICTED'));

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // Falls back to the value name, reproducing today's classification banner.
            await expect(page.getByTestId('channel_banner_text')).toContainText('RESTRICTED');
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a multiselect banner attribute set at channel creation banners the new channel immediately.
     */
    test('banners a multiselect attribute filled while creating the channel', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            // Required so the create dialog asks for it, which is how a channel gets
            // a banner value before anyone has opened Channel Settings.
            const caveats = await createAttribute(adminClient, attributeName('bannermulti', suffix), {
                type: 'multiselect',
                options: ['NOFORN', 'ORCON'],
                required: true,
                actions: [DISPLAY_BANNER_TOP, DISPLAY_LABEL_HEADER],
            });
            created.push(caveats);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name);
            await channelsPage.toBeVisible();

            const modal = await channelsPage.openNewChannelModal();
            await modal.fillDisplayName(`Attr Banner Multi ${suffix}`);

            // The menu closes on each pick, so the second value needs it reopened.
            await modal.selectAttributeOption(caveats.name, 'NOFORN');
            await modal.selectAttributeOption(caveats.name, 'ORCON');

            await modal.create();
            await expect(modal.container).not.toBeVisible();

            // No reload, no Channel Settings visit: creation alone has to banner it.
            await expect(page.getByTestId('channel_banner_text')).toContainText('NOFORN, ORCON');

            // Selections may each carry a different colour, so none of them wins and
            // the banner falls back rather than rendering transparent.
            await expect(page.getByTestId('channel_banner_container')).toHaveCSS(
                'background-color',
                'rgb(221, 221, 221)',
            );
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a text banner attribute banners the channel with the string it stores.
     */
    test('banners a text attribute filled while creating the channel', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            const note = await createAttribute(adminClient, attributeName('bannertext', suffix), {
                type: 'text',
                required: true,
                actions: [DISPLAY_BANNER_TOP],
            });
            created.push(note);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name);
            await channelsPage.toBeVisible();

            const modal = await channelsPage.openNewChannelModal();
            await modal.fillDisplayName(`Attr Banner Text ${suffix}`);
            await page.getByLabel(note.name, {exact: true}).fill('HANDLE WITH CARE');

            await modal.create();
            await expect(modal.container).not.toBeVisible();

            // A text attribute has no options, so the stored string is the banner.
            await expect(page.getByTestId('channel_banner_text')).toContainText('HANDLE WITH CARE');
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });

    /**
     * @objective Verify a user without the setter tier sees values but no editing affordance.
     */
    test('hides editing from a user without the setter tier', async ({pw}) => {
        await pw.ensureFeatureFlag({ChannelAttributes: true, ChannelAttributesRequired: true});
        await pw.skipIfNoLicense();
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeAttributes(adminClient);
            await assertNoForeignRequiredAttributes(adminClient);

            // admin tier resolves to manage_channel_roles, which a member lacks.
            const adminOnly = await createAttribute(adminClient, attributeName('admin_tier', suffix), {
                options: ['SET'],
                actions: [DISPLAY_LABEL_INFO],
                permissionValues: 'admin',
            });
            created.push(adminOnly);

            const channel = await adminClient.createChannel({
                team_id: team.id,
                name: `attr-tier-${suffix}`,
                display_name: `Attr Tier ${suffix}`,
                type: 'O',
            } as Parameters<typeof adminClient.createChannel>[0]);
            await adminClient.addToChannel(user.id, channel.id);
            await setChannelValue(adminClient, channel.id, adminOnly, optionId(adminOnly, 'SET'));

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await page.locator('#channel-info-btn').click();

            await expect(page.getByTestId(`channelInfoAttributeRow-${adminOnly.name}`)).toContainText('SET');
            await expect(page.getByTestId(`channelInfoAttributeEdit-${adminOnly.name}`)).toHaveCount(0);

            // Asserted per attribute rather than on the button as a whole: the button
            // is shared, so any other attribute this user *can* set would keep it on
            // screen and say nothing about this one.
            const addButton = page.getByTestId('channelInfoAddAttributeButton');
            if (await addButton.count()) {
                await addButton.click();
                await expect(page.getByTestId(`channelInfoAddAttribute-${adminOnly.name}`)).toHaveCount(0);
            }
        } finally {
            await deleteAttributes(adminClient, created);
        }
    });
});
