// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {resolveOptionChipColors} from 'utils/property_option_colors';

import {chipColorStyle, getOptionsChipColors, getPostAttributeChipColors} from './post_attribute_chip_colors';

describe('getPostAttributeChipColors', () => {
    test('derives the text colour from a six-digit hex background', () => {
        expect(getPostAttributeChipColors('#C8102E')).toEqual({backgroundColor: '#C8102E', color: '#FFFFFF'});
        expect(getPostAttributeChipColors('#F7EA48')).toEqual({backgroundColor: '#F7EA48', color: '#000000'});
    });

    test('adds the missing # to a hex without one', () => {
        expect(getPostAttributeChipColors('C8102E')).toEqual({backgroundColor: '#C8102E', color: '#FFFFFF'});
    });

    test.each([
        ['three-digit hex', '#f00'],
        ['eight-digit hex', '#C8102E00'],
        ['six characters that are not hex', 'zzzzzz'],
        ['an unknown name', 'chartreuse'],
        ['an empty string', ''],
        ['undefined', undefined],
    ])('keeps the neutral chip for %s', (_, color) => {
        expect(getPostAttributeChipColors(color)).toBeUndefined();
    });

    test('resolves a boards palette name and a content flagging name through the shared resolver', () => {
        expect(getPostAttributeChipColors('red')).toEqual(resolveOptionChipColors('red'));
        expect(getPostAttributeChipColors('red')).not.toBe(resolveOptionChipColors());
        expect(getPostAttributeChipColors('dark_red')).toEqual(resolveOptionChipColors('dark_red'));
        expect(getPostAttributeChipColors('dark_red')).toEqual({backgroundColor: 'var(--error-text)', color: '#FFF'});
    });

    test.each(['light_grey', 'light_gray'])('keeps the neutral chip for %s', (name) => {
        expect(getPostAttributeChipColors(name)).toBeUndefined();
    });
});

describe('getOptionsChipColors', () => {
    const red = {key: 'opt_red', label: 'RED', color: '#C8102E'};
    const blue = {key: 'opt_blue', label: 'BLUE', color: '#0033A0'};

    test('answers the colours of the only option', () => {
        expect(getOptionsChipColors([red])).toEqual({backgroundColor: '#C8102E', color: '#FFFFFF'});
    });

    test.each([
        ['no options', []],
        ['two coloured options', [red, blue]],
    ])('keeps the neutral chip for %s', (_, chips) => {
        expect(getOptionsChipColors(chips)).toBeUndefined();
    });
});

describe('chipColorStyle', () => {
    test('sets the two variables the coloured classes read', () => {
        expect(chipColorStyle({backgroundColor: '#C8102E', color: '#FFFFFF'})).toEqual({
            '--post-attribute-chip-bg': '#C8102E',
            '--post-attribute-chip-color': '#FFFFFF',
        });
    });

    test('renders no style for a neutral chip', () => {
        expect(chipColorStyle(undefined)).toBeUndefined();
    });
});
