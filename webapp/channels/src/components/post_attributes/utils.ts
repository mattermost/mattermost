// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useMemo} from 'react';

import type {PropertyField, PropertyValue} from '@mattermost/types/properties';
import {supportsOptions} from '@mattermost/types/properties';

import {isPropertyValueSet} from 'mattermost-redux/utils/property_utils';

import {toValueList} from 'components/properties_card_view/propertyValueRenderer/multi_value_utils';
import {canRenderPropertyValue} from 'components/properties_card_view/propertyValueRenderer/renderable';

import {resolveFieldOptionChips} from 'utils/property_options';

/**
 * A field paired with whatever the post stores for it.
 *
 * The value is optional, and that is the whole difference between the two
 * surfaces this feeds: the chip row only ever holds attributes that have one
 * (`isChipVisible` drops the rest), while an editable surface keeps an unset
 * `always` field so there is something to act on (`isFieldValueVisible`). The
 * filter decides; the shape is the same either way.
 */
export type PostAttribute = {
    field: PropertyField;
    value?: PropertyValue<unknown>;
};

const EDITABLE_TYPES = new Set(['select', 'rank', 'multiselect', 'text', 'user', 'multiuser']);

// Whether a field has a control that can write it.
export function hasValueControl(field: PropertyField): boolean {
    return EDITABLE_TYPES.has(field.type);
}

/**
 * The added set a caller that has none passes.
 *
 * Module-level and frozen on purpose. A `new Set()` default would be a fresh
 * reference on every render, which defeats `useModalAttributes`'s `useMemo` for
 * every caller that does not track added rows.
 */
const EMPTY_ADDED: ReadonlySet<string> = Object.freeze(new Set<string>());

/**
 * A value's stored entries, as strings, with the empty ones dropped.
 *
 * Shared because two callers have to agree on what counts as an entry: the
 * option menu decides which items carry a check mark from this, and
 * `PostAttributeText` decides which names to render from it. If they disagreed,
 * the menu would tick an option the card does not show.
 */
export function storedEntries(value?: PropertyValue<unknown>): string[] {
    return toValueList(value?.value).map(String);
}

/**
 * Whether a field earns a chip on the post.
 *
 * `attrs.visibility` is server-validated as `always` | `when_set` | `hidden`, and
 * absent means `when_set`. `always` behaves as `when_set` here: with no edit
 * affordance in scope, a chip whose only content is a placeholder is noise the user
 * can do nothing about.
 */
export function isChipVisible(field: PropertyField, value?: PropertyValue<unknown>): boolean {
    return field.attrs?.visibility !== 'hidden' && hasChipContent(field, value);
}

/**
 * Whether a field has anything to draw on a post, before the row's budget is
 * applied.
 *
 * The single answer to "is there anything to show?": `isChipVisible` and the
 * composer's filter both go through it, so they cannot disagree with the
 * renderer about whether an attribute earns its chip. A type the dispatcher
 * cannot render earns nothing.
 *
 * For an option-bearing field this asks whether any *resolvable* option is
 * stored, not whether anything is stored at all. A value naming an option that
 * no longer exists has nothing to render, because the chip's text comes from
 * the option definition, so it counts as unset. Counting it would draw an empty
 * chip and add to `+N` an attribute the user can never see.
 */
export function hasChipContent(field: PropertyField, value?: PropertyValue<unknown>): boolean {
    if (!value || !isPropertyValueSet(value.value) || !canRenderPropertyValue(field)) {
        return false;
    }

    if (supportsOptions(field)) {
        return resolveFieldOptionChips(field, value.value).length > 0;
    }

    /*
     * `multiuser` asks about *stored* entries, where the option branch above
     * asks about *resolvable* ones. An option is resolved synchronously against
     * the field definition, so a value naming a deleted option is known to be
     * unrenderable and is dropped. A user id has no synchronous equivalent:
     * `useUser` resolves asynchronously, so "this user was deleted" and "this
     * profile has not arrived yet" are the same state when this is asked.
     * Deciding on resolvable users would make the chip appear and disappear as
     * profiles land. So every stored id counts, and one that never resolves
     * renders `UserProfileComponent`'s `Someone` fallback. An empty entry is not
     * an id at all: `toValueList` drops it.
     */
    if (field.type === 'multiuser') {
        return toValueList(value.value).length > 0;
    }

    return true;
}

/**
 * Whether a field's value should be shown on a surface that can edit it.
 *
 * A field declared `always` is shown even with nothing stored, because an empty
 * slot on an editable surface is something the user can act on. Everything else
 * is shown once there is something to show.
 *
 * **`hidden` is not consulted here**, which is the one place this parts company
 * with `isChipVisible`. `visibility` says where an attribute is *advertised*,
 * not who may see it: the server sends hidden fields and their values to every
 * client that can read the post and redacts nothing. So `hidden` keeps an
 * attribute off the message list and out of the hover card, and the edit modal
 * shows it anyway.
 *
 * Note this reaches `hasChipContent` directly rather than going through
 * `isChipVisible`, which carries a `hidden` guard of its own.
 */
export function isFieldValueVisible(field: PropertyField, value?: PropertyValue<unknown>): boolean {
    return field.attrs?.visibility === 'always' || hasChipContent(field, value);
}

/**
 * Zips a channel's fields with a post's values, in the order the fields already
 * come in (`sort_order`, then name), keeping the entries `include` accepts.
 *
 * Driven by the field list, so a value whose field is unknown — which is what a field
 * deleted while this client was disconnected leaves behind — contributes nothing
 * rather than throwing.
 */
