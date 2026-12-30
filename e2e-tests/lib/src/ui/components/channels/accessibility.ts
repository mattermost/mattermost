// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import ChannelsPost from './post';
import PostMarkdownContent from './post_markdown_content';

/**
 * Locators the accessibility specs need that no other component owns: the landmark regions the a11y controller
 * navigates, the focusable pieces of a post, the formatting toolbar of the editors and the emoji picker markup.
 * Role, aria and focus assertions stay in the specs; only the way to find the elements lives here.
 */
export default class ChannelsAccessibility {
    readonly page: Page;

    // Landmark regions
    readonly messageListRegion: Locator;
    readonly centerEditorCell: Locator;
    readonly rhsEditorCell: Locator;
    readonly rhsContainer: Locator;
    readonly rhsPostRegion: Locator;
    readonly rhsComments: Locator;
    readonly searchForm: Locator;
    readonly postLiveRegion: Locator;
    readonly channelHeaderInfo: Locator;

    // Search results
    readonly searchResultItems: Locator;
    readonly searchResultsExpandButton: Locator;
    readonly messagesTab: Locator;
    readonly filesTab: Locator;

    // RHS panels
    readonly rhsFiltersButton: Locator;
    readonly rhsCloseButton: Locator;
    readonly rhsExpandButton: Locator;
    readonly rhsPanelTitle: Locator;
    readonly rhsPanelMemberCount: Locator;
    readonly rhsPanelMemberSearch: Locator;
    readonly rhsPanelFirstButton: Locator;
    readonly rhsPanelFocusedElement: Locator;

    // The first menu that is open on the page
    readonly firstMenu: Locator;

    // The element that currently has focus
    readonly focused: Locator;

    // The overflow of the formatting toolbar in the RHS reply box
    readonly rhsHiddenControlsButton: Locator;
    readonly centerPreviewButton: Locator;
    readonly rhsPreviewButton: Locator;

    // Emoji picker
    readonly emojiSearchInput: Locator;
    readonly emojiCategoryButtons: Locator;
    readonly emojiPreviewName: Locator;

    // Images
    readonly profilePopoverAvatar: Locator;

    constructor(page: Page) {
        this.page = page;

        this.messageListRegion = page.locator('#virtualizedPostListContent > div');
        this.centerEditorCell = page.getByTestId('channel_view').locator('#advancedTextEditorCell');
        this.rhsContainer = page.locator('#rhsContainer');
        this.rhsEditorCell = page.locator('#sidebar-right #advancedTextEditorCell');
        this.rhsPostRegion = this.rhsContainer.locator('.post-right__content');
        this.rhsComments = this.rhsContainer.locator('.post-right-comments-container .post');
        this.searchForm = page.locator('.search__form');
        this.postLiveRegion = page.locator('#postListContent .sr-only[aria-live="polite"]');
        this.channelHeaderInfo = page.locator('#channelHeaderInfo');

        const searchResults = page.locator('#searchContainer');
        this.searchResultItems = searchResults.locator('.files-or-messages-panel').locator('.search-item__container');
        this.searchResultsExpandButton = searchResults.locator('button.sidebar--right__expand');
        this.messagesTab = page.locator('#messagesTab');
        this.filesTab = page.locator('#filesTab');

        this.rhsFiltersButton = page.getByRole('button', {name: 'Filters'});
        this.rhsCloseButton = page.locator('#sidebar-right #rhsCloseButton');
        this.rhsExpandButton = page.locator('#sidebar-right button.sidebar--right__expand');
        this.rhsPanelTitle = this.rhsContainer.locator('#rhsPanelTitle');
        this.rhsPanelMemberCount = this.rhsContainer.getByText(/^\d+ members$/);
        this.rhsPanelMemberSearch = this.rhsContainer.getByPlaceholder('Search members');
        this.rhsPanelFirstButton = this.rhsContainer.locator('button').first();
        this.rhsPanelFocusedElement = this.rhsContainer.locator(':focus');

        this.firstMenu = page.getByRole('menu').first();
        this.focused = page.locator(':focus');

        this.rhsHiddenControlsButton = page.locator('#sidebar-right #HiddenControlsButtonRHS_COMMENT');
        this.centerPreviewButton = this.centerEditorCell.locator('#PreviewInputTextButton');
        this.rhsPreviewButton = this.rhsEditorCell.locator('#PreviewInputTextButton');

        this.emojiSearchInput = page.locator('#emojiPickerSearch');
        this.emojiCategoryButtons = page.locator('#emojiPickerCategories .emoji-picker__category');
        this.emojiPreviewName = page.locator('.emoji-picker__preview-name');

        this.profilePopoverAvatar = page.locator('.user-profile-popover .Avatar');
    }

