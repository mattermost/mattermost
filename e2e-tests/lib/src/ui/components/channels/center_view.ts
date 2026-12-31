// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import ChannelBanner from './channel_banner';
import {MissingRequiredAttributes} from './channel_attributes';
import ChannelsHeader from './header';
import ChannelsPostCreate from './post_create';
import ChannelsPostEdit from './post_edit';
import ChannelsPost from './post';
import PostMarkdownContent from './post_markdown_content';
import ScheduledPostIndicator from './scheduled_post_indicator';
import FlagPostConfirmationDialog from './flag_post_confirmation_dialog';
import ChannelToast from './channel_toast';

import {duration} from '@/util';
import {waitUntil} from '@/test_action';

export default class ChannelsCenterView {
    readonly container: Locator;
    readonly page: Page;

    readonly header;
    readonly postCreate;
    readonly scheduledDraftOptions;
    readonly scheduledPostIndicator;
    readonly postEdit;
    readonly editedPostIcon;
    readonly banner: ChannelBanner;
    /** The rendered markdown (mentions, links, emphasis) anywhere in the channel view. */
    readonly markdown: PostMarkdownContent;
    readonly autotranslationBadge;
    readonly flagPostConfirmationDialog;
    readonly notificationSeparator;
    readonly toast;
    readonly postViews;
    /** The message body of every post in the channel, in display order. */
    readonly postMessageBodies;
    readonly channelIntro;
    readonly channelIntroFirstButton;
    readonly postList;
    readonly firstPostContent;
    readonly fileDropTarget;
    readonly showMoreButton;
    readonly postAfterNotificationSeparator;
    readonly firstImageContainer;
    readonly imageLoadingIndicator;
    readonly postListContent;
    readonly archivedMessage: Locator;
    readonly missingRequiredAttributes: MissingRequiredAttributes;

    constructor(container: Locator, page: Page) {
        this.container = container;
        this.page = page;

        this.header = new ChannelsHeader(this.container.locator('#channel-header'));
        this.postCreate = new ChannelsPostCreate(container.getByTestId('post-create'));
        // Replaces the message box of an archived channel or of a DM with a deactivated user
        this.archivedMessage = page.locator('.channel-archived__message');
        this.scheduledDraftOptions = new ChannelsPostCreate(container.locator('#dropdown_send_post_options'));
        this.postEdit = new ChannelsPostEdit(container.getByTestId('post-edit-container'));
        this.scheduledPostIndicator = new ScheduledPostIndicator(container.getByTestId('scheduledPostIndicator'));
        this.editedPostIcon = (postID: string) => container.locator(`#postEdited_${postID}`);
        this.markdown = new PostMarkdownContent(container);
        this.banner = new ChannelBanner(container.getByTestId('channel_banner_container'));
        this.autotranslationBadge = container.getByTestId('autotranslation-badge');
        this.flagPostConfirmationDialog = new FlagPostConfirmationDialog(
            page.getByRole('dialog', {name: 'Quarantine for Review'}),
            page,
        );
        this.notificationSeparator = container.locator('.NotificationSeparator');
        this.toast = new ChannelToast(container);
        this.postViews = container.getByTestId('postView');
        this.postMessageBodies = container.getByTestId('post-message-text');
        this.postListContent = container.locator('#postListContent');
        this.channelIntro = container.locator('#channelIntro');
        this.postList = container.locator('.post-list__dynamic');
        this.firstPostContent = container.getByTestId('postContent').first();
        this.fileDropTarget = page.locator('.row.main');
        this.showMoreButton = page.locator('#showMoreButton').first();
        // The post row that follows the "New Messages" line.
        this.postAfterNotificationSeparator = this.notificationSeparator.locator(
            'xpath=../../../following-sibling::*[1]',
        );
        this.firstImageContainer = page.locator('.image-container').first();
        this.imageLoadingIndicator = this.firstImageContainer.locator('.image-loading__container');
        this.channelIntroFirstButton = this.channelIntro.getByRole('button').first();
        this.missingRequiredAttributes = new MissingRequiredAttributes(container);
    }

