// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyField} from '@mattermost/types/properties';

import {DISPLAY_BANNER_TOP, DISPLAY_LABEL_HEADER, DISPLAY_LABEL_INFO} from 'mattermost-redux/constants/properties';

import {buildChannelFieldPatch, buildChannelFieldPayload, parseChannelFieldConfig} from './channel_field_payload';
import type {ChannelDisplayLocation, ChannelResourceConfig} from './types';
import {DEFAULT_CHANNEL_RESOURCE_CONFIG} from './types';

import {DEFAULT_VALUE_RULES} from '../value_rules';

const template = {
    id: 'template_field_id_1234567890',
    group_id: 'group_id_12345678901234567',
    name: 'program',
    type: 'select',
    target_type: 'system',
    target_id: '',
    object_type: 'template',
    attrs: {options: [{id: 'option_id_1', name: 'Aurora'}]},
    create_at: 1,
    update_at: 1,
    delete_at: 0,
    created_by: 'admin',
    updated_by: 'admin',
} as unknown as PropertyField;

describe('buildChannelFieldPayload', () => {
    it('links to the template and copies the schema identity the server requires', () => {
        const payload = buildChannelFieldPayload(template, DEFAULT_CHANNEL_RESOURCE_CONFIG, false);

        expect(payload.linked_field_id).toBe(template.id);
        expect(payload.name).toBe('program');
        expect(payload.type).toBe('select');

        // The server rejects a linked field whose target_type differs from its
        // source template's.
        expect(payload.target_type).toBe('system');
        expect(payload.target_id).toBe('');
    });

    it('never sends options, which are inherited and rejected on a linked field', () => {
        const payload = buildChannelFieldPayload(template, {
            ...DEFAULT_CHANNEL_RESOURCE_CONFIG,
            required: true,
        }, false);

        expect(payload.attrs).not.toHaveProperty('options');
    });

    it('omits attrs entirely when every channel setting is left at its default', () => {
        const payload = buildChannelFieldPayload(template, DEFAULT_CHANNEL_RESOURCE_CONFIG, false);

        expect(payload).not.toHaveProperty('attrs');
    });

    it('writes required only when it is on', () => {
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: false}, false)).not.toHaveProperty('attrs.required');
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: true}, false).attrs).toEqual({required: true});
    });

    it('writes no change keys for the freely-changeable default', () => {
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, changePolicy: 'any'}, false)).not.toHaveProperty('attrs');
    });

    it('writes editable alongside never, so readers that predate change_policy still lock', () => {
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, changePolicy: 'never'}, false).attrs).toEqual({
            change_policy: 'never',
            editable: false,
        });
    });

    it('writes a directional policy without touching editable, which cannot express it', () => {
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, changePolicy: 'raise_only'}, false).attrs).toEqual({change_policy: 'raise_only'});
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, changePolicy: 'lower_only'}, false).attrs).toEqual({change_policy: 'lower_only'});
    });

    it('writes actions only when at least one display location is chosen', () => {
        expect(buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, displayLocations: []}, false)).not.toHaveProperty('attrs.actions');

        const payload = buildChannelFieldPayload(template, {
            ...DEFAULT_CHANNEL_RESOURCE_CONFIG,
            displayLocations: [DISPLAY_LABEL_HEADER, DISPLAY_BANNER_TOP],
        }, false);

        expect(payload.attrs).toEqual({actions: [DISPLAY_LABEL_HEADER, DISPLAY_BANNER_TOP]});
    });

    it('does not alias the caller-owned locations array into the payload', () => {
        const displayLocations: ChannelDisplayLocation[] = [DISPLAY_LABEL_HEADER];
        const payload = buildChannelFieldPayload(template, {...DEFAULT_CHANNEL_RESOURCE_CONFIG, displayLocations}, false);

        expect(payload.attrs).toEqual({actions: [DISPLAY_LABEL_HEADER]});
        expect((payload.attrs as {actions: string[]}).actions).not.toBe(displayLocations);
    });

    it('always pins channel admin, never leaving the tier to the server', () => {
        // The server defaults a channel field to "member", so an omitted tier is a
        // silent grant to every channel member rather than an absent setting.
        for (const config of [
            DEFAULT_CHANNEL_RESOURCE_CONFIG,
            {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: true, changePolicy: 'never' as const},
            {...DEFAULT_CHANNEL_RESOURCE_CONFIG, displayLocations: [DISPLAY_LABEL_HEADER] as ChannelDisplayLocation[]},
        ]) {
            expect(buildChannelFieldPayload(template, config, false).permission_values).toBe('admin');
        }
    });

    it('leaves permission_field and permission_options to the server default', () => {
        const payload = buildChannelFieldPayload(template, DEFAULT_CHANNEL_RESOURCE_CONFIG, false);

        expect(payload).not.toHaveProperty('permission_field');
        expect(payload).not.toHaveProperty('permission_options');
    });
});