    /**
     * A control of the formatting toolbar of the center post box, e.g. `bold` or `ul`.
     */
    centerFormattingControl(name: string): Locator {
        return this.centerEditorCell.locator(`#FormattingControl_${name}`);
    }

    /**
     * A control of the formatting toolbar of the RHS reply box, e.g. `bold` or `ul`.
     */
    rhsFormattingControl(name: string): Locator {
        return this.page.locator(`#sidebar-right #FormattingControl_${name}`);
    }

    /**
     * A dialog by its accessible name.
     */
    dialog(name: string | RegExp): Locator {
        return this.page.getByRole('dialog', {name});
    }

    /**
     * The heading of a dialog.
     */
    dialogHeading(dialog: Locator, name: string | RegExp): Locator {
        return dialog.getByRole('heading', {name}).first();
    }

    /**
     * The Close button of a dialog.
     */
    dialogCloseButton(dialog: Locator): Locator {
        return dialog.getByRole('button', {name: 'Close'});
    }

    /**
     * The post inside the nth search result item.
     */
    searchResultPost(index: number): Locator {
        return this.searchResultItems.nth(index).locator('.post');
    }

    /**
     * The header of an emoji picker category section.
     */
    emojiCategoryHeader(categoryName: string): Locator {
        return this.page.locator('.emoji-picker__category-header').filter({hasText: categoryName});
    }

    /**
     * Clicks the page body, away from any open picker or popover.
     */
    async clickOutside() {
        await this.page.locator('body').click({position: {x: 1, y: 1}});
    }

    /**
     * The reaction badge shown below a post.
     */
    postReaction(postId: string, emojiName: string): Locator {
        return new ChannelsPost(this.page.locator('body')).reaction(postId, emojiName);
    }

    // The focusable pieces of a post: `post` is the locator of the post, `location` its place ('CENTER' or
    // 'RHS_COMMENT').

    /**
     * The profile image button of a post.
     */
    postAvatarButton(post: Locator): Locator {
        return post.locator('button.status-wrapper').first();
    }

    /**
     * The username button of a post.
     */
    postUsernameButton(post: Locator): Locator {
        return new PostMarkdownContent(post).userPopoverButton;
    }

    /**
     * The time link of a post.
     */
    postTimeLink(post: Locator, location: 'CENTER' | 'RHS_COMMENT', postId: string): Locator {
        return post.locator(`#${location}_time_${postId}`);
    }

    /**
     * One of the recent reaction buttons of a post menu.
     */
    postRecentReaction(post: Locator, index: number): Locator {
        return post.locator(`#recent_reaction_${index}`);
    }

    /**
     * The emoji inside a recent reaction button.
     */
    recentReactionEmoji(reaction: Locator): Locator {
        return reaction.locator('.emoticon--post-menu');
    }

    /**
     * A button of the post menu: `reaction`, `flagIcon`, `actions_button`, `commentIcon` or `button`.
     */
    postMenuControl(
        post: Locator,
        location: 'CENTER' | 'RHS_COMMENT',
        control: 'reaction' | 'flagIcon' | 'actions_button' | 'commentIcon' | 'button',
        postId: string,
    ): Locator {
        return post.locator(`#${location}_${control}_${postId}`);
    }

    /**
     * The first image of the body of a post.
     */
    postBodyImage(post: Locator): Locator {
        return post.locator('.post__body img').first();
    }

    /**
     * The label of a setting section (e.g. "Full Name") inside a settings or profile modal.
     */
    settingLabel(modal: Locator, label: string): Locator {
        return modal.getByText(label, {exact: true}).first();
    }

    /**
     * The Edit button of a setting section, e.g. key `name` for `#nameEdit`.
     */
    settingEditButton(key: string): Locator {
        return this.page.locator(`#${key}Edit`);
    }
}
