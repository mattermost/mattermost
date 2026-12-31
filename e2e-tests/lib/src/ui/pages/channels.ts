// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';
import {waitUntil} from 'async-wait-until';

import type {
    ChannelNotificationPreferencesModal,
    ChannelsPost,
    SettingsModal,
    TeamSettingsModal,
    InvitePeopleModal,
    MembersInvitedModal,
    PostAttributes,
} from '@/ui/components';
import {
    BrowseChannelsModal,
    ChannelsCenterView,
    ChannelSettingsModal,
    CreateTeamForm,
    NewChannelModal,
    components,
    ChannelsSidebarLeft,
} from '@/ui/components';
import AnnouncementBar from '@/ui/components/announcement_bar';
import ConfirmModal from '@/ui/components/confirm_modal';
import OfflineStatusModal from '@/ui/components/channels/offline_status_modal';
import LandingLoginPage from '@/ui/pages/landing_login';
import SelectTeamPage from '@/ui/pages/select_team';
import {duration} from '@/util';

export default class ChannelsPage {
    readonly channels = 'Channels';

    readonly page: Page;

    readonly globalHeader;
    readonly mobileNavbar;
    readonly mobileSidebarMenu;
    readonly announcementBar;
    readonly announcement: AnnouncementBar;
    readonly searchBox;
    readonly centerView;
    readonly sidebarLeft;
    readonly accessibility;
    readonly sidebarRight;
    readonly teamSidebar;
    readonly onboardingTaskList;
    readonly appContent;
    readonly rootElement;
    readonly removedFromChannelButton;
    readonly appBar;
    readonly userProfilePopover;
    readonly messagePriority;

    readonly channelSettingsModal;
    readonly channelNotificationPreferencesModal;
    readonly editChannelHeaderModal;
    readonly createTeamForm;
    readonly deletePostModal;
    readonly findChannelsModal;
    readonly newChannelModal;
    readonly browseChannelsModal;
    readonly directChannelsModal;
    readonly keyboardShortcutsModal;
    readonly imagePreviewModal;
    public invitePeopleModal: InvitePeopleModal | undefined;
    public membersInvitedModal: MembersInvitedModal | undefined;
    readonly profileModal;
    readonly settingsModal;
    readonly teamSettingsModal;
    readonly scheduledDraftModal;
    readonly scheduleMessageModal;
    readonly burnOnReadConfirmationModal;
    readonly searchResultsPanel;
    readonly marketplaceModal;
    readonly channelBookmarksBar;
    readonly bookmarkCreateModal;
    readonly userGroupsModal;
    readonly leaveTeamModal;
    readonly selectTeamPage;
    readonly showTranslationDialog;
    readonly archivedChannelMessage;
    readonly unarchiveChannelModal;
    readonly convertGmModal;
    readonly addGroupsToChannelModal;
    readonly switchProductMenu;
    readonly appsModal;

    readonly postContainer;
    readonly channelMenu;
    readonly postDotMenu;
    readonly postReminderMenu;
    readonly userAccountMenu;
    readonly teamMenu;
    readonly invitationModal;
    readonly channelNotFound;
    readonly teamMembersModal;
    readonly demoPluginLinkTooltip;
    readonly customStatusModal;
    readonly dndModal;
    readonly tooltip;
    readonly filePreviewModal;
    readonly addUserToChannelModal;
    readonly fileThumbnails;

    readonly emojiGifPickerPopup;
    readonly reactionEmojiPicker;
    readonly scheduleMessageMenu;

    readonly confirmModal: ConfirmModal;
    readonly offlineStatusModal: OfflineStatusModal;
    readonly postAttributes: PostAttributes;

