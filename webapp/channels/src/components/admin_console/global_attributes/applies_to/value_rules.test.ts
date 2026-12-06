// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyBoundsRule, PropertyFieldMutability} from '@mattermost/types/properties';

import {DEFAULT_VALUE_RULES, buildValueRulesPayload, parseValueRules, withoutRankRules} from './value_rules';
import type {ChangeChoice, LimitChoice} from './value_rules';

const belowParent: PropertyBoundsRule = {operator: 'at_or_below', reference: 'parent'};
const aboveParent: PropertyBoundsRule = {operator: 'at_or_above', reference: 'parent'};
const aboveSelf: PropertyBoundsRule = {operator: 'at_or_above', reference: 'self'};
const belowSelf: PropertyBoundsRule = {operator: 'at_or_below', reference: 'self'};

describe('value rules', () => {
    describe('every choice round-trips', () => {
        const limits: LimitChoice[] = ['none', 'at_or_below_parent'];
        const changes: ChangeChoice[] = ['mutable', 'raise_only', 'lower_only', 'write_once', 'set_on_create'];

        for (const limit of limits) {
            for (const change of changes) {
                it(`${limit} / ${change}`, () => {
                    const payload = buildValueRulesPayload({...DEFAULT_VALUE_RULES, limit, change});
                    const parsed = parseValueRules(payload);

                    expect(parsed.limit).toBe(limit);
                    expect(parsed.change).toBe(change);
                    expect(buildValueRulesPayload(parsed)).toEqual(payload);
                });
            }
        }
    });

    it('builds each choice into the server shape', () => {
        expect(buildValueRulesPayload({...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent', change: 'raise_only'})).toEqual({
            bounds: [belowParent, aboveSelf],
            mutability: 'mutable',
        });
        expect(buildValueRulesPayload({...DEFAULT_VALUE_RULES, change: 'lower_only'})).toEqual({bounds: [belowSelf], mutability: 'mutable'});
        expect(buildValueRulesPayload({...DEFAULT_VALUE_RULES, change: 'write_once'})).toEqual({bounds: [], mutability: 'write_once'});
    });

    it('unlocks and clears with explicit values', () => {
        const locked = parseValueRules({bounds: [belowParent, aboveSelf], mutability: 'mutable'});

        expect(buildValueRulesPayload({...locked, limit: 'none', change: 'mutable'})).toEqual({bounds: [], mutability: 'mutable'});

        const writeOnce = parseValueRules({mutability: 'write_once'});
        expect(buildValueRulesPayload({...writeOnce, change: 'mutable'})).toEqual({bounds: [], mutability: 'mutable'});
    });

    it('reads a field with no settings as no limit and mutable', () => {
        expect(parseValueRules({})).toEqual(DEFAULT_VALUE_RULES);
    });

    describe('a rule the rows cannot show survives a save', () => {
        it.each<[string, PropertyBoundsRule[], PropertyFieldMutability | undefined, LimitChoice, ChangeChoice]>([
            ['a parent rule other than at_or_below', [aboveParent], undefined, 'custom', 'mutable'],
            ['both self rules', [aboveSelf, belowSelf], undefined, 'none', 'custom'],
            ['an unknown operator on parent', [{operator: 'equals', reference: 'parent'}], undefined, 'custom', 'mutable'],
            ['an unknown operator on self', [{operator: 'equals', reference: 'self'}], undefined, 'none', 'custom'],
            ['a self rule beside a lock', [aboveSelf], 'write_once', 'none', 'custom'],
            ['an unknown mutability', [], 'frozen' as PropertyFieldMutability, 'none', 'custom'],
        ])('%s', (_, bounds, mutability, limit, change) => {
            const parsed = parseValueRules({bounds, mutability});

            expect(parsed.limit).toBe(limit);
            expect(parsed.change).toBe(change);
            expect(buildValueRulesPayload(parsed)).toEqual({bounds, mutability: mutability ?? 'mutable'});
        });

        it('keeps a rule with an unknown reference whatever either row picks', () => {
            const writer: PropertyBoundsRule = {operator: 'at_or_below', reference: 'writer'};
            const parsed = parseValueRules({bounds: [writer, aboveSelf]});

            expect(parsed.change).toBe('raise_only');
            expect(buildValueRulesPayload({...parsed, limit: 'at_or_below_parent', change: 'mutable'})).toEqual({
                bounds: [belowParent, writer],
                mutability: 'mutable',
            });
        });

        it('replaces the row it belongs to once the admin picks something else', () => {
            const parsed = parseValueRules({bounds: [aboveParent, aboveSelf, belowSelf]});

            expect(buildValueRulesPayload({...parsed, limit: 'none'})).toEqual({bounds: [aboveSelf, belowSelf], mutability: 'mutable'});
            expect(buildValueRulesPayload({...parsed, change: 'write_once'})).toEqual({bounds: [aboveParent], mutability: 'write_once'});
        });
    });

    it('drops only the rank choices when the attribute stops being a rank', () => {
        expect(withoutRankRules({...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent', change: 'raise_only'})).toMatchObject({limit: 'none', change: 'mutable'});
        expect(withoutRankRules({...DEFAULT_VALUE_RULES, change: 'lower_only'})).toMatchObject({change: 'mutable'});
        expect(withoutRankRules({...DEFAULT_VALUE_RULES, change: 'write_once'})).toMatchObject({change: 'write_once'});
    });

    it('drops stored rank rules the rows can\'t show when the attribute stops being a rank', () => {
        // A capped-from-below limit and both self rules at once: every operator compares ranks.
        const rules = withoutRankRules(parseValueRules({bounds: [aboveParent, belowParent, aboveSelf, belowSelf]}));

        expect(rules).toMatchObject({limit: 'none', change: 'mutable', storedBounds: []});
        expect(buildValueRulesPayload(rules)).toEqual({bounds: [], mutability: 'mutable'});
    });

    it('keeps a stored rule or mutability it doesn\'t know when the attribute stops being a rank', () => {
        const unknownParent = {operator: 'matches', reference: 'parent'} as unknown as PropertyBoundsRule;
        const unknownMutability = 'locked_later' as PropertyFieldMutability;
        const rules = withoutRankRules(parseValueRules({bounds: [unknownParent, aboveParent, aboveSelf, belowSelf], mutability: unknownMutability}));

        expect(rules).toMatchObject({limit: 'custom', change: 'custom'});
        expect(buildValueRulesPayload(rules)).toEqual({bounds: [unknownParent], mutability: unknownMutability});
    });
});
