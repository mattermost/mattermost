// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {renderHook} from '@testing-library/react';

import type {FieldType, PropertyField, PropertyValue} from '@mattermost/types/properties';

import {
    MAX_VISIBLE_CHIPS,
    MIN_CHIP_WIDTH,
    fitChips,
    hasChipContent,
    hasPostAttributeContent,
    hasValueControl,
    isChipVisible,
    isFieldValueVisible,
    splitComposerAttributes,
    useAddableAttributes,
    useModalAttributes,
} from './utils';

// Every name these tests store as a value. An option-bearing field only earns a
// chip for a value that resolves to one of its options, so the fixture has to
// define them or nothing would render.
const OPTIONS = [
    {id: 'opt_secret', name: 'SECRET'},
    {id: 'opt_internal', name: 'INTERNAL'},
    {id: 'opt_restricted', name: 'RESTRICTED'},
    {id: 'opt_confidential', name: 'CONFIDENTIAL'},
    {id: 'opt_execution', name: 'Execution'},
];

function makeField(overrides: Partial<PropertyField> = {}): PropertyField {
    const {attrs, ...rest} = overrides;

    return {
        id: 'field_1',
        group_id: 'group_1',
        name: 'classification',
        type: 'select',
        target_id: '',
        target_type: 'system',
        object_type: 'post',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: 'user_1',
        updated_by: 'user_1',
        ...rest,

        // Merged, not replaced: an override that sets `visibility` still needs the
        // options, or the value it stores would resolve to nothing.
        attrs: {options: OPTIONS, ...attrs},
    } as PropertyField;
}

function makeValue(value: unknown, fieldId = 'field_1'): PropertyValue<unknown> {
    return {
        id: `value_${fieldId}`,
        target_id: 'post_1',
        target_type: 'post',
        group_id: 'group_1',
        field_id: fieldId,
        value,
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: 'user_1',
        updated_by: 'user_1',
    };
}