describe('parseChannelFieldConfig', () => {
    const channelField = (attrs: Record<string, unknown>) => ({
        ...template,
        object_type: 'channel',
        attrs,
    } as unknown as PropertyField);

    it('reads a field carrying no channel keys as the defaults', () => {
        expect(parseChannelFieldConfig(channelField({}))).toEqual(DEFAULT_CHANNEL_RESOURCE_CONFIG);
    });

    it('reads required, the change policy and the display locations', () => {
        const config = parseChannelFieldConfig(channelField({
            required: true,
            change_policy: 'raise_only',
            actions: [DISPLAY_BANNER_TOP, DISPLAY_LABEL_HEADER],
        }));

        expect(config.required).toBe(true);
        expect(config.changePolicy).toBe('raise_only');

        // Canonical order, not the order the field happened to store them in.
        expect(config.displayLocations).toEqual([DISPLAY_LABEL_HEADER, DISPLAY_BANNER_TOP]);
    });

    it('reads a legacy editable=false as never, the way the server does', () => {
        expect(parseChannelFieldConfig(channelField({editable: false})).changePolicy).toBe('never');
    });

    it('preserves display_label_info and drops actions the row never supported', () => {
        // Channel Info is UI-hidden only: carrying it through keeps a save from
        // stripping backend state. display_banner_bottom still has no placement.
        const config = parseChannelFieldConfig(channelField({actions: ['display_banner_bottom', DISPLAY_LABEL_INFO, DISPLAY_LABEL_HEADER]}));

        expect(config.displayLocations).toEqual([DISPLAY_LABEL_HEADER, DISPLAY_LABEL_INFO]);
    });

    it('round-trips whatever buildChannelFieldPayload wrote', () => {
        const configs: ChannelResourceConfig[] = [
            DEFAULT_CHANNEL_RESOURCE_CONFIG,
            {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: true, changePolicy: 'never', rules: {...DEFAULT_VALUE_RULES, change: 'write_once'}, displayLocations: [DISPLAY_LABEL_HEADER]},
            {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: false, changePolicy: 'raise_only', rules: {...DEFAULT_VALUE_RULES, change: 'raise_only'}, displayLocations: [DISPLAY_LABEL_HEADER, DISPLAY_BANNER_TOP]},
            {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: false, changePolicy: 'any', displayLocations: [DISPLAY_LABEL_INFO]},
            {...DEFAULT_CHANNEL_RESOURCE_CONFIG, required: false, changePolicy: 'any', displayLocations: [DISPLAY_LABEL_HEADER, DISPLAY_LABEL_INFO]},
        ];

        for (const config of configs) {
            const payload = buildChannelFieldPayload(template, config, false);
            expect(parseChannelFieldConfig({...template, attrs: payload.attrs ?? {}} as PropertyField)).toEqual(config);
        }
    });
});

describe('buildChannelFieldPatch', () => {
    it('writes every key on every save, so a merge cannot leave a stale one behind', () => {
        expect(buildChannelFieldPatch(DEFAULT_CHANNEL_RESOURCE_CONFIG, false).attrs).toEqual({
            required: false,
            change_policy: 'any',
            editable: null,
            actions: [],
        });
    });

    it('clears editable when the policy is no longer never', () => {
        // editable predates change_policy and still wins when change_policy is
        // absent, so a stale false would keep the attribute locked. Only an explicit
        // null removes it.
        expect(buildChannelFieldPatch({...DEFAULT_CHANNEL_RESOURCE_CONFIG, changePolicy: 'raise_only'}, false).attrs).toMatchObject({
            change_policy: 'raise_only',
            editable: null,
        });
    });

    it('writes editable alongside never, for readers that predate change_policy', () => {
        expect(buildChannelFieldPatch({...DEFAULT_CHANNEL_RESOURCE_CONFIG, changePolicy: 'never'}, false).attrs).toMatchObject({
            change_policy: 'never',
            editable: false,
        });
    });
});

