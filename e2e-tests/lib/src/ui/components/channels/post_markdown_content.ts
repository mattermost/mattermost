// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {customStatusEmoji} from './custom_status_modal';

/**
 * The rendered markdown of a post's message text (`.post-message__text`): links, emphasis, code, mentions and emoji.
 * Pass the post container (center or RHS row) as the container.
 */
export default class PostMarkdownContent {
    readonly container: Locator;

    readonly header: Locator;
    readonly message: Locator;
    readonly body: Locator;
    readonly bodyParagraph: Locator;
    readonly links: Locator;
    readonly strong: Locator;
    readonly emphasis: Locator;
    readonly code: Locator;
    readonly codespan: Locator;
    readonly strikethrough: Locator;
    readonly mentionLinks: Locator;
    readonly highlightedMentions: Locator;
    readonly botTag: Locator;
    readonly userStatusBadge: Locator;
    readonly profileImage: Locator;
    readonly authorProfileImage: Locator;
    readonly userPopoverButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.header = container.locator('.post__header');
        this.message = container.locator('.post-message__text');
        this.body = container.locator('.post__body');
        this.bodyParagraph = this.body.locator('p');
        this.links = this.message.locator('.markdown__link');
        this.strong = this.message.locator('strong');
        this.emphasis = this.message.locator('em');
        this.code = container.locator('code');
        this.codespan = this.message.locator('.codespan__pre-wrap code');
        this.strikethrough = this.message.locator('del');
        this.mentionLinks = this.message.locator('.mention-link');
        this.highlightedMentions = container.locator('.mention--highlight');
        this.botTag = container.getByText('BOT', {exact: true});
        this.userStatusBadge = container.locator('.user-status-badge');
        this.profileImage = container.getByTestId('profile-icon').locator('img');
        this.authorProfileImage = this.profileImage.first();
        this.userPopoverButton = container.locator('button.user-popover');
    }

    /** The rendered @mention link/span of the given username (or `here`, `all`, `channel`). */
    mention(username: string): Locator {
        return this.container.locator(`[data-mention="${username}"]`);
    }

    /** The link a group mention (`@group`) renders as. */
    get groupMentionLink(): Locator {
        return this.container.locator('.group-mention-link');
    }

    /** The author button of the post header, found by the (possibly overridden) username. */
    author(username: string, exact = false): Locator {
        return this.header.getByRole('button', {name: username, exact});
    }

    /** The status badge on the post's avatar. */
    get avatarStatusBadge(): Locator {
        return this.container.locator('.post__img .user-status-badge');
    }

    /** An element of the post with the given accessible label, e.g. an avatar. */
    labelled(label: string): Locator {
        return this.container.getByLabel(label);
    }

    /** Any element of the post showing the given text. */
    text(text: string, exact = false): Locator {
        return this.container.getByText(text, {exact});
    }

    /** The BOT tag inside the post header. */
    get headerBotTag(): Locator {
        return this.header.getByText('BOT', {exact: true});
    }

    /** The emoji span the given emoji name (`:name:`) renders as in the message text. */
    emoji(name: string): Locator {
        return customStatusEmoji(this.message, name);
    }

    /** The author button of the post, found by name anywhere in the post. */
    authorButton(username: string, exact = true): Locator {
        return this.container.getByRole('button', {name: username, exact});
    }
}