    constructor(page: Page) {
        this.page = page;

        // The main areas of the app
        this.globalHeader = new components.GlobalHeader(this, page.locator('#global-header'));
        this.mobileNavbar = new components.ChannelsMobileNavbar(page.locator('#navbar'));
        this.mobileSidebarMenu = new components.MobileSidebarMenu(page);
        this.searchBox = new components.SearchBox(page.locator('#searchBox'));
        this.centerView = new ChannelsCenterView(page.getByTestId('channel_view'), page);
        this.sidebarLeft = new ChannelsSidebarLeft(page.locator('#SidebarContainer'));
        this.accessibility = new components.ChannelsAccessibility(page);
        this.sidebarRight = new components.ChannelsSidebarRight(page.locator('#sidebar-right'));
        this.appBar = new components.ChannelsAppBar(page.getByTestId('app-bar'));
        this.teamSidebar = new components.ChannelsTeamSidebar(page.locator('#teamSidebarWrapper'));
        this.onboardingTaskList = new components.OnboardingTaskList(page.locator('body'));
        this.appContent = page.locator('#app-content');
        this.rootElement = page.locator(':root');
        this.removedFromChannelButton = page.locator('#removedChannelBtn');
        this.confirmModal = ConfirmModal.onPage(page);
        this.offlineStatusModal = new OfflineStatusModal(page);
        this.postAttributes = new components.PostAttributes(page);
        this.messagePriority = new components.MessagePriority(page.locator('body'));
        this.announcementBar = page.locator('.announcement-bar');
        this.announcement = new AnnouncementBar(this.announcementBar);

        // Modals
        this.channelSettingsModal = new ChannelSettingsModal(page.getByRole('dialog', {name: 'Channel Settings'}));
        this.channelNotificationPreferencesModal = new components.ChannelNotificationPreferencesModal(
            page.getByRole('dialog', {name: 'Notification Preferences'}),
        );
        this.editChannelHeaderModal = new components.EditChannelHeaderModal(
            page.getByRole('dialog', {name: /Edit Header/}),
        );
        this.keyboardShortcutsModal = page.getByRole('dialog', {name: /Keyboard shortcuts/});
        this.imagePreviewModal = new components.ImagePreviewModal(
            page.getByRole('dialog').filter({has: page.getByAltText('preview url image')}),
        );
        this.createTeamForm = new CreateTeamForm(page.getByTestId('create-team-form'));
        this.deletePostModal = new components.DeletePostModal(page.locator('#deletePostModal'));
        this.findChannelsModal = new components.FindChannelsModal(page.getByRole('dialog', {name: 'Find Channels'}));
        this.newChannelModal = new NewChannelModal(page.getByRole('dialog', {name: 'Create a new channel'}));
        this.browseChannelsModal = new BrowseChannelsModal(page.getByRole('dialog', {name: 'Browse Channels'}));
        this.directChannelsModal = new components.DirectChannelsModal(
            page.getByRole('dialog', {name: 'Direct Messages'}),
        );
        this.profileModal = new components.ProfileModal(page.getByRole('dialog', {name: 'Profile'}));
        this.settingsModal = new components.SettingsModal(page.getByRole('dialog', {name: 'Settings'}));
        this.teamSettingsModal = new components.TeamSettingsModal(page.getByRole('dialog', {name: 'Team Settings'}));
        this.burnOnReadConfirmationModal = new components.BurnOnReadConfirmationModal(
            page.getByRole('dialog').filter({hasText: /burn|delete/i}),
        );
        this.searchResultsPanel = new components.SearchResultsPanel(page.locator('#searchContainer'));
        this.marketplaceModal = new components.MarketplaceModal(page.getByRole('dialog', {name: 'App Marketplace'}));
        this.channelBookmarksBar = new components.ChannelBookmarksBar(page.getByTestId('channel-bookmarks-container'));
        this.bookmarkCreateModal = new components.ChannelBookmarksCreateModal(
            page.getByRole('dialog', {name: 'Add a bookmark'}),
        );
        this.userGroupsModal = new components.UserGroupsModal(page.locator('#userGroupsModal'));
        this.leaveTeamModal = new components.LeaveTeamModal(page.getByRole('dialog', {name: 'Leave the team?'}));
        this.appsModal = new components.InteractiveDialog(page);
        this.selectTeamPage = new SelectTeamPage(page);
        this.showTranslationDialog = new components.ShowTranslationDialog(
            page.getByRole('dialog').filter({hasText: 'Show Translation'}),
        );

        // Menus
        // The channel header dropdown menu's accessible name is "<channel> Channel Menu".
        this.channelMenu = new components.ChannelMenu(page.getByRole('menu', {name: /Channel Menu/i}));
        const postDotMenuName = /^(Post extra options|more)$/i;
        this.postDotMenu = new components.PostDotMenu(
            page.getByRole('menu', {name: postDotMenuName}),
            page.getByRole('menu', {name: postDotMenuName, includeHidden: true}),
        );
        this.postReminderMenu = new components.PostReminderMenu(page.getByRole('menu', {name: 'Set a reminder for:'}));
        this.userAccountMenu = new components.UserAccountMenu(page.locator('#userAccountMenu'));
        this.scheduleMessageMenu = new components.ScheduleMessageMenu(page.locator('#dropdown_send_post_options'));
        this.teamMenu = new components.TeamMenu(page.locator('#sidebarTeamMenu'));
        this.invitationModal = new components.InvitationModal(page.getByTestId('invitationModal'));
        this.channelNotFound = new components.ChannelNotFound(page);
        this.teamMembersModal = new components.TeamMembersModal(page.locator('#teamMembersModal'));
        this.demoPluginLinkTooltip = new components.DemoPluginLinkTooltip(page);
        this.customStatusModal = new components.CustomStatusModal(page, this.globalHeader.statusEmoji);
        this.dndModal = new components.DndModal(page);
        this.tooltip = page.getByRole('tooltip');
        this.filePreviewModal = new components.FilePreviewModal(page);
        this.addUserToChannelModal = new components.AddUserToChannelModal(page);
        this.fileThumbnails = page.getByLabel('file thumbnail');
        this.switchProductMenu = new components.SwitchProductMenu(page.locator('#switchProductMenu'));

        // Popovers
        this.emojiGifPickerPopup = new components.EmojiGifPicker(page.locator('#emojiGifPicker'));
        this.reactionEmojiPicker = new components.EmojiGifPicker(page.getByRole('dialog', {name: 'Emoji Picker'}));
        this.scheduledDraftModal = new components.ScheduledDraftModal(page.getByRole('dialog', {name: /scheduled/i}));
        this.scheduleMessageModal = new components.ScheduleMessageModal(
            page.getByRole('dialog', {name: 'Schedule message'}),
        );
        this.userProfilePopover = new components.UserProfilePopover(page.getByTestId('user-profile-popover'));

        // Posts
        this.postContainer = page.getByTestId('post-message-text');
        this.archivedChannelMessage = page.locator('#channelArchivedMessage');
        this.unarchiveChannelModal = new components.UnarchiveChannelModal(page.locator('#unarchiveChannelModal'));
        this.convertGmModal = new components.ConvertGmModal(page.locator('#convert-gm-to-channel-modal'));
        this.addGroupsToChannelModal = new components.AddGroupsToChannelModal(page.locator('#addGroupsToChannelModal'));
    }