describe('hasChipContent', () => {
    it('is false for a missing value', () => {
        expect(hasChipContent(makeField(), undefined)).toBe(false);
    });

    it.each([
        ['null', null],
        ['an empty string', ''],
        ['an empty array', []],
    ])('is zero for %s', (_label, raw) => {
        expect(hasChipContent(makeField(), makeValue(raw))).toBe(false);
    });

    it('is one for a single-valued field whose value resolves to an option', () => {
        expect(hasChipContent(makeField(), makeValue('SECRET'))).toBe(true);
    });

    // The chip *is* the option: both its text and its colour come from the option
    // definition, so a value naming an option the channel no longer defines has
    // nothing to render. Counting it would spend a chip slot on nothing and, when
    // it is the post's only attribute, leave an empty chip row on screen.
    it('is zero when the value names an option that no longer exists', () => {
        expect(hasChipContent(makeField(), makeValue('WITHDRAWN'))).toBe(false);
    });

    // A post attribute keeps its options on the field, so a field with none left
    // had every option deleted: the stored id names nothing and spends no slot.
    // After a reload the server leaves the empty list out altogether, so both
    // shapes have to count nothing.
    it.each([
        ['an empty options list', {options: []}],
        ['no options list', {}],
    ])('counts nothing on a field with %s', (_, attrs) => {
        expect(hasChipContent({...makeField(), attrs}, makeValue('opt_secret'))).toBe(false);
    });

    // A field with too many options to send arrives with none and the marker
    // set: its value is drawn as stored, so it spends its slots.
    it('counts the stored entries of a field whose options the server withheld', () => {
        const attrs = {options_omitted: true, options_count: 1500};

        expect(hasChipContent({...makeField(), attrs}, makeValue('opt_secret'))).toBe(true);
        expect(hasChipContent({...makeField({type: 'multiselect'}), attrs}, makeValue(['opt_a', 'opt_b']))).toBe(true);
    });

    it('counts only the resolvable entries of a multiselect', () => {
        const field = makeField({type: 'multiselect'});

        expect(hasChipContent(field, makeValue(['SECRET', 'WITHDRAWN', 'INTERNAL']))).toBe(true);
        expect(hasChipContent(field, makeValue(['WITHDRAWN', 'RETIRED']))).toBe(false);
    });

    it('counts a rank field by its options, the same as a select', () => {
        expect(hasChipContent(makeField({type: 'rank'}), makeValue('SECRET'))).toBe(true);
        expect(hasChipContent(makeField({type: 'rank'}), makeValue('WITHDRAWN'))).toBe(false);
    });

    it('is false for a set date field, which has no renderer', () => {
        expect(hasChipContent(makeField({type: 'date' as FieldType}), makeValue(1642694400000))).toBe(false);
    });

    // Every text subtype renders — the specialised ones through their own
    // renderer, anything else as the stored string — so each earns its chip.
    it.each([
        ['plain', undefined],
        ['post', 'post'],
        ['channel', 'channel'],
        ['team', 'team'],
        ['timestamp', 'timestamp'],
        ['one this client does not know', 'not_a_subtype'],
    ])('is one for a %s text subtype', (_label, subType) => {
        const field = makeField({type: 'text' as FieldType, attrs: subType ? {subType} : {}});
        expect(hasChipContent(field, makeValue('MM-1'))).toBe(true);
    });

    /*
     * One slot per stored id, where the option branch counts only the entries
     * that still resolve. The asymmetry is deliberate: an option resolves
     * synchronously against the field, a user id does not, so a count taken now
     * cannot tell a deleted user from one whose profile has not arrived.
     */
    it('counts every stored entry of a multiuser, whether or not the user resolves', () => {
        const field = makeField({type: 'multiuser' as FieldType});

        expect(hasChipContent(field, makeValue(['user_1', 'user_2', 'user_3']))).toBe(true);
        expect(hasChipContent(field, makeValue(['user_1']))).toBe(true);

        // No profile fixture is loaded here at all, so all three ids are
        // unresolvable — and all three still count.
        expect(hasChipContent(field, makeValue(['nobody_1', 'nobody_2']))).toBe(true);

        // A bare value normalises to a one-entry list; an empty one is unset.
        expect(hasChipContent(field, makeValue('user_1'))).toBe(true);
        expect(hasChipContent(field, makeValue([]))).toBe(false);
    });

    // An empty entry names no user, so it is not a stored id. The hover card and
    // the value control already skip it; counting it here would spend a slot on
    // a `Someone` chip that neither of them shows.
    it('does not count empty entries of a multiuser', () => {
        const field = makeField({type: 'multiuser' as FieldType});

        expect(hasChipContent(field, makeValue(['u1', '', null]))).toBe(true);
        expect(hasChipContent(field, makeValue(['', undefined]))).toBe(false);
    });

    // A field with no options has no option to resolve against, so a set value is
    // a chip on its own terms.
    it('is one for a set field that carries no options', () => {
        expect(hasChipContent(makeField({type: 'text'}), makeValue('free text'))).toBe(true);
        expect(hasChipContent(makeField({type: 'text'}), makeValue(0))).toBe(true);
        expect(hasChipContent(makeField({type: 'user'}), makeValue('user_1'))).toBe(true);
    });
});

