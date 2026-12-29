// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {expect, setupFileServer, test, sendIncomingWebhook} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

const tag = ['@integrations', '@incoming_webhook'];

let wideImageUrl: string;
let tallImageUrl: string;
let iconUrl: string;
let thumbUrl: string;
let fileServerHostname: string;
setupFileServer().then((serverUrl) => {
    wideImageUrl = `${serverUrl}/image-1200x300.jpg`;
    tallImageUrl = `${serverUrl}/image-600x1200.jpg`;
    iconUrl = `${serverUrl}/mattermost-icon.png`;
    thumbUrl = `${serverUrl}/image-60x60.jpg`;
    fileServerHostname = new URL(serverUrl).hostname;
});

const slackFields = (short: boolean | string = true) => [
    {
        short: false,
        title: 'Area',
        value: "Testing with a very long piece of text that will take up the whole width of the table (stopping short of the space where the thumbnail image is displayed). This is one more sentence to really make it a long field, and let's add a taco emoji :taco:.",
    },
    {short: true, title: 'Iteration', value: 'Testing'},
    {short: true, title: 'State', value: 'New'},
    {short: false, title: 'Reason', value: 'New defect reported'},
    {
        short: false,
        title: 'Random field',
        value: 'This is a field which is not marked as short so it should be rendered on a separate row',
    },
    {short: true, title: 'Short 1', value: 'Short field'},
    {short, title: 'Short 2', value: 'Another one'},
    {short: true, title: 'Field with link', value: '<http://example.com|Link>'},
];

const slackAttachment = (overrides: Record<string, unknown>, short: boolean | string = true) => ({
    type: 'slack_attachment',
    color: '#7CD197',
    fields: slackFields(short),
    mrkdwn_in: ['pretext'],
    thumb_url: thumbUrl,
    title: 'A slack attachment',
    title_link: 'https://www.google.com',
    ...overrides,
});

const actionsAttachment = {
    pretext: 'This is the attachment pretext.',
    text: 'This is the attachment text.',
    actions: [
        {
            name: 'Select an option...',
            integration: {url: 'http://127.0.0.1:7357/action_options', context: {action: 'do_something'}},
            type: 'select',
            data_source: 'channels',
        },
        {
            name: 'Select an option...',
            integration: {url: 'http://127.0.0.1:7357/action_options', context: {action: 'do_something'}},
            type: 'select',
            options: [
                {text: 'Option1', value: 'opt1'},
                {text: 'Option2', value: 'opt2'},
                {text: 'Option3', value: 'opt3'},
            ],
        },
        {
            name: 'Ephemeral Message',
            integration: {url: 'http://127.0.0.1:7357', context: {action: 'do_something_ephemeral'}},
        },
        {name: 'Update', integration: {url: 'http://127.0.0.1:7357', context: {action: 'do_something_update'}}},
    ],
};

let restoreConfig: () => Promise<void>;
let hookId: string;
let channel: Channel;
let sysadmin: UserProfile;
let channelsPage: ChannelsPage;
let offTopicUrl: string;

function postHook(payload: Record<string, unknown>) {
    return sendIncomingWebhook(hookId, payload);
}