    async toBeVisible() {
        await this.centerView.toBeVisible();
    }

    /**
     * `toNotContainText` verifies if the page does not contain the specified text.
     * @param text Text to be verified not in the page
     */
    async toNotContainText(text: string) {
        await expect(this.page.locator('body')).not.toContainText(text);
    }

    async getLastPost() {
        return this.centerView.getLastPost();
    }

    async getInvitePeopleModal(teamDisplayName: string) {
        this.invitePeopleModal = new components.InvitePeopleModal(
            this.page.getByRole('dialog', {name: `Invite people to ${teamDisplayName}`}),
        );
        return this.invitePeopleModal;
    }

    getAddPeopleToChannelModal(channelDisplayName?: string) {
        return new components.AddPeopleToChannelModal(
            this.page.getByRole('dialog', {
                name: channelDisplayName ? `Add people to ${channelDisplayName}` : /Add people to/,
            }),
        );
    }

    getViewUserGroupModal(groupDisplayName: string) {
        return new components.ViewUserGroupModal(this.page.getByRole('dialog', {name: groupDisplayName, exact: true}));
    }

    getBookmarkEditModal() {
        return new components.ChannelBookmarksCreateModal(this.page.getByRole('dialog', {name: 'Edit bookmark'}));
    }

    async getMembersInvitedModal(teamDisplayName: string) {
        this.membersInvitedModal = new components.MembersInvitedModal(
            this.page.getByRole('dialog', {name: `invited to ${teamDisplayName}`}),
        );
        return this.membersInvitedModal;
    }

