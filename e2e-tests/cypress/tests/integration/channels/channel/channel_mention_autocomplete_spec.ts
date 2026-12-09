// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// ***************************************************************
// - [#] indicates a test step (e.g. # Go to a page)
// - [*] indicates an assertion (e.g. * Check the title)
// - Use element ID when selecting an element. Create one if none.
// ***************************************************************

// Stage: @prod
// Group: @channels @channel

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import * as TIMEOUTS from '@/fixtures/timeouts';

describe('Channel', () => {
    let testTeam: Team;
    let ownChannel: Channel;
    let otherChannel: Channel;
    let testUser: UserProfile;
    let offTopicUrl: string;

    const myChannelsDividerText = 'My Channels';
    const otherChannelsDividerText = 'Other Channels';

    before(() => {
        // # Login as new user and visit off-topic
        cy.apiInitSetup().then(({team, channel, user, offTopicUrl: url}) => {
            testTeam = team;
            ownChannel = channel;
            testUser = user;
            offTopicUrl = url;

            cy.apiCreateChannel(testTeam.id, 'delta-test', 'Delta Channel').then((out) => {
                otherChannel = out.channel;
            });

            cy.apiLogin(testUser);
            cy.visit(offTopicUrl);
        });
    });

    it('Channel autocomplete should have both lists populated correctly', () => {
        // # Type "~"
        cy.uiGetPostTextBox().clear().type('~').wait(TIMEOUTS.HALF_SEC);
        cy.get('#loadingSpinner').should('not.exist');

        // * Should open up suggestion list for channels
        // * Should match each channel item
        cy.get('#suggestionList').should('be.visible').children().as('suggestionList');

        // * Should render "MY CHANNELS" suggestion list group
        cy.get('@suggestionList').get('[role="presentation"]').contains(myChannelsDividerText, {matchCase: false});
        cy.get('@suggestionList').get('[role="option"]').should('contain', ownChannel.display_name);
        cy.get('@suggestionList').get('[role="option"]').should('contain', 'Off-Topic');
        cy.get('@suggestionList').get('[role="option"]').should('contain', 'Town Square');

        // * Should render "OTHER CHANNELS" suggestion list group
        cy.get('@suggestionList').get('[role="presentation"]').contains(otherChannelsDividerText, {matchCase: false});
        cy.get('@suggestionList').get('[role="option"]').should('contain', otherChannel.display_name);
    });

    it('Joining a channel should alter channel mention autocomplete lists accordingly', () => {
        // # Type the /join slash command and wait for the channel to be suggested
        cy.uiGetPostTextBox().clear().wait(TIMEOUTS.HALF_SEC).type(`/join ~${otherChannel.name}`);
        cy.get('#suggestionList').should('be.visible').and('contain', otherChannel.display_name);

        // # Press Enter to complete the channel mention, then Enter again to run the command
        cy.uiGetPostTextBox().type('{enter}').should('have.value', `/join ~${otherChannel.name} `);
        cy.uiGetPostTextBox().type('{enter}').wait(TIMEOUTS.HALF_SEC);

        // * Verify that it redirects into the channel
        cy.url().should('include', `/${testTeam.name}/channels/${otherChannel.name}`);

        // # Type "~"
        cy.uiGetPostTextBox().type('~').wait(TIMEOUTS.HALF_SEC);
        cy.get('#loadingSpinner').should('not.exist');

        // * Should open up suggestion list for channels
        // * Should match each channel
        cy.get('#suggestionList').should('be.visible').children().as('suggestionList');

        // * Should render "MY CHANNELS" suggestion list group
        cy.get('@suggestionList').get('[role="presentation"]').contains(myChannelsDividerText, {matchCase: false});
        cy.get('@suggestionList').get('[role="option"]').should('contain', ownChannel.display_name);
        cy.get('@suggestionList').get('[role="option"]').should('contain', otherChannel.display_name);
        cy.get('@suggestionList').get('[role="option"]').should('contain', 'Off-Topic');
        cy.get('@suggestionList').get('[role="option"]').should('contain', 'Town Square');
    });

    it('Getting removed from a channel should alter channel mention autocomplete lists accordingly', () => {
        // # Remove test user from the test channel
        cy.apiAdminLogin();
        cy.removeUserFromChannel(otherChannel.id, testUser.id).then((res) => {
            expect(res.status).to.equal(200);

            // # Login as test user and visit the test team
            cy.apiLogin(testUser);
            cy.visit(offTopicUrl);

            // # Type "~"
            cy.uiGetPostTextBox().clear().type('~').wait(TIMEOUTS.HALF_SEC);
            cy.get('#loadingSpinner').should('not.exist');

            // * Should open up suggestion list for channels
            // * Should match each channel item
            cy.get('#suggestionList').should('be.visible').children().as('suggestionList');

            // * Should render "MY CHANNELS" suggestion list group
            cy.get('@suggestionList').get('[role="presentation"]').contains(myChannelsDividerText, {matchCase: false});
            cy.get('@suggestionList').get('[role="option"]').should('contain', ownChannel.display_name);
            cy.get('@suggestionList').get('[role="option"]').should('contain', 'Off-Topic');
            cy.get('@suggestionList').get('[role="option"]').should('contain', 'Town Square');

            // * Should render "OTHER CHANNELS" suggestion list group
            cy.get('@suggestionList').get('[role="presentation"]').contains(otherChannelsDividerText, {matchCase: false});
            cy.get('@suggestionList').get('[role="option"]').should('contain', otherChannel.display_name);
        });
    });
});
