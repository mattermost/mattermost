// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {ChannelAttributeLabels, ChannelsPost, components} from '@/ui/components';

export default class ThreadsPage {
    readonly page: Page;

    readonly threadsList;

    readonly noThreadSelected;

    readonly threadPane;

    readonly followButton;

    readonly attributes: ChannelAttributeLabels;

    readonly threadItems;
    readonly threadItemActivity;
    readonly threadItemUnreadDot;
    readonly threadItemAvatars;
    readonly threadItemAvatarButtons;
    readonly threadList;
    readonly threadListGuidance;
    readonly unreadsTab;
    readonly unreadsTabDot;
    readonly markAllAsReadButton;
    readonly markAllAsReadModal;
    readonly noResultsTitle;
    readonly noResultsHolder;
    readonly catchUpText;
    readonly replyBox;
    readonly globalThreads;
    readonly fileCardName;
    readonly fileCardImage;
    readonly fileCardAttachment;

    constructor(page: Page) {
        this.page = page;

        this.threadsList = page.locator('#threads-list');

        this.noThreadSelected = page.getByTestId('no-results-title').filter({
            hasText: /Looks like you’re all caught up|Catch up on your threads/,
        });

        this.threadPane = page.locator('#thread-pane-container');

        this.threadItems = this.threadsList.getByRole('link', {name: /^Thread by/});
        this.threadItemActivity = this.threadItems.locator('.activity');
        this.threadItemUnreadDot = this.threadItems.locator('.dot-unreads');
        this.threadItemAvatars = this.threadItems.locator('.Avatar');
        this.threadItemAvatarButtons = this.threadItems.locator('.activity .Avatars button');
        this.threadList = page.locator('.ThreadList');
        this.threadListGuidance = this.threadList.locator('.no-results__wrapper');
        this.unreadsTab = this.threadList.getByRole('tab', {name: /Unreads/});
        this.unreadsTabDot = page.locator('#threads-list-unread-button .dot');
        this.markAllAsReadButton = page.locator('#threads-list__mark-all-as-read');
        this.markAllAsReadModal = new components.MarkAllThreadsAsReadModal(page);
        this.noResultsTitle = page.getByTestId('no-results-title');
        this.noResultsHolder = page.locator('.no-results__holder');
        this.catchUpText = page.getByText('Catch up on your threads');
        this.replyBox = page.locator('#reply_textbox');
        this.globalThreads = page.locator('.GlobalThreads');
        this.fileCardName = page.locator('.file_card__name');
        this.fileCardImage = page.locator('.file_card__image.post-image.small');
        this.fileCardAttachment = page.locator('.file_card__attachment');
        this.followButton = this.threadPane.locator('.FollowButton');

        // The thread header merges the info and header chip slots into one row.
        this.attributes = new ChannelAttributeLabels(
            this.threadPane.getByTestId('channelAttributeLabels-info-header'),
            'info-header',
        );
    }

    async goto(teamName: string) {
        await this.page.goto(`/${teamName}/threads`);
    }

    async reload() {
        await this.page.reload();
    }

    /**
     * A post of the thread open in the thread pane, by its post id.
     */
    postById(id: string) {
        return this.page.locator(`#rhsPost_${id}`);
    }

    /**
     * The message text of a post of the thread open in the thread pane, by its post id.
     */
    postMessageTextById(id: string) {
        return this.page.locator(`#rhsPostMessageText_${id}`);
    }

    /**
     * Scrolls the (virtualized) threads list to its end, which loads more threads.
     */
    async scrollThreadListToEnd() {
        await this.threadList.locator('.virtualized-thread-list').evaluate((el) => el.scrollTo(0, el.scrollHeight));
    }

    /**
     * The "end of the list" guidance text of the threads list.
     */
    get endOfListTitle() {
        return this.threadListGuidance.getByText('That’s the end of the list');
    }

    /**
     * The subtitle of the "end of the list" guidance, which names the search shortcut.
     */
    get searchHint() {
        return this.threadListGuidance.getByText('If you’re looking for older conversations, try searching with ');
    }

    /**
     * A key shown in the search hint of the "end of the list" guidance, such as the Shift key.
     */
    searchHintKey(key: string | RegExp) {
        return this.searchHint.getByText(key, typeof key === 'string' ? {exact: true} : undefined);
    }

    /**
     * Selects the next thread of the list with the down arrow key.
     */
    async selectNextThread() {
        await this.page.keyboard.press('ArrowDown');
    }

    /**
     * Selects the previous thread of the list with the up arrow key.
     */
    async selectPreviousThread() {
        await this.page.keyboard.press('ArrowUp');
    }

    /**
     * Types text with the keyboard into whatever has focus.
     */
    async typeText(text: string) {
        await this.page.keyboard.type(text);
    }

    async toBeVisible() {
        await expect(this.threadsList).toBeVisible();
    }

    async toHaveThreadSelected() {
        await expect(this.noThreadSelected).not.toBeAttached();
    }

    async selectThread(rootMessage: string) {
        await this.threadsList.getByText(rootMessage).click();
        await this.toHaveThreadSelected();
    }

    async toNotHaveThreadSelected() {
        await this.noThreadSelected.waitFor({state: 'visible'});
        await expect(this.noThreadSelected).toBeVisible();
    }

    async getLastPost() {
        const lastPost = this.page.getByTestId('rhsPostView').last();
        await lastPost.waitFor();
        return new ChannelsPost(lastPost);
    }
}