describe('with value rules enabled', () => {
    const lockedRaise: ChannelResourceConfig = {
        ...DEFAULT_CHANNEL_RESOURCE_CONFIG,
        required: true,
        changePolicy: 'raise_only',
        rules: {...DEFAULT_VALUE_RULES, limit: 'at_or_below_parent', change: 'raise_only'},
        displayLocations: [DISPLAY_LABEL_HEADER],
    };

    it('creates the field with bounds and mutability and no change_policy or editable', () => {
        const payload = buildChannelFieldPayload(template, lockedRaise, true);

        expect(payload.attrs).toEqual({required: true, actions: [DISPLAY_LABEL_HEADER]});
        expect(payload.bounds).toEqual([
            {operator: 'at_or_below', reference: 'parent'},
            {operator: 'at_or_above', reference: 'self'},
        ]);
        expect(payload.mutability).toBe('mutable');
    });

    it('patches without change_policy or editable, so the stored pair is kept and the stated settings win', () => {
        const patch = buildChannelFieldPatch({...lockedRaise, rules: {...DEFAULT_VALUE_RULES, change: 'write_once'}}, true);

        expect(patch.attrs).toEqual({required: true, actions: [DISPLAY_LABEL_HEADER]});
        expect(patch.bounds).toEqual([]);
        expect(patch.mutability).toBe('write_once');
    });

    it('unlocks and clears with explicit values', () => {
        const patch = buildChannelFieldPatch(DEFAULT_CHANNEL_RESOURCE_CONFIG, true);

        expect(patch.bounds).toEqual([]);
        expect(patch.mutability).toBe('mutable');
    });

    it('sends back a rule the rows cannot show', () => {
        const field = {
            ...template,
            object_type: 'channel',
            attrs: {change_policy: 'never'},
            bounds: [{operator: 'at_or_above', reference: 'parent'}, {operator: 'at_or_above', reference: 'self'}, {operator: 'at_or_below', reference: 'self'}],
            mutability: 'mutable',
        } as unknown as PropertyField;

        const patch = buildChannelFieldPatch(parseChannelFieldConfig(field), true);

        expect(patch.bounds).toEqual(field.bounds);
        expect(patch.mutability).toBe('mutable');
    });

    describe('a field locked only by change_policy', () => {
        const legacyField = (attrs: Record<string, unknown>, rest: Record<string, unknown> = {}) => ({
            ...template,
            object_type: 'channel',
            attrs,
            ...rest,
        } as unknown as PropertyField);

        it.each([
            ['change_policy never', {change_policy: 'never'}, 'write_once'],
            ['a stale editable false', {editable: false}, 'write_once'],
            ['change_policy raise_only', {change_policy: 'raise_only'}, 'raise_only'],
            ['change_policy lower_only', {change_policy: 'lower_only'}, 'lower_only'],
        ])('reads %s as its lock', (_name, attrs, change) => {
            for (const rest of [{}, {bounds: [], mutability: ''}, {mutability: 'mutable'}]) {
                const config = parseChannelFieldConfig(legacyField(attrs, rest));

                expect(config.rules.change).toBe(change);
                expect(config.rules.storedBounds).toEqual([]);
                expect(config.rules.storedMutability).toBe('mutable');
            }
        });

        it('sends the lock back on save rather than an unlock', () => {
            expect(buildChannelFieldPatch(parseChannelFieldConfig(legacyField({change_policy: 'never'})), true).mutability).toBe('write_once');
            expect(buildChannelFieldPatch(parseChannelFieldConfig(legacyField({change_policy: 'lower_only'})), true).bounds).toEqual([{operator: 'at_or_below', reference: 'self'}]);
        });

        it('reads the lock beside a parent rule', () => {
            expect(parseChannelFieldConfig(legacyField({change_policy: 'never'}, {bounds: [{operator: 'at_or_below', reference: 'parent'}]})).rules).toMatchObject({limit: 'at_or_below_parent', change: 'write_once'});
        });

        it('ignores change_policy on a field that carries a self rule or mutability', () => {
            expect(parseChannelFieldConfig(legacyField({change_policy: 'raise_only'}, {mutability: 'write_once'})).rules.change).toBe('write_once');
            expect(parseChannelFieldConfig(legacyField({change_policy: 'never'}, {bounds: [{operator: 'at_or_above', reference: 'self'}]})).rules.change).toBe('raise_only');
        });
    });

    it('round-trips every choice through a saved field', () => {
        const config = parseChannelFieldConfig({...template, object_type: 'channel', ...buildChannelFieldPayload(template, lockedRaise, true)} as PropertyField);

        expect(config.rules.limit).toBe('at_or_below_parent');
        expect(config.rules.change).toBe('raise_only');
    });
});