describe('isChipVisible', () => {
    it('hides a hidden field even when it is set', () => {
        expect(isChipVisible(makeField({attrs: {visibility: 'hidden'}}), makeValue('SECRET'))).toBe(false);
    });

    // `always` promises a chip with no content to put in it, and there is no edit
    // affordance to make that chip useful, so it behaves as `when_set`.
    it('renders nothing for an always field with no value', () => {
        expect(isChipVisible(makeField({attrs: {visibility: 'always'}}), undefined)).toBe(false);
        expect(isChipVisible(makeField({attrs: {visibility: 'always'}}), makeValue(''))).toBe(false);
    });

    it('shows an always field that is set', () => {
        expect(isChipVisible(makeField({attrs: {visibility: 'always'}}), makeValue('SECRET'))).toBe(true);
    });

    it('treats an absent visibility as when_set', () => {
        expect(isChipVisible(makeField(), makeValue('SECRET'))).toBe(true);
        expect(isChipVisible(makeField(), undefined)).toBe(false);
    });

    // Same rule as `hasChipContent`, reached through the filter the row actually runs:
    // a value the renderer cannot turn into a chip is indistinguishable from unset.
    it('hides a field whose value names an option that no longer exists', () => {
        expect(isChipVisible(makeField(), makeValue('WITHDRAWN'))).toBe(false);
        expect(isChipVisible(makeField({attrs: {visibility: 'always'}}), makeValue('WITHDRAWN'))).toBe(false);
    });

    it('shows a multiselect when at least one entry still resolves', () => {
        const field = makeField({type: 'multiselect'});

        expect(isChipVisible(field, makeValue(['WITHDRAWN', 'SECRET']))).toBe(true);
        expect(isChipVisible(field, makeValue(['WITHDRAWN']))).toBe(false);
    });

    it('hides a set date field, which has no renderer', () => {
        expect(isChipVisible(makeField({type: 'date' as FieldType}), makeValue(1642694400000))).toBe(false);
        expect(isChipVisible(makeField({type: 'date' as FieldType, attrs: {visibility: 'always'}}), makeValue(1642694400000))).toBe(false);
    });

    it('shows a set multiuser field, which now has a renderer', () => {
        const field = makeField({type: 'multiuser' as FieldType});

        expect(isChipVisible(field, makeValue(['user_1', 'user_2']))).toBe(true);
        expect(isChipVisible(makeField({type: 'multiuser' as FieldType, attrs: {visibility: 'always'}}), makeValue(['user_1']))).toBe(true);

        // Still nothing to show when nothing is stored, and `hidden` still wins.
        expect(isChipVisible(field, makeValue([]))).toBe(false);
        expect(isChipVisible(makeField({type: 'multiuser' as FieldType, attrs: {visibility: 'hidden'}}), makeValue(['user_1']))).toBe(false);
    });

    it('hides a multiuser whose only entry is empty', () => {
        expect(isChipVisible(makeField({type: 'multiuser' as FieldType}), makeValue(['']))).toBe(false);
    });

    it('treats an unrecognised visibility as when_set', () => {
        const field = makeField({attrs: {visibility: 'sometimes'}});
        expect(isChipVisible(field, makeValue('SECRET'))).toBe(true);
        expect(isChipVisible(field, makeValue(''))).toBe(false);
    });
});

describe('isFieldValueVisible', () => {
    it('does not show a when_set multiuser whose only entry is empty', () => {
        const field = makeField({type: 'multiuser' as FieldType, attrs: {visibility: 'when_set'}});

        expect(isFieldValueVisible(field, makeValue(['']))).toBe(false);
        expect(isFieldValueVisible(field, makeValue(['user_1']))).toBe(true);
    });
});

