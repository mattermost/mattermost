// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @jest-environment node
 */

const fs = require('fs');
const path = require('path');

const {format} = require('./formatter');

const CATALOG = path.join(__dirname, '..', 'src', 'i18n', 'en.json');

describe('formatter.format', () => {
    let catalog;

    beforeEach(() => {
        const readFileSync = fs.readFileSync;
        jest.spyOn(fs, 'readFileSync').mockImplementation((file, ...rest) => {
            if (file === CATALOG) {
                return JSON.stringify(catalog);
            }
            return readFileSync(file, ...rest);
        });
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    const description = (recorded, extracted) => {
        catalog = {'admin.title': recorded};
        return format({'admin.title': extracted})['admin.title'].description;
    };

    test.each([
        ['the English is unchanged', 'Backend type:'],
        ['only the case changed', 'Backend Type:'],
        ['only the punctuation changed', 'Backend type'],
        ['only the whitespace changed', 'Backend  type: '],
    ])('carries the recorded description forward when %s', (_, defaultMessage) => {
        expect(description(
            {defaultMessage: 'Backend type:', description: 'Label of the search backend dropdown'},
            {defaultMessage},
        )).toBe('Label of the search backend dropdown');
    });

    test.each([
        ['a word changed', 'Backend type:', 'Search engine:'],
        ['a variable was renamed', 'Removed {count}', 'Removed {name}'],
    ])('empties the recorded description when %s', (_, before, after) => {
        expect(description(
            {defaultMessage: before, description: 'Written for the old English'},
            {defaultMessage: after},
        )).toBe('');
    });

    test('keeps a description written in source even when the English changed', () => {
        expect(description(
            {defaultMessage: 'Backend type:', description: 'Old description'},
            {defaultMessage: 'Search engine:', description: 'Label of the search engine dropdown'},
        )).toBe('Label of the search engine dropdown');
    });

    test('is stable once the reworded English is in en.json', () => {
        expect(description(
            {defaultMessage: 'Search engine:', description: 'Rewritten for the new label'},
            {defaultMessage: 'Search engine:'},
        )).toBe('Rewritten for the new label');
    });

    test('gives a new key an empty description', () => {
        catalog = {};
        expect(format({'admin.new': {defaultMessage: 'New'}})['admin.new']).toEqual({defaultMessage: 'New', description: ''});
    });
});
