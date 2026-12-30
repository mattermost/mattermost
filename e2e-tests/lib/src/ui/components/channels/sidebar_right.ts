// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import ChannelBanner from './channel_banner';
import {ChannelAttributeLabels, ChannelInfoAttributes} from './channel_attributes';
import {getFileThumbnail} from './file_preview_modal';
import ChannelsPostCreate from './post_create';
import ChannelsPostEdit from './post_edit';
import ChannelsPost from './post';
import ScheduledPostIndicator from './scheduled_post_indicator';

export default class ChannelsSidebarRight {
    readonly container: Locator;

    readonly closeButton;
    readonly backButton;
    readonly expandButton;
    readonly collapseButton;
    readonly manageMembersButton;
    readonly addMembersButton;
    readonly manageLabel: Locator;
    readonly membersHeading: Locator;
    readonly postCreate;
    readonly rhsPostBody;
    readonly scheduledPostIndicator;
    readonly scheduledDraftChannelInfoMessage;
    readonly scheduledDraftSeeAllLink;
    readonly scheduledDraftChannelInfoMessageText;
    readonly editTextbox;
    readonly postEdit;
    readonly currentVersionEditedPosttext;
    readonly restorePreviousPostVersionIcon;
    readonly banner: ChannelBanner;
    readonly notificationSeparator;
    readonly mobileSearchInput;
    readonly title;
    readonly searchItemsContainer;
    readonly loadingSpinner;
    readonly followButton;
    readonly threadNotificationSeparator;
    readonly searchSuggestions;
    readonly fileDataNames;
    readonly filterButton;
    readonly noFilesFound;
    readonly fileDropTarget;
    readonly threadPanel;
    readonly threadPosts;
    readonly threadPanelOnlyVisibleNotice;
    readonly attributes: ChannelInfoAttributes;
    readonly threadAttributes: ChannelAttributeLabels;

    constructor(container: Locator) {
        this.container = container;

        this.threadPosts = container.getByTestId('rhsPostView');
        this.attributes = new ChannelInfoAttributes(container.getByTestId('channelInfoAttributes'));

        // The chips on the thread header, which merges the info and header slots.
        this.threadAttributes = new ChannelAttributeLabels(
            container.getByTestId('channelAttributeLabels-info-header'),
            'info-header',
        );

        const scheduledIndicator = container.getByTestId('scheduledPostIndicator');
        this.scheduledPostIndicator = new ScheduledPostIndicator(scheduledIndicator);
        this.scheduledDraftChannelInfoMessage = scheduledIndicator.locator('span');
        this.scheduledDraftSeeAllLink = scheduledIndicator.getByRole('link', {name: 'See all.'});
        this.scheduledDraftChannelInfoMessageText = scheduledIndicator.getByText(/Message scheduled for/);
        this.rhsPostBody = container.getByTestId('post-message-text');
        this.postCreate = new ChannelsPostCreate(container.getByTestId('comment-create'), true);
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.backButton = container.getByRole('button', {name: 'Back to channel'});
        this.expandButton = container.getByRole('button', {name: 'Expand Sidebar Icon'});
        this.collapseButton = container.getByRole('button', {name: 'Collapse Sidebar Icon'});

        // Member-management controls shown in the channel members list (RHS). Exact match, since member
        // avatar buttons are named after random usernames (e.g. "user6567add profile image").
        this.manageMembersButton = container.getByRole('button', {name: 'Manage'});
        this.addMembersButton = container.getByRole('button', {name: 'Add', exact: true});
        this.manageLabel = container.getByText('Manage', {exact: true});
        this.membersHeading = container.getByText('Members', {exact: true}).first();

        this.editTextbox = container.locator('#edit_textbox');
        this.postEdit = new ChannelsPostEdit(container.getByTestId('post-edit-container'));
        this.currentVersionEditedPosttext = (postID: any) => container.locator(`#rhsPostMessageText_${postID} p`);
        this.restorePreviousPostVersionIcon = container.locator(
            'button[aria-label="Select to restore an old message."]',
        );
        this.banner = new ChannelBanner(container.getByTestId('channel_banner_container'));
        this.notificationSeparator = container.locator('.NotificationSeparator');

        // Search input shown in the RHS when opened from the mobile/narrow-width channel header.
        this.mobileSearchInput = container.locator('#sbrSearchBox');

        // The heading of the panel, e.g. "Search Results" or "Recent Mentions"
        this.title = container.locator('.sidebar--right__title');

        // The files of a channel or search, listed in the RHS.
        this.followButton = container.locator('.FollowButton');
        this.threadNotificationSeparator = container.getByTestId('NotificationSeparator');
        this.loadingSpinner = container.locator('#loadingSpinner');
        this.searchSuggestions = container.page().getByRole('listbox');
        this.searchItemsContainer = container.locator('#search-items-container');
        this.fileDataNames = this.searchItemsContainer.locator('.fileDataName');
        this.filterButton = container.getByRole('button', {name: 'Filter'});
        this.noFilesFound = this.searchItemsContainer.getByText('No files found');
        this.fileDropTarget = container.page().locator('.ThreadViewer');

        // The RHS region while it shows a thread (its accessible name starts with "Thread")
        this.threadPanel = container.page().getByRole('region', {name: /Thread/});
        this.threadPanelOnlyVisibleNotice = this.threadPanel.getByText('(Only visible to you)', {exact: true});
    }