    /**
     * The first rendered hashtag link of the given hashtag (with its leading #).
     */
    hashtagLink(hashtag: string): Locator {
        return this.page.locator(`[data-hashtag="${hashtag}"]`).first();
    }

    /**
     * Opens the profile popover by clicking the given username in the post list.
     */
    async openUserPopover(username: string) {
        await this.page.locator('#postListContent').getByText(username, {exact: true}).first().click();
    }

    /**
     * The rendered message text of the last post.
     */
    get lastPostText(): Locator {
        return this.postViews.last().locator('.post-message__text');
    }

    /**
     * The extra spacing row above the post containing the text, shown around the "New Messages" line.
     */
    postRowPaddingTop(text: string) {
        return this.page.locator('.post-row__padding.top').filter({hasText: text});
    }

    /**
     * The extra spacing row below the post containing the text, shown around the "New Messages" line.
     */
    postRowPaddingBottom(text: string) {
        return this.page.locator('.post-row__padding.bottom').filter({hasText: text});
    }

    /**
     * Returns the datetime of the post time element with the given DOM id, or its text when it renders no <time>.
     */
    async getTimeStamp(id: string) {
        const time = this.page.locator(`#${id} time`);
        if ((await time.count()) > 0) {
            return (await time.first().getAttribute('datetime')) ?? '';
        }
        return ((await this.page.locator(`#${id}`).textContent()) ?? '').trim();
    }

    /**
     * Scrolls the post list up with the mouse wheel until the target is visible.
     */
    async scrollUpUntilVisible(target: Locator) {
        await this.page.locator('#post-list').hover();
        for (let i = 0; i < 12 && !(await target.isVisible()); i++) {
            await this.page.mouse.wheel(0, -600);
        }
        await expect(target).toBeVisible();
    }

    async toBeVisible() {
        // A signed-in user who belongs to many teams can sit on the loading screen
        // past the default expect timeout before channel_view mounts.
        await expect(this.container).toBeVisible({timeout: duration.ten_sec * 3});
        await this.postCreate.toBeVisible();
    }

    async postMessage(message: string, files?: string[]) {
        await this.postCreate.postMessage(message, files);
    }

    /**
     * Return the first post in the Center
     */
    async getFirstPost() {
        const firstPost = this.container.getByTestId('postView').first();
        await firstPost.waitFor();
        return new ChannelsPost(firstPost);
    }

    /** The header cell of a rendered markdown table, by its text. */
    markdownTableHeaderCell(text: string) {
        return this.page.locator('.markdown__table th').filter({hasText: text});
    }

    /** The scrollable wrapper (`.table-responsive`) around the markdown table that has this header cell. */
    markdownTableWrapper(headerText: string) {
        return this.markdownTableHeaderCell(headerText).locator(
            'xpath=ancestor::*[contains(@class,"table-responsive")][1]',
        );
    }

    /**
     * Return the last post in the Center
     */
    async getLastPost() {
        const lastPost = this.container.getByTestId('postView').last();
        await lastPost.waitFor();
        return new ChannelsPost(lastPost);
    }

    /** The heading ("Town Square") in the channel intro at the top of the channel. */
    channelIntroHeading(name: string): Locator {
        return this.channelIntro.getByRole('heading', {name});
    }

    /** All posts rendered by id (`post_<id>`), the element that wraps one post. */
    postItems(): Locator {
        return this.container.locator('[id^="post_"]');
    }

    /** The post item(s) whose text contains the given text. */
    postItemWithText(text: string): Locator {
        return this.postItems().filter({hasText: text});
    }

    /** The text node `text` inside any post item. */
    postItemText(text: string, exact?: boolean): Locator {
        return this.postItems().getByText(text, {exact});
    }

    /** The message text element (`#postMessageText_<id>`) of the last post of the channel view. */
    get lastPostMessageText(): Locator {
        return this.container.locator('[id^="postMessageText_"]').last();
    }

    /**
     * The avatar images of the channel intro and of the posts of the given user, whose alt text is
     * "<username> profile image".
     */
    profileAvatars(username: string): Locator {
        return this.page.locator(
            `#channelIntro .profile-icon > img.Avatar, img.Avatar[alt="${username} profile image"]`,
        );
    }