    async goto(teamName = '', channelName = '') {
        let channelsUrl = '/';
        if (teamName) {
            channelsUrl += `${teamName}`;
            if (channelName) {
                const prefix = channelName.startsWith('@') ? '/messages' : '/channels';
                channelsUrl += `${prefix}/${channelName}`;
            }
        }
        await this.page.goto(channelsUrl);

        return channelsUrl;
    }

    /** Dismisses the open menu, popover or modal with the Escape key. */
    async pressEscape() {
        await this.page.keyboard.press('Escape');
    }

    /**
     * Asserts the page favicon (first `link[rel=icon]`) is the default one. The server serves it by name from the
     * static images and optimizes it, so it is matched by name instead of by bytes.
     */
    async expectDefaultFavicon() {
        await expect(this.page.locator('link[rel=icon]').first()).toHaveAttribute(
            'href',
            /\/favicon-default-16x16\.png$/,
        );
    }

    /**
     * Asserts the page favicon (first `link[rel=icon]`) is the mentions one. The webapp bundles it under a hashed file
     * name, and the server optimizes it, so it is compared with the copy the server serves by name.
     */
    async expectMentionsFavicon() {
        const page = this.page;
        const reference = await page.request.get(
            new URL('/static/images/favicon/favicon-mentions-16x16.png', page.url()).toString(),
        );
        expect(reference.ok()).toBe(true);
        const expected = await reference.body();

        await expect
            .poll(async () => {
                const href = await page.locator('link[rel=icon]').first().getAttribute('href');
                if (!href) {
                    return false;
                }
                const response = await page.request.get(new URL(href, page.url()).toString());
                return response.ok() && expected.equals(await response.body());
            })
            .toBe(true);
    }

    /** The reaction buttons whose accessible name matches, anywhere on the page. */
    reactionButtons(name: string | RegExp) {
        return this.page.getByRole('button', {name});
    }

    async reload() {
        await this.page.reload();
    }

    /** Navigates to an absolute or app-relative URL that is not a team/channel route (e.g. a link taken from an email). */
    async gotoUrl(url: string) {
        await this.page.goto(url);
    }

    /** Opens a permalink and continues past the "View in App / View in Browser" landing page. */
    async openPermalinkInBrowser(permalink: string) {
        await this.page.goto(permalink);
        await new LandingLoginPage(this.page).viewInBrowserButton.click();
    }

    /** Text shown anywhere on the page (center or right-hand side), matched as a substring. */
    textOnPage(text: string) {
        return this.page.getByText(text);
    }

    /** A system or command-response message shown in the page, by its exact text. */
    messageWithText(text: string) {
        return this.page.getByText(text, {exact: true});
    }

    /** The message text of the post with the given id. */
    postMessageTextById(postId: string) {
        return this.page.locator(`#postMessageText_${postId}`);
    }

    /** The message text of the last post rendered on the page (center or RHS). */
    lastPostMessage() {
        return this.postContainer.last();
    }

    /** Text inside the last post's message. */
    lastPostMessageText(text: string) {
        return this.lastPostMessage().getByText(text);
    }

    /** The @mention links inside the last post's message. */
    lastPostMentionLinks() {
        return this.lastPostMessage().locator('.mention-link');
    }

    /**
     * Opens the permalink of a post.
     */
    async gotoPermalink(teamName: string, postId: string) {
        await this.page.goto(`/${teamName}/pl/${postId}`);
    }

