// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// ***************************************************************
// - [#] indicates a test step (e.g. # Go to a page)
// - [*] indicates an assertion (e.g. * Check the title)
// - Use element ID when selecting an element. Create one if none.
// ***************************************************************

// Stage: @prod
// Group: @channels @enterprise @system_console

import * as TIMEOUTS from '@/fixtures/timeouts';

describe('Archived channels', () => {
    let testChannel;
    let testPrivateChannel;

    before(() => {
        cy.apiRequireLicense();

        cy.apiInitSetup({
            channelPrefix: {name: '000-archive', displayName: '000 Archive Test'},
        }).then(({channel, team}) => {
            testChannel = channel;

            // # Archive the public channel
            cy.apiDeleteChannel(testChannel.id);

            // # Create and archive a private channel with a prefix to ensure proper sorting
            cy.apiCreateChannel(team.id, '000-private-archive', '000 Private Archive Test', 'P').then(({channel: privateChannel}) => {
                testPrivateChannel = privateChannel;
                cy.apiDeleteChannel(privateChannel.id);
            });
        });
    });

    it('are present in the channels list view', () => {
        // # Go to the channels list view
        cy.visit('/admin_console/user_management/channels');

        // * Verify the archived channel is visible
        cy.findByText(testChannel.display_name, {timeout: TIMEOUTS.ONE_MIN}).should('be.visible');

        // * Verify the deleted channel displays the correct icon
        cy.findByTestId(`${testChannel.name}-archive-icon`).should('be.visible');
    });

    it('appear in the search results of the channels list view', () => {
        // # Go to the channels list view
        cy.visit('/admin_console/user_management/channels');

        // # Search for the archived channel
        cy.findByTestId('searchInput', {timeout: TIMEOUTS.ONE_MIN}).type(`${testChannel.display_name}{enter}`);

        // * Verify the archived channel is in the results
        cy.findByText(testChannel.display_name).should('be.visible');
    });

    it('display an unarchive button and a limited set of other UI elements', () => {
        // # Go to the channel details view
        cy.visit(`/admin_console/user_management/channels/${testChannel.id}`);

        // * Verify the Unarchive Channel button is visible
        cy.findByRole('button', {name: 'Unarchive Channel', timeout: TIMEOUTS.TWO_SEC}).should('be.visible').should('be.enabled');

        // * Verify that only the profile and the privacy control are visible
        cy.get('.AdminPanel').should('be.visible').and('have.length', 2);
        cy.get('#channel_manage').within(() => {
            cy.findByRole('button', {name: 'Public'}).scrollIntoView().should('be.visible');
            cy.findByRole('button', {name: 'Private'}).scrollIntoView().should('be.visible');
            cy.findByRole('switch').should('not.exist');
        });
    });

    it('can be unarchived', () => {
        // # Go to the channel details view
        cy.visit(`/admin_console/user_management/channels/${testChannel.id}`);

        // # Click Unarchive Channel button
        cy.findByRole('button', {name: 'Unarchive Channel', timeout: TIMEOUTS.TWO_SEC}).click();

        // * Verify the Archive Channel button is visible
        cy.findByRole('button', {name: 'Archive Channel', timeout: TIMEOUTS.TWO_SEC}).should('be.visible');

        // * Verify that the other widget appears
        cy.get('.AdminPanel').should('be.visible').should('have.length', 5);

        // # Save and wait for redirect
        cy.get('#saveSetting').click();
        cy.get('.DataGrid', {timeout: TIMEOUTS.TWO_SEC}).scrollIntoView().should('be.visible');

        // * Verify via the API that the channel is unarchived
        cy.apiGetChannel(testChannel.id).then(({channel}) => {
            expect(channel.delete_at).to.eq(0);
        });
    });

    it('display archive icon for public archived channels in channel list', () => {
        // # Go to the channels list view
        cy.visit('/admin_console/user_management/channels');

        // * Verify the archived public channel is visible
        cy.findByText(testChannel.display_name, {timeout: TIMEOUTS.ONE_MIN}).should('be.visible');

        // * Verify the archive icon is displayed
        cy.findByTestId(`${testChannel.name}-archive-icon`).should('be.visible');
    });

    it('display archive-lock icon for private archived channels in channel list', () => {
        // # Go to the channels list view
        cy.visit('/admin_console/user_management/channels');

        // * Verify the archived private channel is visible
        cy.findByText(testPrivateChannel.display_name, {timeout: TIMEOUTS.ONE_MIN}).should('be.visible');

        // * Verify the archive icon is displayed for private channel
        cy.findByTestId(`${testPrivateChannel.name}-archive-icon`).should('be.visible');
    });
});
