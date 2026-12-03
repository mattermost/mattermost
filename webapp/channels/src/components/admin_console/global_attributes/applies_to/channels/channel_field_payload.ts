// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyChangePolicy, PropertyField, PropertyPermissionLevel} from '@mattermost/types/properties';

import {getPropertyFieldChangePolicy, isPropertyFieldRequired} from 'mattermost-redux/utils/property_utils';

import type {ChannelDisplayLocation, ChannelResourceConfig} from './types';
import {CHANNEL_DISPLAY_LOCATIONS} from './types';

import {buildValueRulesPayload, parseValueRules} from '../value_rules';
import type {ChangeChoice, ValueRules} from '../value_rules';

/**
 * Who may set a channel attribute's value. Not configurable: the control is held
 * back until the permissions work lands.
 *
 * Written rather than omitted because the server defaults a channel field to
 * "member", which would let any channel member change a marking. Dropping this
 * loosens access; it is not a tidy-up.
 */
export const CHANNEL_VALUE_SETTER: PropertyPermissionLevel = 'admin';

/**
 * The attrs a channel resource's configuration contributes to its linked field.
 *
 * Written only when they differ from the server default, so a field left at the
 * defaults is indistinguishable from one created before these keys existed.
 *
 * With rulesEnabled, how the value may change travels as bounds and mutability
 * instead (buildValueRulesPayload), and change_policy and editable are left for
 * the server to derive from them.
 */
export function buildChannelFieldAttrs(config: ChannelResourceConfig, rulesEnabled: boolean): Record<string, unknown> {
    const attrs: Record<string, unknown> = {};

    if (config.required) {
        attrs.required = true;
    }
    if (!rulesEnabled && config.changePolicy !== 'any') {
        attrs.change_policy = config.changePolicy;
    }

    // editable predates change_policy and is what every current reader consults, so
    // "never" writes both. The two cannot disagree: only this builder sets them.
    if (!rulesEnabled && config.changePolicy === 'never') {
        attrs.editable = false;
    }
    if (config.displayLocations.length > 0) {
        attrs.actions = [...config.displayLocations];
    }

    return attrs;
}

/**
 * Builds the linked channel field for a template attribute.
 *
 * The omissions are server rules: options live on the template and are rejected
 * on a linked field, target_type must match the template's, and permission_field
 * and permission_options are left for the server to default.
 */
export function buildChannelFieldPayload(
    template: PropertyField,
    config: ChannelResourceConfig,
    rulesEnabled: boolean,
): Partial<PropertyField> & Record<string, unknown> {
    const attrs = buildChannelFieldAttrs(config, rulesEnabled);

    return {
        name: template.name,
        type: template.type,
        target_type: template.target_type,
        target_id: template.target_id,
        linked_field_id: template.id,
        permission_values: CHANNEL_VALUE_SETTER,
        ...(Object.keys(attrs).length > 0 ? {attrs} : {}),
        ...(rulesEnabled ? buildValueRulesPayload(config.rules) : {}),
    };
}

const CHANGE_FROM_POLICY: Record<Exclude<PropertyChangePolicy, 'any'>, ChangeChoice> = {
    never: 'write_once',
    raise_only: 'raise_only',
    lower_only: 'lower_only',
};

// A field an older server wrote with change_policy alone (during a rolling
// upgrade, until the next startup converts it) is still locked, so it reads as
// that lock: a save then sends the lock back instead of an explicit unlock.
// A parent rule doesn't lock, so change_policy still applies beside one, as on
// the server.
function parseChannelValueRules(field: PropertyField, changePolicy: PropertyChangePolicy): ValueRules {
    const rules = parseValueRules(field);
    const hasRules = rules.storedMutability !== 'mutable' || rules.storedBounds.some((r) => r.reference === 'self');
    if (hasRules || changePolicy === 'any') {
        return rules;
    }
    return {...rules, change: CHANGE_FROM_POLICY[changePolicy]};
}

/**
 * The inverse of buildChannelFieldPayload, so a field it wrote round-trips unchanged.
 *
 * Actions outside CHANNEL_DISPLAY_LOCATIONS (e.g. display_banner_bottom) are dropped.
 * display_label_info is kept even though the console no longer offers a checkbox for
 * it, so a save does not rewrite backend state the UI is only hiding.
 */
export function parseChannelFieldConfig(field: PropertyField): ChannelResourceConfig {
    const rawActions = field.attrs?.actions;
    const actions = Array.isArray(rawActions) ? rawActions : [];

    const changePolicy = getPropertyFieldChangePolicy(field);

    return {
        required: isPropertyFieldRequired(field),
        changePolicy,
        rules: parseChannelValueRules(field, changePolicy),
        displayLocations: CHANNEL_DISPLAY_LOCATIONS.filter((location) => actions.includes(location)) as ChannelDisplayLocation[],
    };
}

/**
 * Builds the attrs patch for an existing linked channel field.
 *
 * Every key is written on every save, off states included, because the server merges
 * attrs: an omitted key keeps whatever was there before. `false`, `'any'` and `[]`
 * are each that key's way of spelling "unset".
 *
 * editable needs an explicit null. It predates change_policy and still wins when
 * change_policy is absent, so one left over from a previous "never" would keep the
 * attribute locked however the policy reads.
 *
 * With rulesEnabled, change_policy and editable are left out: the merge keeps the
 * stored pair, which matches the stored settings, so the server does not take the
 * patch as setting change_policy and derives the pair from the bounds and
 * mutability it carries.
 */
export function buildChannelFieldPatch(config: ChannelResourceConfig, rulesEnabled: boolean): Partial<PropertyField> & Record<string, unknown> {
    if (rulesEnabled) {
        return {
            attrs: {
                required: config.required,
                actions: [...config.displayLocations],
            },
            ...buildValueRulesPayload(config.rules),
        };
    }

    return {
        attrs: {
            required: config.required,
            change_policy: config.changePolicy,
            editable: config.changePolicy === 'never' ? false : null,
            actions: [...config.displayLocations],
        },
    };
}
