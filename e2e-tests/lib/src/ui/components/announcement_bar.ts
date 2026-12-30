// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

/**
 * The announcement banner shown at the top of Channels and the System Console, and its tooltip with the full text.
 */
export default class AnnouncementBar {
    readonly container: Locator;

    readonly closeButton: Locator;
    readonly tooltip: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.closeButton = container.page().locator('.announcement-bar__close');
        this.tooltip = container.page().locator('.announcementBarTooltip');
    }

    /** A link of the banner by its accessible name. */
    link(name: string): Locator {
        return this.container.getByRole('link', {name, exact: true});
    }

    /** The anchor with the given href inside the banner text that matches the pattern. */
    anchorInText(textPattern: RegExp, href: string): Locator {
        return this.container.getByText(textPattern).locator(`a[href="${href}"]`);
    }

    /** Text of the tooltip that matches the pattern. */
    tooltipText(textPattern: RegExp): Locator {
        return this.tooltip.getByText(textPattern);
    }

    /** A link of the tooltip by its accessible name. */
    tooltipLink(name: string): Locator {
        return this.tooltip.getByRole('link', {name});
    }

    async hover() {
        await this.container.hover();
    }

    /** Moves the pointer away from the banner so its tooltip closes. */
    async moveMouseAway() {
        await this.container.page().mouse.move(0, 400);
    }

    async close() {
        await this.closeButton.click();
    }
}
