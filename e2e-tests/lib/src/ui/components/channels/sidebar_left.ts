// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import SidebarCategoryModal from './sidebar_category_modal';

export default class ChannelsSidebarLeft {
    readonly container: Locator;

    readonly teamMenuButton: Locator;
    readonly browseOrCreateChannelButton: Locator;
    readonly findChannelButton;
    readonly scheduledPostBadge;
    readonly unreadChannelFilter;
    readonly activeLink;
    readonly activeLabel;
    readonly activeAvatar;
    readonly openDirectMessageButton;
    readonly createChannelMenuItem: Locator;

    readonly categoryModal: SidebarCategoryModal;
    readonly deleteCategoryConfirmButton;

    // Landmark regions of the sidebar
    readonly navigatorRegion;
    readonly leftSidebarRegion;
    readonly channelSidebarRegion;

    readonly threadsLink;
    readonly threadsUnreadDot;
    readonly unreadSidebarChannels;
    readonly navigatorBackButton;
    readonly navigatorForwardButton;
    readonly scroller;
    readonly unreadIndicatorTop;
    readonly unreadIndicatorBottom;
    readonly categoryHeaderDragHandles;

    constructor(container: Locator) {
        this.container = container;
        const page = container.page();

        this.teamMenuButton = container.locator('#sidebarTeamMenuButton');
        this.browseOrCreateChannelButton = container.locator('#browseOrAddChannelMenuButton');
        this.findChannelButton = container.getByRole('button', {name: 'Find Channels'});
        this.scheduledPostBadge = container.getByTestId('scheduled-post-badge');
        this.unreadChannelFilter = container.getByTestId('sidebar-unread-filter-button');
        // The link and label of the channel being viewed
        this.activeLink = container.locator('.SidebarChannel.active .SidebarLink');
        this.activeLabel = container.locator('.SidebarChannel.active .SidebarChannelLinkLabel');
        this.activeAvatar = this.activeLink.locator('.Avatar');
        this.openDirectMessageButton = container.getByRole('button', {name: 'Write a direct message'});
        // The menu of the Browse or create channels button renders in a portal outside the sidebar.
        this.createChannelMenuItem = container.page().getByRole('menuitem', {name: 'Create new channel'});

        this.categoryModal = new SidebarCategoryModal(page.locator('#editCategoryModal'));
        this.deleteCategoryConfirmButton = page.getByRole('dialog').getByRole('button', {name: 'Delete', exact: true});

        this.navigatorRegion = page.locator('#lhsNavigator');
        this.leftSidebarRegion = page.locator('#sidebar-left');
        this.channelSidebarRegion = page.getByRole('application', {name: 'channel sidebar region'});

        // The Threads item, present only while Collapsed Reply Threads is on.
        this.threadsLink = container.locator('#sidebarItem_threads');
        this.threadsUnreadDot = page.locator('#threads-list-unread-button .dot');
        this.unreadSidebarChannels = page.locator('.SidebarChannel.unread');
        this.navigatorBackButton = page.locator('.SidebarChannelNavigator_backButton');
        this.navigatorForwardButton = page.locator('.SidebarChannelNavigator_forwardButton');
        this.scroller = container.locator('.simplebar-content-wrapper');
        this.unreadIndicatorTop = page.locator('#unreadIndicatorTop');
        this.unreadIndicatorBottom = page.locator('#unreadIndicatorBottom');
        this.categoryHeaderDragHandles = container.locator(
            '.SidebarChannelGroupHeader_groupButton > .SidebarChannelGroupHeader_text',
        );
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** The sidebar item of the channel with the given name (URL slug) within the given scope. */
    private slugItemIn(scope: Locator | Page, channelSlug: string): Locator {
        return scope.locator(`#sidebarItem_${channelSlug}`);
    }

    /**
     * Locates the sidebar link with the given name.
     * It can be any sidebar item name including channels, direct messages, or group messages, threads, etc.
     * Falls back to matching by visible text since some sidebar items (e.g. DMs) may not resolve by the plain ID.
     * @param name
     */
    item(name: string): Locator {
        return this.container
            .locator(`#sidebarItem_${name}`)
            .or(this.container.locator('.SidebarLink').filter({hasText: name}))
            .first();
    }

    /**
     * Locates the sidebar row (the element wrapping the link, which carries the "active" class) of the item with the
     * given name.
     */
    itemRow(name: string): Locator {
        return this.item(name).locator(
            'xpath=ancestor::*[contains(concat(" ", normalize-space(@class), " "), " SidebarChannel ")]',
        );
    }

    /**
     * Locates the sidebar elements whose whole text is the given text, e.g. a direct message by username.
     */
    itemsWithExactText(text: string): Locator {
        return this.container.getByText(text, {exact: true});
    }

    /**
     * Locates the sidebar item currently selected (active) with the given name (URL slug).
     * @param channelSlug
     */
    activeItem(channelSlug: string): Locator {
        return this.slugItemIn(this.container.locator('.SidebarChannel.active'), channelSlug);
    }

    /**
     * Locates the first element of the active (selected) page element that shows the given text,
     * e.g. the selected channel in the sidebar by its display name.
     */
    activeItemWithText(text: string): Locator {
        return this.container.page().locator('.active').getByText(text).first();
    }

    /**
     * Locates the first sidebar element showing the given text, e.g. a channel by its display name.
     */
    itemWithText(text: string): Locator {
        return this.container.getByText(text).first();
    }

    /**
     * Locates all the channel items of the sidebar.
     */
    get channelItems(): Locator {
        return this.container.locator('.SidebarChannel');
    }

    /**
     * Locates the archived icon of the sidebar item with the given name.
     */
    archivedIcon(name: string): Locator {
        return this.item(name).locator('.icon-archive-outline');
    }

    /**
     * Locates a sidebar item strictly by its channel name (URL slug), page-wide like the sidebar's own id.
     */
    itemBySlug(channelSlug: string): Locator {
        return this.slugItemIn(this.container.page(), channelSlug);
    }

    /** The status icon of a direct message sidebar item. */
    dmStatusIcon(name: string): Locator {
        return this.item(name).locator('.DirectChannel__status-icon');
    }

    /** The Favorites category group. */
    favoritesGroup(): Locator {
        return this.container
            .locator('.SidebarChannelGroup')
            .filter({hasText: /favorites/i})
            .first();
    }

    /** The first channel listed in the Favorites category. */
    firstFavoriteChannel(): Locator {
        return this.favoritesGroup().locator('.SidebarChannel').first();
    }

    /**
     * Clicks on the sidebar channel link with the given name.
     * @param channelName
     */
    async goToItem(channelName: string) {
        const channel = this.item(channelName);
        await channel.waitFor();
        await channel.click();
    }

    /**
     * Opens the channel options (dots) menu for a sidebar item, revealed on hover.
     * @param channelSlug The channel name used in the sidebar item id (URL slug).
     */
    async openChannelMenu(channelSlug: string) {
        const item = this.itemBySlug(channelSlug);
        await item.waitFor();
        await item.hover();
        await this.container.getByRole('button', {name: `Channel options for ${channelSlug}`}).click();
    }

    /**
     * Marks a channel as unread via its sidebar channel menu.
     */
    async markChannelAsUnread(channelSlug: string) {
        await this.openChannelMenu(channelSlug);
        await this.container.page().getByRole('menuitem', {name: 'Mark as Unread'}).click();
    }

    /**
     * Closes a direct/group message conversation via its sidebar channel menu.
     */
    async closeConversation(channelSlug: string) {
        await this.openChannelMenu(channelSlug);
        await this.container.page().getByRole('menuitem', {name: 'Close Conversation'}).click();
    }

    /**
     * Closes a conversation and waits for its sidebar item to disappear.
     */
    async closeConversationAndWait(channelSlug: string) {
        await this.closeConversation(channelSlug);
        await expect(this.itemBySlug(channelSlug)).not.toBeVisible();
    }

    /**
     * Verifies the sidebar item with the given name is in the unread state.
     * @param name
     */
    async assertItemUnread(name: string) {
        await expect(this.item(name)).toHaveClass(/unread|unread-title/);
    }

    /**
     * Verifies the sidebar item with the given name is in the read (not unread) state.
     * @param name
     */
    async assertItemRead(name: string) {
        await expect(this.item(name)).not.toHaveClass(/unread|unread-title/);
    }

    /**
     * The sidebar item of the direct message with oneself.
     */
    selfDirectMessageItem(): Locator {
        return this.container.locator('.SidebarLink').filter({hasText: '(you)'});
    }

    /** The count badge of the sidebar item with the given name. */
    badge(name: string): Locator {
        return this.item(name).locator('.badge');
    }

    /**
     * Locates the unread-mentions count badge nested inside the sidebar item with the given name.
     * @param name
     */
    unreadMentionsBadge(name: string): Locator {
        return this.item(name).locator('#unreadMentions');
    }

    /**
     * Locates the group message member-count badge nested inside the sidebar item with the given name.
     * @param name
     */
    memberCountBadge(name: string): Locator {
        return this.item(name).locator('.status--group');
    }

    /**
     * Locates the draft pencil icon for the sidebar item with the given name.
     * @param name
     */
    draftIcon(name: string): Locator {
        return this.item(name).getByTestId('draftIcon');
    }

    /**
     * Locates the global Drafts sidebar link.
     */
    draftsLink(): Locator {
        return this.container.locator('#sidebarItem_drafts');
    }

    /**
     * Verifies 'Drafts' as a sidebar link exists in LHS.
     */
    async draftsVisible() {
        await this.draftsLink().waitFor();
        await expect(this.draftsLink()).toBeVisible();
    }

    /**
     * Verifies 'Drafts' as a sidebar link does not exist in LHS.
     */
    async draftsNotVisible() {
        await expect(this.draftsLink()).not.toBeVisible();
    }

    /**
     * Opens the global Drafts page from the LHS.
     */
    async goToDrafts() {
        await this.draftsVisible();
        await this.draftsLink().click();
    }

    /**
     * Returns the draft count badge next to the Drafts LHS link.
     */
    async getDraftsBadgeCount(): Promise<string> {
        const badge = this.draftsLink().locator('#unreadMentions .unreadMentions');
        await expect(badge).toBeVisible();
        return (await badge.textContent()) ?? '';
    }

    /**
     * Verifies if 'unreads' filter is applied to sidebar.
     */
    async isUnreadsFilterActive(): Promise<boolean> {
        return this.unreadChannelFilter.evaluate((el) => el.classList.contains('active'));
    }

    /**
     * Toggles the unread filter on or off.
     */
    async toggleUnreadsFilter() {
        await this.unreadChannelFilter.click();
    }

    /**
     * Gets all unread channel items in the sidebar.
     */
    getUnreadChannels(): Locator {
        return this.container.getByTestId('sidebar-unread-channel');
    }

    /**
     * Locates the "UNREADS" static header text inside the channel sidebar region.
     */
    get regionUnreadsHeader(): Locator {
        return this.channelSidebarRegion.getByText('UNREADS', {exact: true});
    }

    /**
     * Locates the header button of a category inside the channel sidebar region.
     */
    regionCategoryButton(headerName: string): Locator {
        return this.channelSidebarRegion.getByRole('button', {name: headerName, exact: true});
    }

    /**
     * Locates the label of a sidebar channel that is not the one being viewed and whose text contains the given text.
     * @param text
     */
    inactiveLabel(text: string): Locator {
        return this.container.locator('.SidebarChannel:not(.active) .SidebarChannelLinkLabel', {hasText: text});
    }

    /**
     * Locates the sidebar links (channels, DMs, GMs) whose text contains the given text.
     * @param text
     */
    linkWithText(text: string): Locator {
        return this.container.locator('.SidebarLink').filter({hasText: text});
    }

    /**
     * Locates the sidebar channel row that is currently active (being viewed) and contains the given text.
     * @param text
     */
    activeChannel(text: string): Locator {
        return this.container.locator('.SidebarChannel.active').filter({hasText: text});
    }

    /**
     * Locates the unread title of the nth unread sidebar channel.
     */
    unreadChannelTitle(index: number): Locator {
        return this.unreadSidebarChannels.nth(index).locator('.unread-title');
    }

    /**
     * Locates the avatar nested inside the sidebar item with the given name.
     * @param name
     */
    itemAvatar(name: string): Locator {
        return this.item(name).locator('.Avatar');
    }

    /**
     * The header of a category within the given scope; pass the page, not a locator, when the result is used in a
     * `has` filter (Playwright resolves that locator relative to the element it filters, so it must not start at an
     * ancestor such as the sidebar container). The "UNREADS" category's header is static text rather than a
     * button, since that category cannot be collapsed.
     */
    private categoryHeaderIn(scope: Locator | Page, headerName: string): Locator {
        if (headerName === 'UNREADS') {
            return scope.locator('.SidebarChannelGroupHeader--static').filter({hasText: headerName});
        }

        return scope.getByRole('button', {name: headerName, exact: true});
    }

    /**
     * The header of a sidebar category, e.g. "CHANNELS" or a custom category's name.
     */
    categoryHeader(headerName: string): Locator {
        return this.categoryHeaderIn(this.container, headerName);
    }

    /**
     * The header row (not just the button) of a sidebar category, which carries the "muted" class.
     */
    categoryHeaderRow(headerName: string): Locator {
        return this.container
            .locator('.SidebarChannelGroupHeader')
            .filter({has: this.categoryHeaderIn(this.container.page(), headerName)});
    }

    /**
     * The sidebar category group (header and channel list) with the given header name.
     */
    categoryGroup(headerName: string): Locator {
        return this.container
            .locator('.SidebarChannelGroup')
            .filter({has: this.categoryHeaderIn(this.container.page(), headerName)});
    }

    /**
     * The category group that holds the "UNREADS" static header text.
     */
    unreadsGroup(): Locator {
        return this.container
            .page()
            .locator('.SidebarChannelGroup')
            .filter({has: this.container.page().getByText('UNREADS', {exact: true})})
            .first();
    }

    /**
     * The channel items inside the category group that holds the "UNREADS" static header text.
     */
    unreadsGroupItems(): Locator {
        return this.unreadsGroup().locator('.SidebarChannel');
    }

    /**
     * The first category group whose header button has the given name (used by the keyboard navigation specs).
     */
    categoryGroupByHeaderButton(headerName: string): Locator {
        return this.container
            .page()
            .locator('.SidebarChannelGroup')
            .filter({has: this.container.page().getByRole('button', {name: headerName, exact: true})})
            .first();
    }

    /**
     * Locates a channel of a category by its channel name (URL slug).
     */
    categoryItem(headerName: string, channelSlug: string): Locator {
        return this.slugItemIn(this.categoryGroup(headerName), channelSlug);
    }

    /**
     * Locates the channel links of a category, in the order they are displayed.
     */
    categoryChannelLinks(headerName: string): Locator {
        return this.categoryGroup(headerName).locator('.NavGroupContent li a[id^="sidebarItem_"]');
    }

    /**
     * Locates the channel labels of a category, in the order they are displayed.
     */
    categoryChannelLabels(headerName: string): Locator {
        return this.categoryGroup(headerName).locator('.NavGroupContent li .SidebarChannelLinkLabel');
    }

    /**
     * Locates a sidebar link by its accessible label, e.g. "<channel> public channel 1 mention".
     */
    channelLinkByLabel(label: string, exact = true): Locator {
        return this.container.getByLabel(label, {exact});
    }

    /**
     * Locates the label of a channel link located with categoryChannelLinks().
     */
    linkLabel(link: Locator): Locator {
        return link.locator('.SidebarChannelLinkLabel');
    }

    /**
     * Locates the sidebar links inside the category group whose header button has the given name, used to walk
     * through them with the keyboard.
     */
    categorySidebarLinks(headerName: string): Locator {
        return this.categoryGroupByHeaderButton(headerName).locator('.SidebarChannel .SidebarLink');
    }

    /**
     * Locates the header button inside the category group whose header button has the given name.
     */
    categoryGroupHeaderButton(headerName: string): Locator {
        return this.categoryGroupByHeaderButton(headerName).getByRole('button', {name: headerName, exact: true});
    }

    /**
     * Locates the "category options" button of a category.
     * @param menuButtonName The name used in the label, e.g. "Direct Messages".
     */
    categoryOptionsButton(menuButtonName: string): Locator {
        return this.container.getByRole('button', {name: `${menuButtonName} category options`, exact: true});
    }

    /**
     * Locates the "new" badge of a category that has no channel yet.
     */
    categoryNewLabel(headerName: string): Locator {
        return this.categoryGroup(headerName).locator('.SidebarCategory_newLabel');
    }

    /**
     * Locates the drop target of a category that has no channel yet.
     */
    categoryNewDropBox(headerName: string): Locator {
        return this.categoryGroup(headerName).locator('.SidebarCategory_newDropBox');
    }

    /**
     * Opens the "category options" menu of a sidebar category and returns the opened menu.
     * @param headerName The category's header text, e.g. "CHANNELS".
     * @param menuButtonName The name used in the category options button label, e.g. "Channels".
     */
    async openCategoryMenu(headerName: string, menuButtonName = headerName) {
        const header = this.categoryHeader(headerName);
        await expect(header).toBeVisible();

        // The options button is revealed on hover of the category header
        await header.hover();
        await this.categoryOptionsButton(menuButtonName).click();

        const menu = this.container.page().getByRole('menu', {name: 'Edit category menu'});
        await expect(menu).toBeVisible();

        return menu;
    }

    /**
     * Finds a menu item in a (sub)menu, whether it is exposed as a plain or as a radio menu item.
     */
    menuItem(menu: Locator, name: string): Locator {
        return menu.getByRole('menuitem', {name, exact: true}).or(menu.getByRole('menuitemradio', {name, exact: true}));
    }

    /**
     * Opens a category's options menu and clicks one of its items.
     */
    async clickCategoryMenuItem({
        headerName,
        itemName,
        menuButtonName = headerName,
    }: {
        headerName: string;
        itemName: string;
        menuButtonName?: string;
    }) {
        const menu = await this.openCategoryMenu(headerName, menuButtonName);
        await this.menuItem(menu, itemName).click();
    }

    /**
     * Opens a category's options menu and picks a sorting option from its "Sort" submenu.
     */
    async clickSortCategoryMenuItem(
        headerName: string,
        sortName: 'Alphabetically' | 'Recent activity' | 'Manually',
        menuButtonName = headerName,
    ) {
        const menu = await this.openCategoryMenu(headerName, menuButtonName);
        // The item's name includes the current sort, for example "Sort Manually"
        await menu.getByRole('menuitem', {name: /^Sort\b/}).hover();

        const submenu = this.container.page().getByRole('menu', {name: 'Sort submenu'});
        await expect(submenu).toBeVisible();
        await this.menuItem(submenu, sortName).click();
    }

    /**
     * Opens a category's options menu and sorts it alphabetically. The sort submenu is found on the whole page.
     */
    async sortCategoryAlphabetically(headerName: string, menuButtonName = headerName) {
        const menu = await this.openCategoryMenu(headerName, menuButtonName);
        await menu.getByRole('menuitem', {name: /^Sort/}).hover();
        await this.menuItem(this.container.page().locator('body'), 'Alphabetically').click();
    }

    /**
     * Creates a category from the "Create new category" item of the sidebar's "+" menu.
     */
    async createCategoryFromSidebarMenu(categoryName: string) {
        await this.browseOrCreateChannelButton.click();
        await this.container.page().getByRole('menuitem', {name: 'Create new category'}).click();

        await this.categoryModal.fillAndSubmit(categoryName);

        return categoryName;
    }

    /**
     * Opens the "Create new category" modal from the sidebar's "+" menu without filling it.
     */
    async openCreateCategoryModal() {
        await this.browseOrCreateChannelButton.click();
        await this.container.page().getByRole('menuitem', {name: 'Create new category'}).click();
        await this.categoryModal.toBeVisible();
    }

    /**
     * Confirms the "delete category" dialog.
     */
    async confirmDeleteCategory() {
        await this.deleteCategoryConfirmButton.click();
    }

    /**
     * Opens the channel options menu of a sidebar channel (by its URL name) and returns the opened menu.
     */
    async openChannelOptionsMenu(channelSlug: string) {
        await this.openChannelMenu(channelSlug);

        const menu = this.container.page().getByRole('menu', {name: 'Edit channel menu'});
        await expect(menu).toBeVisible();

        return menu;
    }

    /**
     * Moves a sidebar channel to a category from the channel menu's "Move to..." submenu.
     * @param channelSlug The channel's URL name.
     * @param categoryName The destination category, or the name of the new category when `newCategory` is set.
     */
    async moveChannelToCategory(channelSlug: string, categoryName: string, newCategory = false) {
        const menu = await this.openChannelOptionsMenu(channelSlug);
        await menu.getByRole('menuitem', {name: 'Move to...'}).hover();

        const submenu = this.container.page().getByRole('menu', {name: 'Move to submenu'});
        await expect(submenu).toBeVisible();

        if (newCategory) {
            await this.menuItem(submenu, 'New Category').click();
            await this.categoryModal.fillAndSubmit(categoryName);
        } else {
            await this.menuItem(submenu, categoryName).click();
        }
    }

    /**
     * Whether a sidebar channel link is muted.
     */
    async expectChannelMuted(channelSlug: string, muted: boolean) {
        const item = this.itemBySlug(channelSlug);
        if (muted) {
            await expect(item).toHaveClass(/muted/);
        } else {
            await expect(item).not.toHaveClass(/muted/);
        }
    }

    /**
     * Waits for the response that saves a category change (e.g. its collapsed state).
     */
    waitForCategoryUpdate() {
        return this.container
            .page()
            .waitForResponse(
                (response) =>
                    response.url().includes('/channels/categories') &&
                    response.request().method() === 'PUT' &&
                    response.ok(),
            );
    }

    /**
     * Lets the page process pending drag and drop animations. Dropping a dragged sidebar item has no observable
     * signal in the DOM, so this waits for a few animation frames before a test asserts that nothing moved.
     */
    async settleAnimations(frames = 60) {
        await this.container.page().evaluate(async (count) => {
            for (let i = 0; i < count; i++) {
                await new Promise((resolve) => requestAnimationFrame(resolve));
            }
        }, frames);
    }

    /**
     * Moves a focused draggable sidebar element one position down with the keyboard (Space, ArrowDown, Space).
     */
    async keyboardDragDown(handle: Locator) {
        const {keyboard} = this.container.page();
        await handle.focus();
        await keyboard.press('Space');
        await keyboard.press('ArrowDown');
        await this.settleAnimations(30);
        await keyboard.press('Space');
    }

    /**
     * Switches to the previous channel of the sidebar with the Alt + Up shortcut.
     */
    async switchToPreviousChannelWithShortcut() {
        await this.container.page().keyboard.press('Alt+ArrowUp');
    }

    /**
     * Switches to the next channel of the sidebar with the Alt + Down shortcut.
     */
    async switchToNextChannelWithShortcut() {
        await this.container.page().keyboard.press('Alt+ArrowDown');
    }

    /**
     * Switches to the previous unread channel with the Alt + Shift + Up shortcut.
     */
    async switchToPreviousUnreadChannelWithShortcut() {
        await this.container.page().keyboard.press('Alt+Shift+ArrowUp');
    }

    /**
     * Switches to the next unread channel with the Alt + Shift + Down shortcut.
     */
    async switchToNextUnreadChannelWithShortcut() {
        await this.container.page().keyboard.press('Alt+Shift+ArrowDown');
    }

    /**
     * Toggles the unread filter with the Ctrl/Cmd + Shift + U shortcut.
     */
    async toggleUnreadsFilterWithShortcut() {
        await this.container.page().keyboard.press('ControlOrMeta+Shift+U');
    }
}
