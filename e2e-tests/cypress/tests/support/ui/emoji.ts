// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChainableT} from '@/types';

Cypress.Commands.add('uiGetEmojiPicker', (): ChainableT<JQuery> => {
    return cy.get('#emojiPicker').should('be.visible');
});

Cypress.Commands.add('uiOpenEmojiPicker', (): ChainableT<JQuery> => {
    cy.get('body').then(($body) => {
        if ($body.find('#emojiPicker:visible').length) {
            cy.get('body').type('{esc}');
        }
    });
    cy.get('#emojiPicker').should('not.exist');

    // Wait for the composer to render. Right after a reload neither control exists yet,
    // and the lookup below does not retry.
    cy.get('#create_post').should(($composer) => {
        expect($composer.find('#emojiPickerButton:visible, [data-testid="agent-composer-menu-button"]:visible').length).to.be.greaterThan(0);
    });

    // The formatting bar holds the emoji button while it is open. The + menu
    // holds the row while the bar is hidden. Prefer the center composer.
    cy.get('body').then(($body) => {
        const centerButton = $body.find('#create_post #emojiPickerButton:visible');
        if (centerButton.length) {
            cy.wrap(centerButton.first()).click();
            return;
        }

        const centerPlus = $body.find('#create_post [data-testid="agent-composer-menu-button"]:visible');
        if (centerPlus.length) {
            cy.wrap(centerPlus.first()).click();
            cy.findByRole('menu', {name: 'Message options'}).should('be.visible');
            cy.findByRole('menuitem', {name: 'Emoji'}).should('be.visible').click();
            return;
        }

        const anyButton = $body.find('#emojiPickerButton:visible');
        if (anyButton.length) {
            cy.wrap(anyButton.first()).click();
            return;
        }

        const anyPlus = $body.find('[data-testid="agent-composer-menu-button"]:visible');
        cy.wrap(anyPlus.first()).click();
        cy.findByRole('menu', {name: 'Message options'}).should('be.visible');
        cy.findByRole('menuitem', {name: 'Emoji'}).should('be.visible').click();
    });
    return cy.get('#emojiPicker').should('be.visible');
});

Cypress.Commands.add('uiOpenCustomEmoji', () => {
    cy.uiOpenEmojiPicker();
    cy.findByText('Custom Emoji').should('be.visible').click();

    cy.url().should('include', '/emoji');
    cy.get('.backstage-header').should('be.visible').and('contain', 'Custom Emoji');
});

declare global {
    // eslint-disable-next-line @typescript-eslint/no-namespace
    namespace Cypress {
        interface Chainable {

            /**
             * Open custom emoji
             *
             * @example
             *   cy.uiOpenCustomEmoji();
             */
            uiGetEmojiPicker(): Chainable;

            /**
             * Open custom emoji
             *
             * @example
             *   cy.uiOpenCustomEmoji();
             */
            uiOpenCustomEmoji(): Chainable;

            /**
             * Open emoji picker
             *
             * @example
             *   cy.uiOpenEmojiPicker();
             */
            uiOpenEmojiPicker(): Chainable;
        }
    }
}
