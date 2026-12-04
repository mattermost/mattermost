// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// ***************************************************************
// - [#] indicates a test step (e.g. # Go to a page)
// - [*] indicates an assertion (e.g. * Check the title)
// - Use element ID when selecting an element. Create one if none.
// ***************************************************************

// Stage: @prod
// Group: @channels @accessibility @smoke

import * as TIMEOUTS from '@/fixtures/timeouts';

describe('Verify Accessibility Support in Channel Sidebar Navigation', () => {
    let testUser: Cypress.UserProfile;
    let testTeam: Cypress.Team;
    let testChannel: Cypress.Channel;
    let offTopicUrl: string;

    before(() => {
        let otherUser: Cypress.UserProfile;
        let otherChannel: Cypress.Channel;

        cy.apiInitSetup({promoteNewUserAsAdmin: true}).then(({team, channel, user, offTopicUrl: url}) => {
            testUser = user;
            testTeam = team;
            testChannel = channel;
            offTopicUrl = url;
            return cy.apiCreateChannel(testTeam.id, 'test', 'Test');
        }).then(({channel}) => {
            otherChannel = channel;
            return cy.apiAddUserToChannel(otherChannel.id, testUser.id);
        }).then(() => {
            return cy.apiCreateUser({prefix: 'other'});
        }).then(({user}) => {
            otherUser = user;
            return cy.apiAddUserToTeam(testTeam.id, otherUser.id);
        }).then(() => {
            return cy.apiAddUserToChannel(testChannel.id, otherUser.id);
        }).then(() => {
            return cy.apiAddUserToChannel(otherChannel.id, otherUser.id);
        }).then(() => {
            // # Post messages to have unread messages to test user
            for (let index = 0; index < 5; index++) {
                cy.postMessageAs({sender: otherUser, message: 'This is an old message', channelId: otherChannel.id});
            }
        });
    });

    beforeEach(() => {
        // # Login as test user and visit the off-topic channel
        cy.apiLogin(testUser);
        (cy as any).apiSaveSidebarSettingPreference();
        cy.visit(offTopicUrl);
        cy.get('#postListContent').should('be.visible');
    });

    it('MM-T1470 Verify Tab Support in Channels section', () => {
        // # Create some Public Channels
        Cypress._.times(2, () => {
            cy.apiCreateChannel(testTeam.id, 'public', 'public');
        });

        // # Wait for few seconds
        cy.wait(TIMEOUTS.ONE_SEC);

        // # Press tab to the Add Public Channel button
        cy.uiGetLHSAddChannelButton().focus().tab().tab({shift: true});

        // * Verify if the Plus button has focus
        cy.uiGetLHSAddChannelButton().should('be.focused');
        cy.focused().tab();

        // * Verify if the Plus button has focus
        cy.findByRole('button', {name: 'Find Channels'}).should('be.focused');
        cy.focused().tab();

        // * Verify if focus changes to different channels in Unread section
        cy.get('.SidebarChannel.unread').each((el) => {
            cy.wrap(el).find('.unread-title').should('be.focused');
            cy.focused().tab().tab();
        });

        cy.focused().parent().next().find('.SidebarChannel').each((el, i) => {
            if (i === 0) {
                cy.focused().findByText('CHANNELS');
                cy.focused().tab().tab();
            }

            // * Verify if focus changes to different channels in Channels section
            cy.wrap(el).find('.SidebarLink').should('be.focused');
            cy.focused().tab().tab();
        });
    });

    it('MM-T1473 Verify Tab Support in Unreads section', () => {
        // # Press tab from the Main Menu button
        cy.uiGetLHSAddChannelButton().focus().tab().tab();

        // * Verify if focus changes to different channels in Unread section
        cy.get('.SidebarChannel.unread').each((el) => {
            cy.wrap(el).find('.unread-title').should('be.focused');
            cy.focused().tab().tab();
        });
    });

    it('MM-T1474 Verify Tab Support in Favorites section', () => {
        // # Mark few channels as Favorites
        markAsFavorite('off-topic');
        markAsFavorite(testChannel.name);

        // # Press tab from the add channel button down to all unread channels
        cy.uiGetLHSAddChannelButton().focus().tab().tab();
        cy.get('.SidebarChannel.unread').each(() => {
            cy.focused().tab().tab();
        });

        // * Verify if focus changes to different channels in Favorite Channels section
        cy.focused().tab().tab().parent().next().find('.SidebarChannel').each((el, i) => {
            if (i === 0) {
                cy.focused().findByText('FAVORITES');
                cy.focused().tab().tab();
            }

            cy.wrap(el).find('.SidebarLink').should('be.focused');
            cy.focused().tab().tab();
        });
    });

    it('MM-T1475 Verify Up & Down Arrow support in Channel Sidebar', () => {
        cy.apiCreateChannel(testTeam.id, 'public', 'Public', 'O');
        cy.apiCreateChannel(testTeam.id, 'private', 'Private', 'P');

        // # Mark few channels as Favorites
        markAsFavorite('off-topic');
        markAsFavorite(testChannel.name);

        // # Press tab from the Main Menu button
        cy.uiGetLHSAddChannelButton().focus().tab().tab().tab();

        // # Press Down Arrow and then Up Arrow
        cy.get('body').type('{downarrow}{uparrow}');

        // * Verify if Unread Channels section has focus
        cy.uiGetLhsSection('UNREADS').should('be.focused');

        // # Press Down Arrow and check the focus
        cy.get('body').type('{downarrow}');

        // * Verify if Favorite Channels section has focus
        cy.uiGetLhsSection('FAVORITES').should('be.focused');

        // # Press Down Arrow and check the focus
        cy.get('body').type('{downarrow}');

        // * Verify if Public Channels section has focus
        cy.uiGetLhsSection('CHANNELS').should('be.focused');

        // # Press Down Arrow and check the focus
        cy.get('body').type('{downarrow}');

        // * Verify if Direct Messages section has focus
        cy.uiGetLhsSection('DIRECT MESSAGES').should('be.focused');
    });
});