describe('fitChips', () => {
    // Every chip 50px wide, the "+N" badge 30px, a 4px gap.
    const measurements = (chips: number[] = [50, 50, 50]) => ({chips, overflow: 30, gap: 4});

    it('shows at most three chips however much room there is, and counts the rest as overflow', () => {
        expect(MAX_VISIBLE_CHIPS).toBe(3);
        expect(fitChips(5, measurements(), 10000)).toEqual({count: 3, overflow: 2});
    });

    it('shows every chip, and no badge, when they all fit', () => {
        // 3 x 50 + 2 x 4 = 158. Nothing is hidden, so nothing is reserved for the badge.
        expect(fitChips(3, measurements(), 158)).toEqual({count: 3, overflow: 0});
        expect(fitChips(2, measurements([50, 50]), 104)).toEqual({count: 2, overflow: 0});
    });

    it('shows fewer chips when they do not fit, keeping room for the badge', () => {
        // Three chips need 158 and nothing hidden; with a fourth attribute the badge
        // needs 4 + 30 more, so 158 no longer holds three. Two chips and the badge
        // are 50 + 4 + 50 + 4 + 30 = 138.
        expect(fitChips(4, measurements(), 158)).toEqual({count: 2, overflow: 2});
        expect(fitChips(4, measurements(), 138)).toEqual({count: 2, overflow: 2});
        expect(fitChips(4, measurements(), 137)).toEqual({count: 1, overflow: 3});
    });

    it('reserves the badge only when something is hidden', () => {
        // Exactly the three chips' width: fits for a three-attribute post, not for a
        // four-attribute one.
        expect(fitChips(3, measurements(), 158).overflow).toBe(0);
        expect(fitChips(4, measurements(), 158).overflow).toBeGreaterThan(0);
    });

    it('keeps the order: a later chip never takes the place of an earlier one that does not fit', () => {
        // The second chip is the wide one; the narrow third does not jump ahead of it.
        expect(fitChips(3, measurements([50, 200, 20]), 150)).toEqual({count: 1, overflow: 2});
    });

    // One chip per attribute, so a multi-valued field spends one slot and its
    // values are not counted into the badge. The widths and the total are in
    // attributes.
    it('counts attributes, not values: four attributes with room for two leave an overflow of 2', () => {
        expect(fitChips(4, measurements(), 140)).toEqual({count: 2, overflow: 2});
    });

    it('shows a single chip that is wider than the whole line, for the chip\'s own maximum width to cut down', () => {
        expect(fitChips(1, measurements([500]), 100)).toEqual({count: 1, overflow: 0});
    });

    it('shows one chip and the badge when the first is too wide for both but the line leaves it the minimum', () => {
        // 500px chip, 30px badge, 4px gap: 100 - 34 = 66px for the chip.
        expect(fitChips(3, measurements([500, 50, 50]), 100)).toEqual({count: 1, overflow: 2});
    });

    it('shows only the badge when the line is smaller than the badge plus a minimum chip', () => {
        const available = 30 + 4 + (MIN_CHIP_WIDTH - 1);

        expect(fitChips(3, measurements([500, 50, 50]), available)).toEqual({count: 0, overflow: 3});
        expect(fitChips(3, measurements([500, 50, 50]), available + 1)).toEqual({count: 1, overflow: 2});
    });

    // Nothing to measure against, as in a test environment with no layout or an
    // element that is not displayed: the line must not hide everything.
    it.each([0, -10])('treats a width of %d as unmeasured and shows as many chips as the cap allows', (width) => {
        expect(fitChips(5, measurements(), width)).toEqual({count: 3, overflow: 2});
        expect(fitChips(2, measurements([50, 50]), width)).toEqual({count: 2, overflow: 0});
    });

    it('handles chips measured at zero width', () => {
        expect(fitChips(4, {chips: [0, 0, 0], overflow: 0, gap: 0}, 10)).toEqual({count: 3, overflow: 1});
    });

    it('shows nothing for no attributes, and has no overflow', () => {
        expect(fitChips(0, measurements([]), 300)).toEqual({count: 0, overflow: 0});
    });

    it('never shows more chips than were measured', () => {
        expect(fitChips(5, measurements([50]), 10000)).toEqual({count: 1, overflow: 4});
    });

    it('takes the cap from the caller', () => {
        expect(fitChips(5, measurements(), 10000, 2)).toEqual({count: 2, overflow: 3});
    });
});

describe('hasValueControl', () => {
    it.each([
        'select',
        'rank',
        'multiselect',
        'text',
        'user',
        'multiuser',
    ])('has a control for %s', (type) => {
        expect(hasValueControl(makeField({type: type as FieldType}))).toBe(true);
    });

    // The tripwire for whoever adds a date control: this test and
    // `UNRENDERABLE_TYPES`'s three go together, and the picker starts offering
    // `date` the moment this one is updated.
    it('has no control for date', () => {
        expect(hasValueControl(makeField({type: 'date' as FieldType}))).toBe(false);
    });
});

const ADDED_NONE: ReadonlySet<string> = new Set();

// Hoisted because the hooks memoise on the identity of what they are given: a
// `[]` written at the call site is a new array every render, which would make
// the reference-stability tests below assert nothing.
const NO_VALUES: Array<PropertyValue<unknown>> = [];

// Always writable. The two hooks disagreeing about permissions has its own tests
// below; everywhere else it would only be noise.
const ALWAYS_EDITABLE = () => true;