test.describe('Incoming webhook Slack formatting', () => {
    test.beforeEach(async ({pw}) => {
        // # Render attachments with the legacy attachment components, which these assertions target
        await pw.ensureFeatureFlag('MmBlocksEnabled', false);

        const {adminClient, adminUser, team} = await pw.initSetup();
        const patch = await adminClient.patchConfig({
            ServiceSettings: {
                EnablePostUsernameOverride: true,
                EnablePostIconOverride: true,
                AllowedUntrustedInternalConnections: fileServerHostname,
            },
        });
        restoreConfig = patch.restore;

        // # Create a channel and an unlocked incoming webhook
        channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'slack-format', displayName: 'Slack Format', unique: true}),
        );
        const hook = await adminClient.createIncomingWebhook({
            channel_id: channel.id,
            channel_locked: false,
            description: 'Incoming webhook - basic formatting',
            display_name: 'basic-formatting',
        });
        hookId = hook.id;
        sysadmin = adminUser!;
        offTopicUrl = `/${team.name}/channels/off-topic`;

        // # Log in as the sysadmin and visit the channel
        const loggedIn = await pw.testBrowser.login(adminUser!);
        channelsPage = loggedIn.channelsPage;
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
    });

    test.afterEach(async () => {
        await restoreConfig();
    });

    /**
     * @objective Verify an incoming webhook with only an image attachment and fallback text renders text and image.
     */
    test('MM-T626 Incoming webhook is only image and fallback text - first payload', {tag}, async () => {
        const text = 'MM-T626-1';
        const imageSrc = wideImageUrl;

        // # Post the webhook payload
        await postHook({text, attachments: [{fallback: 'fallback text', image_url: wideImageUrl}]});

        // * The post shows the text and the attachment image
        const post = await channelsPage.centerView.getPostByText(text);
        await expect(post.container.locator('.post-message__text')).toHaveText(text);
        await expect(post.container.locator('.attachment__image')).toHaveAttribute('src', imageSrc);
    });

    /**
     * @objective Verify an incoming webhook posted to off-topic with username and icon override renders text and image.
     */
    test('MM-T626 Incoming webhook is only image and fallback text - second payload', {tag}, async () => {
        const text = 'MM-T626-2';
        const imageSrc = wideImageUrl;

        // # Post the webhook payload to off-topic and visit it
        await postHook({
            channel: 'off-topic',
            text,
            username: 'new_username',
            attachments: [{fallback: 'fallback text', image_url: wideImageUrl}],
            icon_url: iconUrl,
        });
        await channelsPage.page.goto(offTopicUrl);

        // * The post shows the text and the attachment image
        const post = await channelsPage.centerView.getPostByText(text);
        await expect(post.container.locator('.post-message__text')).toHaveText(text);
        await expect(post.container.locator('.attachment__image')).toHaveAttribute('src', imageSrc);
    });

    for (const {name, text, getUrl, width, height} of [
        {name: 'wide image', text: 'MM-T627-wide', getUrl: () => wideImageUrl, width: 1200, height: 300},
        {name: 'tall image', text: 'MM-T627-tall', getUrl: () => tallImageUrl, width: 600, height: 1200},
    ]) {
        /**
         * @objective Verify images with wide and tall aspect ratios keep their aspect ratio when rendered.
         */
        test(`MM-T627 Images with tall and wide aspect ratios appear correctly - ${name}`, {tag}, async () => {
            // # Post the webhook payload with an image attachment
            await postHook({text, attachments: [{image_url: getUrl()}]});

            const post = await channelsPage.centerView.getPostByText(text);
            await expect(post.container.locator('.post-message__text')).toHaveText(text);

            // * The image is rendered with the original aspect ratio
            const image = post.container.locator('img.attachment__image');
            await expect(image).toBeVisible();
            await expect
                .poll(async () => {
                    const box = await image.boundingBox();
                    return box ? box.width / box.height : 0;
                })
                .toBeCloseTo(width / height, 1);
        });
    }

    /**
     * @objective Verify incoming webhooks support Slack-style @here and @channel mentions.
     */
    test('MM-T628 Incoming webhook supports Slack-style mentions', {tag}, async () => {
        const id = 'MM-T628';

        // # Post a webhook with Slack-style mentions
        await postHook({
            channel: channel.name,
            username: 'new_username',
            text: `${id}: <!here> <!channel>`,
            icon_url: iconUrl,
        });

        // * Both mentions are rendered as highlighted mentions
        const post = await channelsPage.centerView.getPostByText(id);
        const mentions = post.container.locator('.post-message__text .mention--highlight');
        await expect(mentions.nth(0)).toHaveText('@here');
        await expect(mentions.nth(1)).toHaveText('@channel');
    });

    /**
     * @objective Verify a Slack attachment with a mention in the pretext is rendered and counts as an unread mention.
     */
    test('MM-T629 Incoming webhook with Slack attachment, mention in `pretext`', {tag}, async () => {
        const id = 'MM-T629';

        // # Leave the channel view and post the webhook
        await channelsPage.page.goto(offTopicUrl);
        await postHook({
            channel: channel.name,
            attachments: [
                slackAttachment({
                    pretext: `${id} <@${sysadmin.id}> Some text here to look at (verify eyes emoji) :eyes:`,
                    text: 'This is the text of the attachment. There should be a small Jenkins thumbnail off to the right.',
                }),
            ],
        });

        // * The channel shows one unread mention
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');
        await channelsPage.sidebarLeft.item(channel.name).click();

        // * The attachment renders the mention, emoji, title link, fields and thumbnail
        const post = await channelsPage.centerView.getPostByText(id);
        const pretext = post.container.locator('.attachment__thumb-pretext');
        await expect(pretext).toContainText(id);
        await expect(pretext.locator('span.mention-link')).toHaveText(`@${sysadmin.username}`);
        await expect(pretext.locator('span[data-emoticon="eyes"]')).toBeVisible();
        await expect(post.container.locator('a.attachment__title-link[href="https://www.google.com"]')).toHaveText(
            'A slack attachment',
        );
        await expect(
            post.container.locator('.attachment-field a.markdown__link[href="http://example.com"]'),
        ).toHaveText('Link');
        await expect(post.container.locator('.attachment-field span[data-emoticon="taco"]')).toBeVisible();
        await expect(post.container.locator('.attachment__thumb-container .file-preview__button img')).toBeVisible();
    });

    /**
     * @objective Verify a Slack attachment with a mention in the attachment text is rendered and counts as an unread mention.
     */
    test('MM-T630 Incoming webhook with Slack attachment, mention in attachment `text`', {tag}, async () => {
        const id = 'MM-T630';

        // # Leave the channel view and post the webhook
        await channelsPage.page.goto(offTopicUrl);
        await postHook({
            channel: channel.name,
            attachments: [
                slackAttachment({
                    pretext: `${id} Some text here to look at (verify eyes emoji) :eyes:`,
                    text: `This is the text of the attachment. <@${sysadmin.id}>, There should be a small Jenkins thumbnail off to the right.`,
                }),
            ],
        });

        // * The channel shows one unread mention
        await expect(channelsPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');
        await channelsPage.sidebarLeft.item(channel.name).click();

        // * The attachment renders the mention, emoji, title link, fields and thumbnail
        const post = await channelsPage.centerView.getPostByText(id);
        await expect(post.container.locator('.attachment__thumb-pretext')).toContainText(id);
        await expect(post.container.locator('.attachment__thumb-pretext span[data-emoticon="eyes"]')).toBeVisible();
        await expect(
            post.container.locator('.attachment__body .post-message__text-container span.mention-link'),
        ).toHaveText(`@${sysadmin.username}`);
        await expect(post.container.locator('a.attachment__title-link[href="https://www.google.com"]')).toHaveText(
            'A slack attachment',
        );
        await expect(
            post.container.locator('.attachment-field a.markdown__link[href="http://example.com"]'),
        ).toHaveText('Link');
        await expect(post.container.locator('.attachment-field span[data-emoticon="taco"]')).toBeVisible();
        await expect(post.container.locator('.attachment__thumb-container .file-preview__button img')).toBeVisible();
    });

    for (const {short, shouldShowShort, desc} of [
        {short: true, shouldShowShort: true, desc: 'true boolean'},
        {short: false, shouldShowShort: false, desc: 'false boolean'},
        {short: 'true', shouldShowShort: true, desc: 'true string'},
        {short: 'false', shouldShowShort: false, desc: 'false string'},
    ]) {
        /**
         * @objective Verify the attachment field "short" value accepts booleans and quoted strings for true and false.
         */
        test(
            `MM-T631 Short field in payload can accept strings text in quotes for true and false - ${desc}`,
            {tag},
            async () => {
                const currentID = `MM-T631 - ${desc}`;

                // # Post a Slack attachment with the given short value for the "Short 2" field
                await postHook({
                    channel: channel.name,
                    attachments: [
                        slackAttachment(
                            {
                                pretext: 'Some text here to look at (verify eyes emoji) :eyes:',
                                text: `${currentID} ${short} This is the text of the attachment. <@${sysadmin.id}>, there should be a small Jenkins thumbnail off to the right.`,
                            },
                            short,
                        ),
                    ],
                });

                const post = await channelsPage.centerView.getPostByText(currentID);
                await expect(post.container.locator('.attachment__body .post-message__text-container p')).toContainText(
                    currentID,
                );

                // * "Short 2" shares a table row with "Short 1" only when short is true
                const short2Table = post.container
                    .locator('table')
                    .filter({has: channelsPage.page.getByRole('columnheader', {name: 'Short 2', exact: true})});
                await expect(short2Table.getByRole('cell', {name: 'Another one'})).toBeVisible();
                await expect(short2Table.getByRole('columnheader', {name: 'Short 1', exact: true})).toHaveCount(
                    shouldShowShort ? 1 : 0,
                );
            },
        );
    }

    /**
     * @objective Verify Slack compatibility handling does not alter special characters in the message.
     */
    test("MM-T632 Slack compatibility code shouldn't mess up characters", {tag}, async () => {
        const text = 'MM-T632 <>|<>|';

        // # Post a webhook with special characters
        await postHook({channel: channel.name, text});

        // * The text is rendered unchanged
        const post = await channelsPage.centerView.getPostByText('MM-T632');
        await expect(post.container.locator('.post__body p')).toHaveText(text);
    });

    for (const id of [
        'MM-T634 Action buttons in Slack-style attachment post',
        'MM-T635 Initial selection on post action dropdown',
    ]) {
        /**
         * @objective Verify a Slack-style attachment renders its select menus and action buttons.
         */
        test(id, {tag}, async () => {
            const shortId = id.split(' ')[0];

            // # Post a webhook with select menus and action buttons
            await postHook({text: shortId, attachments: [actionsAttachment]});

            const post = await channelsPage.centerView.getPostByText(shortId);
            await expect(post.container.locator('.post-message__text')).toHaveText(shortId);

            // * Two select menus with placeholders and two action buttons are rendered
            const selectors = post.container.getByTestId('autoCompleteSelector');
            await expect(selectors).toHaveCount(2);
            await expect(selectors.nth(0).locator('input')).toHaveAttribute('placeholder', 'Select an option...');
            await expect(selectors.nth(1).locator('input')).toHaveAttribute('placeholder', 'Select an option...');

            const ephemeral = post.container.getByRole('button', {name: 'Ephemeral Message', exact: true});
            await expect(ephemeral).toBeVisible();
            await expect(ephemeral).toHaveAttribute('data-action-id', /.+/);
            const update = post.container.getByRole('button', {name: 'Update', exact: true});
            await expect(update).toBeVisible();
            await expect(update).toHaveAttribute('data-action-id', /.+/);
        });
    }
});