describe('Accessibility tests for RHS getting focus after buttons actions', () => {
    let testUser;

    before(() => {
        cy.apiInitSetup().then(({team, user}) => {
            testUser = user;

            // # Login as the test user and visit the town-square channel
            cy.apiLogin(testUser);
            cy.visit(`/${team.name}/channels/town-square`);
            cy.get('#postListContent').should('be.visible');
        });
    });

    beforeEach(() => {
        // # Close the RHS
        cy.uiCloseRHS();
        cy.get('#sidebar-right').should('not.exist');
    });

    afterEach(() => {
        // # Close the RHS
        cy.uiCloseRHS();
        cy.get('#sidebar-right').should('not.exist');
    });

    it('Focus should be on RHS when opening Recent Mentions', () => {
        // # Enter key press on the Recent Mentions button
        cy.findByRole('button', {name: /Recent mentions/i}).focus().realPress('Enter');

        // * Verify RHS is open
        cy.get('#sidebar-right').should('be.visible');

        // * Check that the RHS container is focused. Opening the RHS focuses its first control, and
        // the mentions panel leads with Filters where the other panels lead with Expand.
        cy.findByRole('button', {name: 'Filters'}).should('be.focused');
    });

    it('Focus should be on RHS when opening Saved Messages', () => {
        // # Enter key press on the Saved Messages button
        cy.findByRole('button', {name: /Saved messages/i}).focus().realPress('Enter');

        // * Verify RHS is open
        cy.get('#sidebar-right').should('be.visible');

        // * Check that the RHS container is focused
        cy.findByLabelText('Expand Sidebar Icon').should('be.focused');
    });

    it('Focus should be on RHS when opening Members', () => {
        cy.get('#channelHeaderInfo').should('exist');

        // # Enter key press on the Members button
        cy.get('#member_rhs').should('be.visible').focus().realPress('Enter');

        // * Verify RHS is open
        cy.get('#sidebar-right').should('be.visible');

        // * Check that the RHS container is focused. Opening the RHS focuses its first control, and
        // the members panel leads with Add people for users who can manage members.
        cy.get('.sidebar-right-container').findByRole('button', {name: 'Add people'}).should('be.focused');
    });

    it('Focus should be on RHS when opening Channel files', () => {
        // # Enter key press on the Channel files button
        cy.findByRole('button', {name: /Channel files/i}).focus().realPress('Enter');

        // * Verify RHS is open
        cy.get('#sidebar-right').should('be.visible');

        // * Check that the RHS container is focused
        cy.findByLabelText('Expand Sidebar Icon').should('be.focused');
    });
});

function markAsFavorite(channelName: string) {
    // # Visit the channel
    cy.get(`#sidebarItem_${channelName}`).click();
    cy.get('#postListContent').should('be.visible');

    // # Remove from Favorites if already set
    cy.get('#channelHeaderInfo').then((el) => {
        if (el.find('#toggleFavorite.active').length) {
            cy.get('#toggleFavorite').click();
        }
    });

    // # mark it as Favorite
    cy.get('#toggleFavorite').click();
}