describe('useModalAttributes', () => {
    /*
     * The no-regression case, and the one that catches a `new Set()` default:
     * a default constructed per call is a fresh reference every render, which
     * defeats the `useMemo` for every caller that tracks no added rows — and
     * that is every caller but the modal.
     */
    it('with nothing added, returns what an explicitly empty set returns, stably', () => {
        const fields = [
            makeField({id: 'set', name: 'set'}),
            makeField({id: 'unset', name: 'unset'}),
        ];
        const values = [makeValue('SECRET', 'set')];

        const implicit = renderHook(() => useModalAttributes(fields, values));
        const explicit = renderHook(() => useModalAttributes(fields, values, ADDED_NONE));

        expect(implicit.result.current.map((entry) => entry.field.id)).toEqual(['set']);
        expect(explicit.result.current).toEqual(implicit.result.current);

        const first = implicit.result.current;
        implicit.rerender();
        expect(implicit.result.current).toBe(first);
    });

    // The row lands where `zipAttributes` puts it, which is field order — so it
    // can appear *above* the button that added it. The fixture sorts the added
    // field first on purpose: appending would pass a fixture that sorted it last.
    it('gives an added field a row with no value, in field order', () => {
        const fields = [
            makeField({id: 'added', name: 'added'}),
            makeField({id: 'set', name: 'set'}),
        ];
        const values = [makeValue('SECRET', 'set')];

        const {result} = renderHook(() => useModalAttributes(fields, values, new Set(['added'])));

        expect(result.current.map((entry) => entry.field.id)).toEqual(['added', 'set']);
        expect(result.current[0].value).toBeUndefined();
    });

    // The predicate is an `||`, which makes this obvious in the source and not at
    // all obvious in a fixture where the added field is also `always`.
    it('gives a field that is both visible and added exactly one row', () => {
        const fields = [makeField({id: 'always', name: 'always', attrs: {visibility: 'always'}})];

        const {result} = renderHook(() => useModalAttributes(fields, NO_VALUES, new Set(['always'])));

        expect(result.current).toHaveLength(1);
    });

    /*
     * `hidden` is a rule about the message list and the hover card, not about the
     * modal: the server sends these fields and their values to every client that
     * can read the post, so keeping them out of the edit surface would hide them
     * from the one person who could change them. Set, or asked for, they get a
     * row — and still no chip.
     */
    it('gives a hidden field a row once it is set, and when it is added', () => {
        const fields = [makeField({id: 'secret', name: 'secret', attrs: {visibility: 'hidden'}})];

        const set = renderHook(() => useModalAttributes(fields, [makeValue('SECRET', 'secret')]));
        expect(set.result.current.map((entry) => entry.field.id)).toEqual(['secret']);

        const added = renderHook(() => useModalAttributes(fields, NO_VALUES, new Set(['secret'])));
        expect(added.result.current.map((entry) => entry.field.id)).toEqual(['secret']);

        // Unset and not asked for, it waits for a value like any `when_set` field.
        const untouched = renderHook(() => useModalAttributes(fields, NO_VALUES, ADDED_NONE));
        expect(untouched.result.current).toEqual([]);

        // And it still earns no chip — that is what `hidden` decides.
        expect(isChipVisible(fields[0], makeValue('SECRET', 'secret'))).toBe(false);
    });

    it('returns the same array across renders with unchanged inputs', () => {
        const fields = [makeField({id: 'set', name: 'set'})];
        const values = [makeValue('SECRET', 'set')];
        const added: ReadonlySet<string> = new Set(['other']);

        const {result, rerender} = renderHook(() => useModalAttributes(fields, values, added));

        const first = result.current;
        rerender();

        expect(result.current).toBe(first);
    });
});

