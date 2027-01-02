// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// ***************************************************************
// - [#] indicates a test step (e.g. # Go to a page)
// - [*] indicates an assertion (e.g. * Check the title)
// - Use element ID when selecting an element. Create one if none.
// ***************************************************************

// Stage: @prod
// Group: @channels @account_setting

describe('Profile > Display > Timezone empty automatic value', () => {
    const emptyAutomaticTimezone = {
        automaticTimezone: '',
        manualTimezone: '',
        useAutomaticTimezone: 'true',
    };

    before(() => {
        // # Create and visit off-topic
        cy.apiInitSetup({loginAfter: true}).then(({offTopicUrl}) => {
            cy.visit(offTopicUrl);
        });
    });

    it('shows the Timezone option when timezone is empty automatic', () => {
        // # Set timezone to the default empty automatic value
        cy.apiPatchMe({timezone: emptyAutomaticTimezone}).then(({user}) => {
            expect(user.timezone.automaticTimezone).to.equal('');
            expect(user.timezone.manualTimezone).to.equal('');
            expect(user.timezone.useAutomaticTimezone).to.equal('true');

            // # Keep the stored timezone at the empty automatic value while Display Settings is open
            cy.intercept('PUT', '**/api/v4/users/me/patch', (req) => {
                if (req.body?.timezone) {
                    req.reply({
                        statusCode: 200,
                        body: {
                            ...user,
                            timezone: emptyAutomaticTimezone,
                        },
                    });
                    return;
                }
                req.continue();
            }).as('keepEmptyTimezone');
        });

        // # Reload so the client loads the empty automatic timezone
        cy.reload();

        // * Verify the stored timezone is still the empty automatic value
        cy.apiGetMe().then(({user}) => {
            expect(user.timezone.automaticTimezone).to.equal('');
            expect(user.timezone.manualTimezone).to.equal('');
            expect(user.timezone.useAutomaticTimezone).to.equal('true');
        });

        // # Go to Display section of Settings
        cy.uiOpenSettingsModal('Display');

        // * Verify the Timezone option is shown
        cy.contains('.setting-list-item', 'Timezone').should('be.visible');
        cy.get('#timezoneEdit').should('be.visible');

        // # Close Settings modal
        cy.uiClose();
    });
});