    /**
     * Opens the quick channel switcher (Find Channels) with its keyboard shortcut.
     */
    async openQuickSwitcher() {
        await this.page.keyboard.press('ControlOrMeta+k');
        await this.findChannelsModal.toBeVisible();
        return this.findChannelsModal;
    }

    /**
     * Dismisses the modal that informs the user they were removed from the channel they were viewing.
     */
    async dismissRemovedFromChannelModal() {
        await this.removedFromChannelButton.click();
    }

    /**
     * Opens the Add Groups modal of the current channel from the channel header menu.
     */
    async openAddGroupsToChannelModal() {
        const channelMenu = await this.openChannelMenu();
        await channelMenu.addGroups.click();
        await this.addGroupsToChannelModal.toBeVisible();

        return this.addGroupsToChannelModal;
    }

    /**
     * Verifies the browser is on the direct or group message route of the given channel name.
     */
    async expectOnMessageChannel(channelName: string) {
        await expect(this.page).toHaveURL(new RegExp(`/messages/${channelName}`));
    }

    async expectOnTeamChannel(teamName: string, channelName = 'town-square') {
        const escapedTeam = teamName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        const escapedChannel = channelName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        await expect(this.page).toHaveURL(new RegExp(`/${escapedTeam}/channels/${escapedChannel}(?:/|\\?|#|$)`));

        // An archived channel has no composer, only its archived message
        await expect(this.centerView.postCreate.container.or(this.archivedChannelMessage)).toBeVisible({
            timeout: duration.ten_sec * 3,
        });
    }

    // Force the /messages route for group-message slugs that do not start with '@'.
    async gotoMessage(teamName: string, channelName: string) {
        const channelsUrl = `/${teamName}/messages/${channelName}`;
        await this.page.goto(channelsUrl);

        return channelsUrl;
    }

    /**
     * `postMessage` posts a message in the current channel
     * @param message Message to post
     * @param files Files to attach to the message
     */
    async postMessage(message: string, files?: string[]) {
        await this.centerView.postMessage(message, files);
    }

    async replyToLastPost(message: string) {
        const rootPost = await this.getLastPost();
        await rootPost.reply();

        const sidebarRight = this.sidebarRight;
        await sidebarRight.toBeVisible();
        await sidebarRight.postMessage('Replying to a thread');

        // * Verify the message has been sent
        await waitUntil(
            async () => {
                const post = await this.sidebarRight.getLastPost();
                const content = await post.container.textContent();

                return content?.includes(message);
            },
            {timeout: duration.ten_sec},
        );

        const lastPost = await sidebarRight.getLastPost();

        return {rootPost, sidebarRight, lastPost};
    }

    async openTeamSettings(): Promise<TeamSettingsModal> {
        await this.sidebarLeft.teamMenuButton.click();
        await this.page.getByText('Team settings').first().click();
        await this.teamSettingsModal.toBeVisible();

        return this.teamSettingsModal;
    }

    /**
     * Returns a confirm-modal page object scoped to the dialog with the given title (its accessible name).
     * @param title The modal's title text.
     * @param confirmLabel The confirm button label (defaults to "Confirm").
     */
    getConfirmModal(title: string, confirmLabel = 'Confirm') {
        return new components.GenericConfirmModal(this.page.getByRole('dialog', {name: title}), confirmLabel);
    }

    /**
     * Opens the channel header dropdown menu and returns it.
     */
    async openChannelMenu() {
        await this.centerView.header.openChannelMenu();
        await this.channelMenu.toBeVisible();

        return this.channelMenu;
    }

    /**
     * Archives the current channel via the channel header menu and confirms the
     * archive dialog. Waits for the archived-channel footer to appear.
     */
    async archiveChannel() {
        const channelMenu = await this.openChannelMenu();
        await channelMenu.archiveToggle.click();
        const confirm = this.page.locator('#deleteChannelModalDeleteButton');
        await expect(confirm).toBeVisible();
        await confirm.click();
        await expect(this.page.locator('#deleteChannelModal')).toBeHidden();
    }

