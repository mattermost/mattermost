// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// ***************************************************************
// - [#] indicates a test step (e.g. # Go to a page)
// - [*] indicates an assertion (e.g. * Check the title)
// - Use element ID when selecting an element. Create one if none.
// ***************************************************************

// Stage: @prod
// Group: @channels @account_setting

// TODO: Remove import once e2e/cypress/tests/support/index.ts is converted to Typescript.
import 'cypress-file-upload';

import * as TIMEOUTS from '@/fixtures/timeouts';

describe('Profile > Profile Settings > Profile Picture', () => {
    before(() => {
        cy.apiInitSetup({loginAfter: true}).then(({offTopicUrl}) => {
            cy.visit(offTopicUrl);
        });
    });

    it('MM-T2080 Can remove profile pic', () => {
        const customImageFile = 'mattermost-icon.png';
        const customImageMatch = 'image?_=';

        // * Verify the default profile image is shown first
        cy.uiGetProfileHeader().
            find('.Avatar').
            should('have.attr', 'src').
            and('not.include', customImageMatch);

        // # Go to Profile
        cy.uiOpenProfileModal('Profile Settings');

        // # Click "Edit" to the right of "Profile Picture"
        cy.get('#pictureEdit').should('be.visible').click();

        // # Upload and save profile picture
        cy.findByTestId('uploadPicture').attachFile(customImageFile);
        cy.uiSave().wait(TIMEOUTS.HALF_SEC);

        // # Close modal
        cy.get('body').type('{esc}');

        // * Profile picture is updated and finished loading
        cy.uiGetProfileHeader().
            find('.Avatar').
            should(($img) => {
                expect($img.attr('src')).to.include(customImageMatch);
                expect(($img[0] as HTMLImageElement).naturalWidth).to.be.greaterThan(0);
            }).
            invoke('attr', 'src').
            as('customProfilePictureSrc');

        cy.get<string>('@customProfilePictureSrc').then((customSrc) => {
            return cy.request({url: customSrc, encoding: 'binary'} as unknown as Partial<Cypress.RequestOptions>).
                its('body').
                as('customProfilePictureBytes');
        });

        // # Go to Profile
        cy.uiOpenProfileModal('Profile Settings');

        // # Click "Edit" to the right of "Profile Picture"
        cy.get('#pictureEdit').should('be.visible').click();

        // # Remove profile picture
        cy.findByTestId('removeSettingPicture').click();
        cy.uiSave().wait(TIMEOUTS.HALF_SEC);

        // * Check that we are back in the "General" section of the Profile
        cy.get('#pictureEdit').should('be.visible');

        // # Close modal
        cy.get('body').type('{esc}');

        // * Verify reset uses a negative cache-busting timestamp, differs from the custom URL,
        // * has finished loading, and no longer serves the uploaded picture bytes
        cy.uiGetProfileHeader().
            find('.Avatar').
            should(($img) => {
                const el = $img[0] as HTMLImageElement;
                expect(el.getAttribute('src')).to.match(/image\?_=-\d+$/);
                expect(el.naturalWidth).to.be.greaterThan(0);
            }).
            invoke('attr', 'src').
            then((resetSrc) => {
                cy.get<string>('@customProfilePictureSrc').then((customSrc) => {
                    expect(resetSrc).to.not.equal(customSrc);
                });

                return cy.request({url: resetSrc as string, encoding: 'binary'} as unknown as Partial<Cypress.RequestOptions>).
                    then(({body}) => {
                        cy.get('@customProfilePictureBytes').should('not.deep.equal', body);
                    });
            });
    });

    it('MM-T2077 Profile picture: non image file shows error', () => {
        // # Go to Profile
        cy.uiOpenProfileModal('Profile Settings');

        // # Click "Edit" to the right of "Profile Picture"
        cy.get('#pictureEdit').should('be.visible').click();

        // # Upload and save profile picture
        cy.findByTestId('uploadPicture').attachFile('txt-changed-as-png.png');
        cy.uiSave().wait(TIMEOUTS.HALF_SEC);

        // # Verify error message
        cy.get('.has-error').
            should('be.visible').
            and('contain', 'Image limits check failed. Resolution is too high.');
    });
});