function zipAttributes(
    fields: PropertyField[],
    values: Array<PropertyValue<unknown>>,
    include: (field: PropertyField, value?: PropertyValue<unknown>) => boolean,
): PostAttribute[] {
    if (fields.length === 0) {
        return [];
    }

    const valuesByFieldId = new Map(values.map((value) => [value.field_id, value]));

    return fields.reduce<PostAttribute[]>((acc, field) => {
        const value = valuesByFieldId.get(field.id);

        if (include(field, value)) {
            acc.push({field, value});
        }

        return acc;
    }, []);
}

/**
 * The attributes that earn a chip on the post, in field order.
 */
export function useVisibleAttributes(
    fields: PropertyField[],
    values: Array<PropertyValue<unknown>>,
): PostAttribute[] {
    return useMemo(() => {
        if (values.length === 0) {
            return [];
        }

        return zipAttributes(fields, values, isChipVisible);
    }, [fields, values]);
}

/**
 * The attributes that earn a row in the edit modal, in field order.
 *
 * Differs from `useVisibleAttributes` in two ways — an unset `always` field is
 * kept, and so is any field the user asked for during this opening — which is
 * why both go through the same traversal.
 *
 * `added` holds field ids and nothing else. It decides which rows exist, never
 * what they display: every row still reads its value from the store.
 *
 * Nothing here consults `visibility` beyond what `isFieldValueVisible` does,
 * `hidden` included — see its comment. This predicate did briefly carry a
 * `hidden` guard of its own, from the days when `hidden` meant hidden in the
 * modal too.
 */
export function useModalAttributes(
    fields: PropertyField[],
    values: Array<PropertyValue<unknown>>,
    added: ReadonlySet<string> = EMPTY_ADDED,
): PostAttribute[] {
    return useMemo(
        () => zipAttributes(
            fields,
            values,
            (field, value) => isFieldValueVisible(field, value) || added.has(field.id),
        ),
        [fields, values, added],
    );
}

/**
 * The fields a picker may offer: everything the channel declares that is not
 * already being shown and this user could actually fill in.
 */
export function useAddableAttributes(
    fields: PropertyField[],
    values: Array<PropertyValue<unknown>>,
    added: ReadonlySet<string>,
    canEdit: (field: PropertyField) => boolean,
): PropertyField[] {
    return useMemo(() => {
        const valuesByFieldId = new Map(values.map((value) => [value.field_id, value]));

        return fields.filter((field) =>
            !isFieldValueVisible(field, valuesByFieldId.get(field.id)) &&
            !added.has(field.id) &&
            canEdit(field) &&
            hasValueControl(field));
    }, [fields, values, added, canEdit]);
}

/**
 * Splits the fields the user can fill in while writing a post into the ones
 * taken into the post — picked from the picker, or given a value — which get a
 * chip each, and the rest, which the picker offers.
 *
 * Picked chips are in the order they were picked, so a new chip lands at the
 * end of the row, next to the inline add control that added it. `added` is a
 * `Set`, which keeps insertion order. A field with a value that was never
 * picked comes first, in field order. The picker's list stays in field order.
 *
 * `visibility` plays no part. It says where a sent post advertises an
 * attribute, and a post being written has nothing to advertise yet, so a field
 * the channel declares `always` is offered and drawn exactly like any other.
 */
export function splitComposerAttributes(
    settable: PropertyField[],
    values: Array<PropertyValue<unknown>>,
    added: ReadonlySet<string>,
): {chips: PostAttribute[]; addable: PropertyField[]} {
    const inFieldOrder = zipAttributes(settable, values, (field, value) => added.has(field.id) || hasChipContent(field, value));
    const pickOrder = new Map([...added].map((fieldId, index) => [fieldId, index]));
    const chips = [
        ...inFieldOrder.filter(({field}) => !pickOrder.has(field.id)),
        ...inFieldOrder.
            filter(({field}) => pickOrder.has(field.id)).
            sort((a, b) => pickOrder.get(a.field.id)! - pickOrder.get(b.field.id)!),
    ];
    const chipIds = new Set(chips.map(({field}) => field.id));

    return {chips, addable: settable.filter((field) => !chipIds.has(field.id))};
}

/**
 * Whether the edit modal has anything for this user when it opens: a row to
 * show, or a field the picker could offer.
 *
 * The dot menu gates its Attributes item on this and the modal draws its empty
 * state from the same answer, so the menu never opens onto a blank modal. It is
 * built from the predicates the row list and the picker use, for that reason.
 */
export function hasPostAttributeContent(
    fields: PropertyField[],
    valueFor: (fieldId: string) => PropertyValue<unknown> | undefined,
    canEdit: (field: PropertyField) => boolean,
): boolean {
    return fields.some((field) =>
        isFieldValueVisible(field, valueFor(field.id)) ||
        (hasValueControl(field) && canEdit(field)));
}

/**
 * Spends a budget of `max` chips across the visible attributes in order. Each
 * attribute is one chip, whatever it holds, so the first `max` are shown and
 * `overflow` is how many attributes are left over, which is what the `+N` badge
 * counts.
 *
 * Attributes keep their order, so one that no longer fits is not skipped in
 * favour of a later one that would: the row has to read in the same order on
 * every post in the channel.
 */
export function allocateChipBudget(visible: PostAttribute[], max: number): {
    shown: PostAttribute[];
    overflow: number;
} {
    const take = Math.max(0, max);

    return {
        shown: visible.slice(0, take),
        overflow: Math.max(0, visible.length - take),
    };
}