    /** The search result (or recent mention, pinned or saved post) row of the post with the given id. */
    searchResultPost(postId: string) {
        return new ChannelsPost(this.container.locator(`.post#searchResult_${postId}`));
    }

    /** Every member row of the channel members list (RHS), in the order displayed. */
    get memberLines(): Locator {
        return this.container.locator('[data-testid^="memberline-"]');
    }

    /** The member row of the channel members list (RHS) of the given user. */
    memberLine(userId: string): Locator {
        return this.container.getByTestId(`memberline-${userId}`);
    }

    /** The status badge of the given user's row in the members list. */
    memberStatusBadge(userId: string): Locator {
        return this.memberLine(userId).locator('.user-status-badge');
    }

    /** The role dropdown of the given user's row, shown in manage mode. */
    memberRoleChooser(userId: string): Locator {
        return this.memberLine(userId).getByTestId('rolechooser');
    }

    /** The "Remove from Channel" item of the opened role dropdown (renders in a portal outside the RHS). */
    get removeFromChannelItem(): Locator {
        return this.container.page().getByRole('menuitem', {name: 'Remove from Channel'});
    }

    /**
     * The member line of the channel members list for the given username.
     */
    memberLineOfUsername(username: string): Locator {
        return this.memberLines.filter({hasText: username});
    }

    /**
     * Locates the given text anywhere in the right-hand side, e.g. a message in the recent
     * mentions or saved messages list.
     */
    contentWithText(text: string): Locator {
        return this.container.getByText(text);
    }

    /**
     * An option of the open search autocomplete (for example a user after `from:`), found by its text.
     */
    searchSuggestionOption(text: string): Locator {
        return this.searchSuggestions.getByRole('option').filter({hasText: text});
    }

    /**
     * Picks a file type in the filter menu of the files list.
     */
    async filterFilesBy(option: string) {
        await this.filterButton.click();
        await this.container.page().getByRole('menuitem', {name: option, exact: true}).click();
    }

    /**
     * Locates the thumbnail of a posted file by its file name within the RHS.
     */
    fileThumbnail(fileName: string): Locator {
        return getFileThumbnail(this.container, fileName);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async expand() {
        await this.expandButton.click();
    }

    async collapse() {
        await this.collapseButton.click();
    }

    async postMessage(message: string) {
        await this.postCreate.postMessage(message);
    }

    /**
     * Returns the RHS post by post id
     * @param postId Just the ID without the prefix
     */
    postById(postId: string): Locator {
        return this.container.locator(`[id="rhsPost_${postId}"]`);
    }

    async getPostById(postId: string) {
        const post = this.postById(postId);
        await post.waitFor();
        return new ChannelsPost(post);
    }

    /**
     * Return the last post in the RHS
     */
    async getLastPost() {
        const post = this.threadPosts.last();
        await post.waitFor();
        return new ChannelsPost(post);
    }

    /** Text anywhere in the thread panel. */
    threadPanelText(text: string | RegExp) {
        return this.threadPanel.getByText(text);
    }

    /** The RHS thread row (root, reply or ephemeral) whose text matches. */
    getThreadPost(text: string | RegExp) {
        return new ChannelsPost(this.threadPosts.filter({hasText: text}));
    }

    /** The last RHS thread row whose text matches. */
    getLastThreadPost(text: string | RegExp) {
        return new ChannelsPost(this.threadPosts.filter({hasText: text}).last());
    }

    async getFirstPost() {
        const post = this.threadPosts.first();
        await post.waitFor();
        return new ChannelsPost(post);
    }

    /**
     * Closes the RHS
     */
    async close() {
        await this.closeButton.waitFor();
        await this.closeButton.click();

        await expect(this.container).not.toBeVisible();
    }

    /**
     * Closes the RHS in narrow/mobile view via the "Back to channel" button — the desktop "Close"
     * button is hidden (not the on-screen control) at this width.
     */
    async closeMobile() {
        await this.backButton.waitFor();
        await this.backButton.click();

        await expect(this.container).not.toBeVisible();
    }

    async toContainText(text: string, timeout?: number) {
        await expect(this.container).toContainText(text, {timeout});
    }

    async verifyCurrentVersionPostMessage(postID: string | null, postMessageContent: string) {
        expect(await this.currentVersionEditedPosttext(postID).textContent()).toBe(postMessageContent);
    }

    async restorePreviousPostVersion() {
        await this.restorePreviousPostVersionIcon.isVisible();
        await this.restorePreviousPostVersionIcon.click();
    }
}
