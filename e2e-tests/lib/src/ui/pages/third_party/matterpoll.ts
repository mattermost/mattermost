// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

const BOT_NAME = 'matterpoll';

/**
 * The Matterpoll plugin's UI: a poll is rendered by the plugin inside a post of the `matterpoll` bot. None of it is
 * part of the Mattermost webapp, so its text and structure are the plugin's (https://github.com/matterpoll/matterpoll).
 */
export default class MatterpollPlugin {
    readonly endConfirmButton: Locator;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;

        this.endConfirmButton = page.getByRole('button', {name: 'End', exact: true});
    }

    /** The author button of a poll post (the plugin's bot), inside the given scope. */
    botButton(scope: Locator): Locator {
        return scope.getByRole('button', {name: BOT_NAME, exact: true});
    }

    /** The first post authored by the plugin's bot whose text matches. */
    pollPost(text: string | RegExp): Locator {
        return this.page
            .getByTestId('postView')
            .filter({has: this.page.getByRole('button', {name: BOT_NAME, exact: true})})
            .filter({hasText: text})
            .first();
    }

    /** An answer option of a poll. */
    answer(poll: Locator, text: string): Locator {
        return poll.getByText(text, {exact: true});
    }

    /** The "End Poll" action of a poll. */
    endPoll(poll: Locator): Locator {
        return poll.getByText('End Poll');
    }

    /** The reply count button of a poll post. */
    repliesButton(poll: Locator): Locator {
        return poll.getByRole('button', {name: /1 reply/});
    }

    /** A link inside a poll, found by its accessible name. */
    link(scope: Locator, name: string): Locator {
        return scope.getByRole('link', {name});
    }

    /** The emoji rendered in the question (heading) of a poll. */
    questionEmoji(poll: Locator, name: string): Locator {
        return poll.locator(`h1 span[data-emoticon="${name}"]`);
    }

    /** The emoji rendered in an answer button of a poll. */
    answerEmoji(poll: Locator, name: string): Locator {
        return poll.locator(`button span[data-emoticon="${name}"]`);
    }

    /** Text shown in the poll, e.g. a voter or an answer that must (not) render as plain text. */
    text(poll: Locator, text: string, exact = true): Locator {
        return poll.getByText(text, {exact});
    }
}