    /**
     * Opens the Unarchive confirmation from the channel header menu. The menu
     * item's accessible name flips between "Archive Channel" and "Unarchive
     * Channel" depending on the channel's current state -- this only makes
     * sense to call while viewing an already-archived channel.
     */
    async openUnarchiveChannelModal() {
        const channelMenu = await this.openChannelMenu();
        await channelMenu.archiveToggle.click();
        await this.unarchiveChannelModal.toBeVisible();

        return this.unarchiveChannelModal;
    }

    /**
     * Opens the "Convert to Private Channel" dialog from a group message's header menu.
     */
    async openConvertGmModal() {
        const channelMenu = await this.openChannelMenu();
        await channelMenu.openConvertToPrivate();
        await this.convertGmModal.toBeVisible();

        return this.convertGmModal;
    }

    /**
     * Opens the search UI, runs a search for the given term, and waits for the
     * results panel to appear.
     */
    async searchFor(term: string) {
        await this.globalHeader.openSearch();
        await this.searchBox.toBeVisible();
        await this.searchBox.search(term);
        await this.searchResultsPanel.toBeVisible();
    }

    /**
     * Opens the search box, runs the query with Enter and waits for the results container.
     */
    async submitSearch(query: string) {
        await this.globalHeader.openSearch();
        await this.searchBox.clearIfPossible();
        await this.searchBox.searchInput.fill(query);
        await this.searchBox.searchInput.press('Enter');
        await expect(this.sidebarRight.searchItemsContainer).toBeVisible();
    }

    /**
     * Waits for a search result containing the text, re-running the search (the given query, or Enter in the open
     * search box) while it has not shown up, e.g. because indexing lags behind.
     */
    async expectSearchResult(text: string, query?: string, timeout = duration.half_min) {
        const result = this.searchResultsPanel.getResultByText(text);

        await expect(async () => {
            if (await result.isVisible({timeout: duration.one_sec}).catch(() => false)) {
                return;
            }

            if (query) {
                await this.submitSearch(query);
            } else {
                await this.searchBox.searchInput.press('Enter');
            }
            await expect(result).toBeVisible({timeout: duration.one_sec * 5});
        }).toPass({timeout});
    }

    /**
     * Opens the post's dot menu and pins the post to its channel.
     */
    async pinPost(post: ChannelsPost) {
        await post.hover();
        await post.postMenu.openDotMenu();
        await this.postDotMenu.pinToChannelMenuItem.click();
    }

    /**
     * Opens the post's dot menu and unpins the post from its channel.
     */
    async unpinPost(post: ChannelsPost) {
        await post.hover();
        await post.postMenu.openDotMenu();
        await this.postDotMenu.unpinFromChannelMenuItem.click();
    }

    /**
     * Opens the post's dot menu and its "Forward message" modal.
     */
    async openForwardModal(post: ChannelsPost) {
        await post.hover();
        await post.postMenu.openDotMenu();
        await this.postDotMenu.forwardMenuItem.click();
        const modal = new components.ForwardMessageModal(this.page.getByRole('dialog', {name: 'Forward message'}));
        await modal.toBeVisible();
        return modal;
    }

    /**
     * Verifies the last post in the center channel links to the given (forwarded) post, and returns it.
     */
    async expectForwardedLink(postId: string) {
        const forwarded = await this.getLastPost();
        await expect(forwarded.container.getByRole('link', {name: new RegExp(`/pl/${postId}`)})).toBeVisible();
        return forwarded;
    }

    async openChannelSettings(): Promise<ChannelSettingsModal> {
        const channelMenu = await this.openChannelMenu();

        const channelSettingsMenuItem = channelMenu.channelSettings;
        const moreActionsMenuItem = channelMenu.item(/More actions/i);

        const channelSettingsVisible = await channelSettingsMenuItem.isVisible({timeout: 1500}).catch(() => false);
        if (!channelSettingsVisible) {
            const moreActionsVisible = await moreActionsMenuItem.isVisible({timeout: 1500}).catch(() => false);
            if (moreActionsVisible) {
                await moreActionsMenuItem.click();
            }
        }

        await expect(channelSettingsMenuItem).toBeVisible();
        await channelSettingsMenuItem.click();
        await this.channelSettingsModal.toBeVisible();

        return this.channelSettingsModal;
    }