describe('useAddableAttributes', () => {
    /*
     * One fixture holding every exclusion — already set, locked, no control,
     * already added — and two fields that survive all of them, one of them
     * `hidden`. A field the user cannot set is never offered, because it would
     * arrive as a locked row with nothing to do. If only one of this suite's
     * tests survives review, keep this one.
     */
    it('offers the fields that are unset, writable and not already added, hidden ones included', () => {
        const fields = [
            makeField({id: 'set', name: 'set'}),
            makeField({id: 'secret', name: 'secret', attrs: {visibility: 'hidden'}}),
            makeField({id: 'locked', name: 'locked'}),
            makeField({id: 'dated', name: 'dated', type: 'date' as FieldType}),
            makeField({id: 'added', name: 'added'}),
            makeField({id: 'open', name: 'open'}),
        ];
        const values = [makeValue('SECRET', 'set')];
        const canEdit = (field: PropertyField) => field.id !== 'locked';

        const {result} = renderHook(() => useAddableAttributes(fields, values, new Set(['added']), canEdit));

        // `secret` is offered: `visibility` decides where an attribute is
        // advertised, not who may set it. Setting it yields a value with no chip.
        expect(result.current.map((field) => field.id)).toEqual(['secret', 'open']);
    });

    // A hidden field that is already set is a row, so the picker must not offer
    // it a second time. The same "not already showing" rule as every other field.
    it('stops offering a hidden field once it has a value', () => {
        const fields = [makeField({id: 'secret', name: 'secret', attrs: {visibility: 'hidden'}})];

        const {result} = renderHook(() => useAddableAttributes(fields, [makeValue('SECRET', 'secret')], ADDED_NONE, ALWAYS_EDITABLE));

        expect(result.current).toEqual([]);
    });

    /*
     * The row list and the picker disagree here by design, and the disagreement
     * is the point: an `always` row says "this channel declares this attribute on
     * every post", which is true whether or not this user may write it; the
     * picker offers what the user can act on. Without this, one rule gets
     * refactored into the other and nothing fails.
     */
    it('keeps a locked always field as a modal row while refusing it as a candidate', () => {
        const fields = [makeField({id: 'classification', name: 'classification', attrs: {visibility: 'always'}})];
        const denied = () => false;

        const rows = renderHook(() => useModalAttributes(fields, NO_VALUES, ADDED_NONE));
        const candidates = renderHook(() => useAddableAttributes(fields, NO_VALUES, ADDED_NONE, denied));

        expect(rows.result.current.map((entry) => entry.field.id)).toEqual(['classification']);
        expect(candidates.result.current).toEqual([]);
    });

    // The guard against 14.2 growing its own permission call later: the answer has
    // to come from the function the caller passed, which is the same one the rows
    // use. A second call site is a second chance to drift on an argument, and the
    // drift would be silent — the picker would offer a field whose row is locked.
    it('asks the caller about every field, and obeys the answer', () => {
        const fields = [makeField({id: 'open', name: 'open'})];
        const canEdit = jest.fn().mockReturnValue(false);

        const {result, rerender} = renderHook(() => useAddableAttributes(fields, NO_VALUES, ADDED_NONE, canEdit));

        expect(canEdit).toHaveBeenCalledWith(fields[0]);
        expect(result.current).toEqual([]);

        // Same function reference, so the memo does not recompute and the new
        // answer is not consulted. That is the contract, not a bug — it is why
        // the caller owes a stable `canEdit` and why the modal lifts it into a
        // `useCallback`.
        canEdit.mockReturnValue(true);
        rerender();
        expect(result.current).toEqual([]);

        const relaxed = renderHook(() => useAddableAttributes(fields, NO_VALUES, ADDED_NONE, ALWAYS_EDITABLE));
        expect(relaxed.result.current.map((field) => field.id)).toEqual(['open']);
    });

    // The plain case, easy to lose among the exclusions: a `when_set` field with
    // no value at all is what `+ Add attribute` exists for.
    it('offers an unset when_set field and drops it once it is set', () => {
        const fields = [makeField({id: 'open', name: 'open'})];

        const unset = renderHook(() => useAddableAttributes(fields, NO_VALUES, ADDED_NONE, ALWAYS_EDITABLE));
        expect(unset.result.current.map((field) => field.id)).toEqual(['open']);

        const set = renderHook(() => useAddableAttributes(fields, [makeValue('SECRET', 'open')], ADDED_NONE, ALWAYS_EDITABLE));
        expect(set.result.current).toEqual([]);
    });

    // A value naming an option the channel no longer defines renders nothing, so
    // the field reads as unset everywhere else. The picker has to agree, or the
    // attribute becomes unreachable — no chip, no row, and not offered.
    it('offers a field whose only value names a deleted option', () => {
        const fields = [makeField({id: 'open', name: 'open'})];
        const values = [makeValue('WITHDRAWN', 'open')];

        const {result} = renderHook(() => useAddableAttributes(fields, values, ADDED_NONE, ALWAYS_EDITABLE));

        expect(result.current.map((field) => field.id)).toEqual(['open']);
    });

    it('returns the same array across renders with unchanged inputs', () => {
        const fields = [makeField({id: 'open', name: 'open'})];
        const added: ReadonlySet<string> = new Set();

        const {result, rerender} = renderHook(() => useAddableAttributes(fields, NO_VALUES, added, ALWAYS_EDITABLE));

        const first = result.current;
        rerender();

        expect(result.current).toBe(first);
    });
});