    /** The `postView` element(s) whose text contains the given text. */
    postViewWithText(text: string | RegExp): Locator {
        return this.postViews.filter({hasText: text});
    }

    /** Moves the mouse to the page's corner, away from any hover target (e.g. to avoid opening a submenu). */
    async moveMouseAway() {
        await this.page.mouse.move(0, 0);
    }

    /**
     * Return the Center post whose body contains the given text.
     */
    /** Scrolls the post list to its top, retrying until the scroll position is really 0. */
    async scrollToTopUntilSettled() {
        await expect(async () => {
            await this.postList.evaluate((element: HTMLElement) => element.scrollTo({top: 0}));
            expect(await this.postList.evaluate((element: HTMLElement) => element.scrollTop)).toBe(0);
        }).toPass();
    }

    /** Scrolls the post list to its top once. */
    async scrollToTop() {
        await this.postList.evaluate((element: HTMLElement) => element.scrollTo({top: 0}));
    }

    /** The post wrapper of the `postView` whose text matches; `last` picks the last match instead of requiring one. */
    getPostView(text: string, last = false) {
        const posts = this.postViewWithText(text);
        return new ChannelsPost(last ? posts.last() : posts);
    }

    /** Any element in the channel view whose text matches. */
    messageText(text: string, exact = true) {
        return this.container.getByText(text, {exact});
    }

    async getPostByText(text: string) {
        const post = this.container.getByTestId('postView').filter({hasText: text}).last();
        await expect(post).toBeVisible();
        return new ChannelsPost(post);
    }

    /**
     * Return the concealed BoR post, pinned by post id so the locator survives reveal.
     */
    async getConcealedBorPost() {
        const placeholder = this.container.getByTestId(/^burn-on-read-concealed-/).last();
        await expect(placeholder).toBeVisible();
        const testId = await placeholder.getAttribute('data-testid');
        return this.getPostById((testId || '').replace('burn-on-read-concealed-', ''));
    }

    /**
     * Return the ID of the last post in the Center
     */
    async getLastPostID() {
        const lastPost = await this.getLastPost();
        return lastPost.getId();
    }

    /**
     * Return the Nth post in the Center from the top
     * @param index
     * @returns
     */
    async getNthPost(index: number) {
        const nthPost = this.container.getByTestId('postView').nth(index);
        await nthPost.waitFor();
        return new ChannelsPost(nthPost);
    }

    /**
     * Returns the Center post by post's id
     * @param postId Just the ID without the prefix
     * Note: Handles both simple posts (post_id) and combined posts (post_id:timestamp)
     */
    postById(id: string) {
        // Match either exact ID or ID with timestamp suffix (for combined posts)
        // Use CSS selector that matches: post_id OR post_id:*
        return this.container.locator(`[id="post_${id}"], [id^="post_${id}:"]`).first();
    }

    async getPostById(id: string) {
        const postById = this.postById(id);
        await postById.waitFor();
        return new ChannelsPost(postById);
    }

    async waitUntilLastPostContains(text: string, timeout = duration.ten_sec) {
        await waitUntil(
            async () => {
                const post = await this.getLastPost();
                const content = await post.container.textContent();
                return content?.includes(text);
            },
            {timeout},
        );
    }

    async waitUntilPostWithIdContains(id: string, text: string, timeout = duration.ten_sec) {
        // A single retrying assertion, rather than polling around getPostById(): that helper waits
        // on the locator itself, so a post that has not rendered yet consumes the whole budget in
        // one iteration and the outer timeout reports nothing about what the post actually held.
        await expect(this.postById(id)).toContainText(text, {timeout});
    }

    async toHaveNewMessagesSeparator() {
        await expect(this.notificationSeparator).toBeVisible();
        await expect(this.notificationSeparator).toContainText('New Messages');
    }

    async clickOnLastEditedPost(postID: string | null) {
        if (postID) {
            await this.editedPostIcon(postID).click();
        }
    }
}