    /**
     * Opens the Channel Info panel in the RHS, toggling it open if a different
     * panel is already showing there.
     */
    async openChannelInfo() {
        const infoButton = this.page.locator('#channel-info-btn');
        await expect(infoButton).toBeVisible();

        // The button toggles, so clicking it while Info is already showing would close it.
        const infoHeading = this.sidebarRight.container.getByText('Info', {exact: true});
        const alreadyOpen = await infoHeading.isVisible().catch(() => false);
        if (!alreadyOpen) {
            await infoButton.click();
            await expect(infoHeading).toBeVisible();
        }

        await this.sidebarRight.toBeVisible();

        return this.sidebarRight;
    }

    async openChannelNotificationPreferences(): Promise<ChannelNotificationPreferencesModal> {
        const channelMenu = await this.openChannelMenu();
        await channelMenu.notificationPreferences.click();
        await this.channelNotificationPreferencesModal.toBeVisible();

        return this.channelNotificationPreferencesModal;
    }

    async closeGroupMessage() {
        const channelMenu = await this.openChannelMenu();
        await channelMenu.closeConversation.click();
    }

    async openSettings(): Promise<SettingsModal> {
        await this.globalHeader.openSettings();
        await this.settingsModal.toBeVisible();
        return this.settingsModal;
    }

    async openNewChannelModal(): Promise<NewChannelModal> {
        await this.sidebarLeft.browseOrCreateChannelButton.click();
        await this.page.getByText('Create new channel').click();
        await this.newChannelModal.toBeVisible();

        return this.newChannelModal;
    }

    async openBrowseChannelsModal(): Promise<BrowseChannelsModal> {
        await this.sidebarLeft.browseOrCreateChannelButton.click();
        await this.page.getByText('Browse channels').click();
        await this.browseChannelsModal.toBeVisible();

        return this.browseChannelsModal;
    }

    async openDirectChannelsModal() {
        await this.sidebarLeft.openDirectMessageButton.click();
        await this.directChannelsModal.toBeVisible();

        return this.directChannelsModal;
    }

    async openCreateTeamForm(): Promise<CreateTeamForm> {
        await this.sidebarLeft.teamMenuButton.click();
        await this.teamMenu.toBeVisible();
        await this.teamMenu.clickCreateTeam();
        await this.createTeamForm.toBeVisible();

        return this.createTeamForm;
    }

    async newChannel(name: string, channelType: string) {
        const newChannelModal = await this.openNewChannelModal();
        await newChannelModal.displayNameInput.fill(name);

        if (channelType === 'P') {
            await newChannelModal.privateTypeButton.click();
        } else {
            await newChannelModal.publicTypeButton.click();
        }

        await newChannelModal.create();
    }

    async openUserAccountMenu() {
        await this.globalHeader.accountMenuButton.click();
        await expect(this.userAccountMenu.container).toBeVisible();
        return this.userAccountMenu;
    }

    /**
     * Presses and holds the Alt key until `releaseAlt()`.
     */
    async holdAlt() {
        await this.page.keyboard.down('Alt');
    }

    async releaseAlt() {
        await this.page.keyboard.up('Alt');
    }

    /**
     * A posted file in the page: its name for documents, or its thumbnail for images.
     */
    postedFile(fileName: string) {
        return this.page
            .getByTestId('fileAttachmentList')
            .getByText(fileName)
            .or(this.page.getByRole('img', {name: `file thumbnail ${fileName}`}));
    }

    /**
     * Opens the custom status modal through the account menu. When a status is already set, the menu item
     * is labelled with the status text, so pass that text as `menuItemText`.
     */
    async openCustomStatusModal(menuItemText = 'Set custom status') {
        const menu = await this.openUserAccountMenu();
        await this.customStatusModal.open(menu, menuItemText);
        return this.customStatusModal;
    }