// The composer is a post being written, so `visibility` plays no part in it:
// only what the user has taken into the post earns a chip, and everything else
// the user could fill in is offered.
describe('composer attributes', () => {
    const always = makeField({id: 'always', name: 'always', attrs: {visibility: 'always'}});
    const whenSet = makeField({id: 'when_set', name: 'when_set', attrs: {visibility: 'when_set'}});
    const hidden = makeField({id: 'hidden', name: 'hidden', attrs: {visibility: 'hidden'}});
    const fields = [always, whenSet, hidden];

    const chipIds = (values: Array<PropertyValue<unknown>>, added: ReadonlySet<string>) =>
        splitComposerAttributes(fields, values, added).chips.map(({field}) => field.id);
    const addableIds = (values: Array<PropertyValue<unknown>>, added: ReadonlySet<string>) =>
        splitComposerAttributes(fields, values, added).addable.map((field) => field.id);

    it('draws no chip for any field before the user has picked one, `always` included', () => {
        expect(chipIds(NO_VALUES, ADDED_NONE)).toEqual([]);
    });

    it('draws a chip for a picked field, with no value, whatever its visibility', () => {
        expect(chipIds(NO_VALUES, new Set(['always', 'hidden']))).toEqual(['always', 'hidden']);
    });

    it('draws a chip for a field with a staged value', () => {
        expect(chipIds([makeValue('SECRET', 'when_set')], ADDED_NONE)).toEqual(['when_set']);
    });

    it('offers every field before anything is picked, `always` included', () => {
        expect(addableIds(NO_VALUES, ADDED_NONE)).toEqual(['always', 'when_set', 'hidden']);
    });

    it('stops offering a field once it is picked or has a value', () => {
        expect(addableIds([makeValue('SECRET', 'when_set')], new Set(['always']))).toEqual(['hidden']);
    });

    it('draws picked chips in the order they were picked, not in field order', () => {
        expect(chipIds(NO_VALUES, new Set(['hidden', 'always']))).toEqual(['hidden', 'always']);
    });

    it('draws a field with a value that was never picked before the picked ones', () => {
        expect(chipIds([makeValue('SECRET', 'when_set')], new Set(['hidden', 'always']))).toEqual(['when_set', 'hidden', 'always']);
    });

    it('carries the staged value on the chip', () => {
        const value = makeValue('SECRET', 'when_set');

        expect(splitComposerAttributes(fields, [value], ADDED_NONE).chips).toEqual([{field: whenSet, value}]);
    });
});

describe('hasPostAttributeContent', () => {
    const noValue = () => undefined;
    const never = () => false;

    it('is false for a channel without fields', () => {
        expect(hasPostAttributeContent([], noValue, ALWAYS_EDITABLE)).toBe(false);
    });

    it('is true when a field has a value to show, even if the user cannot edit it', () => {
        const fields = [makeField({id: 'set'})];

        expect(hasPostAttributeContent(fields, () => makeValue('SECRET', 'set'), never)).toBe(true);
    });

    it('is true for a hidden field that has a value', () => {
        const fields = [makeField({id: 'secret', attrs: {visibility: 'hidden'}})];

        expect(hasPostAttributeContent(fields, () => makeValue('SECRET', 'secret'), never)).toBe(true);
    });

    it('is true for an unset `always` field the user cannot edit', () => {
        const fields = [makeField({id: 'always', attrs: {visibility: 'always'}})];

        expect(hasPostAttributeContent(fields, noValue, never)).toBe(true);
    });

    it('is true for an unset field the user can edit', () => {
        expect(hasPostAttributeContent([makeField()], noValue, ALWAYS_EDITABLE)).toBe(true);
    });

    it('is false when every field is unset and locked for the user', () => {
        expect(hasPostAttributeContent([makeField({id: 'a'}), makeField({id: 'b'})], noValue, never)).toBe(false);
    });

    it('is false for an unset field the user can edit but has no control', () => {
        const fields = [makeField({type: 'date' as FieldType})];

        expect(hasPostAttributeContent(fields, noValue, ALWAYS_EDITABLE)).toBe(false);
    });

    // A value naming an option the channel no longer defines draws nothing, the
    // same as an unset field.
    it('is false when the only value names a deleted option and the user cannot edit', () => {
        const fields = [makeField({id: 'open'})];

        expect(hasPostAttributeContent(fields, () => makeValue('WITHDRAWN', 'open'), never)).toBe(false);
    });

    it('asks for the value of each field by its id', () => {
        const valueFor = jest.fn(noValue);

        hasPostAttributeContent([makeField({id: 'a'}), makeField({id: 'b'})], valueFor, never);

        expect(valueFor).toHaveBeenCalledWith('a');
        expect(valueFor).toHaveBeenCalledWith('b');
    });
});