    /**
     * Opens the custom status modal and selects the suggestion with the given text.
     */
    async openCustomStatusModalWithSuggestion(statusText: string) {
        const modal = await this.openCustomStatusModal();
        await modal.selectSuggestion(statusText);
        return modal;
    }

    /**
     * Sets a custom status through the modal: types the text, picks the emoji from the picker and confirms.
     */
    async setCustomStatus(emoji: string, text: string) {
        const modal = await this.openCustomStatusModal();
        await modal.setStatus(emoji, text);
        return modal;
    }

    /**
     * Opens the team members modal from the team menu ("View members" for a team member, "Manage members" for an admin).
     */
    async openTeamMembersModal() {
        await this.sidebarLeft.teamMenuButton.click();
        await this.teamMenu.membersItem.click();
        await this.teamMembersModal.toBeVisible();
        return this.teamMembersModal;
    }

    /** The modal shown to a user removed from a channel. */
    removedFromChannelModal(channelDisplayName: string) {
        return new components.RemovedFromChannelModal(this.page, channelDisplayName);
    }

    /**
     * Switches to the given team and leaves it via the team menu, confirming the modal.
     */
    async leaveTeam(teamName: string) {
        await this.teamSidebar.switchToTeam(teamName);
        await this.sidebarLeft.teamMenuButton.click();
        await this.teamMenu.clickLeaveTeam();
        await this.leaveTeamModal.confirm();
    }

    /**
     * Logs the current user out via the user account menu, and waits for the full page reload that follows.
     * The webapp routes to /login first and reloads only after purging its store, so a navigation started before
     * the reload is interrupted by it.
     */
    async logout() {
        const menu = await this.openUserAccountMenu();
        await Promise.all([this.page.waitForEvent('domcontentloaded'), menu.logout.click()]);
    }

    async openProfileModal() {
        await this.openUserAccountMenu();
        await this.userAccountMenu.profile.click();
        await expect(this.profileModal.container).toBeVisible();
        return this.profileModal;
    }

    async openProfilePopover(post: ChannelsPost) {
        // Find and click the post's user avatar to open the profile popover
        await post.hover();
        await post.profileIcon.click();

        // Wait for the profile popover to be visible
        const popover = this.userProfilePopover;
        await expect(popover.container).toBeVisible();

        return popover;
    }

    async openScheduleMessageModal() {
        await expect(this.centerView.postCreate.scheduleMessageButton).toBeVisible();
        await this.centerView.postCreate.scheduleMessageButton.click();

        await this.scheduleMessageMenu.toBeVisible();
        await this.scheduleMessageMenu.selectCustomTime();

        await this.scheduleMessageModal.toBeVisible();

        return this.scheduleMessageModal;
    }

    async scheduleMessage(
        message: string,
        dayFromToday: number = 0,
        timeOptionIndex: number = 0,
        repeatWeekly?: boolean,
    ) {
        await this.centerView.postCreate.writeMessage(message);

        const scheduleMessageModal = await this.openScheduleMessageModal();

        return scheduleMessageModal.scheduleMessage(dayFromToday, timeOptionIndex, repeatWeekly);
    }

    async scheduleMessageFromThread(
        message: string,
        dayFromToday: number = 0,
        timeOptionIndex: number = 0,
        repeatWeekly?: boolean,
    ) {
        await this.sidebarRight.postCreate.writeMessage(message);

        await expect(this.sidebarRight.postCreate.scheduleMessageButton).toBeVisible();
        await this.sidebarRight.postCreate.scheduleMessageButton.click();

        await this.scheduleMessageMenu.toBeVisible();
        await this.scheduleMessageMenu.selectCustomTime();

        return this.scheduleMessageModal.scheduleMessage(dayFromToday, timeOptionIndex, repeatWeekly);
    }

    async getFlaggedPostViewDetailButton(flaggedPostId: string) {
        return this.page.getByTestId(`data-spillage-action-view-details_${flaggedPostId}`);
    }
}
