// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, screen, within} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import React from 'react';

import type {PropertyField} from '@mattermost/types/properties';

import type {ResolvedChannelAttribute} from 'mattermost-redux/selectors/entities/properties';

import {act, renderWithContext, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import ChannelAttributesSettings from './channel_attributes_settings';

const mockUseChannelAttributes = jest.fn();
jest.mock('components/common/hooks/useChannelAttributes', () => ({
    __esModule: true,
    default: () => mockUseChannelAttributes(),
}));

const mockUseResolvedChannelAttributes = jest.fn();
jest.mock('components/common/hooks/useResolvedChannelAttributes', () => ({
    __esModule: true,
    default: () => mockUseResolvedChannelAttributes(),
}));

jest.mock('mattermost-redux/client', () => ({
    Client4: {
        getPropertyValues: jest.fn().mockResolvedValue([]),
    },
}));

function makeField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'field1',
        group_id: 'group1',
        name: 'program',
        type: 'select',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        attrs: {
            display_name: 'Program',
            options: [
                {id: 'opt1', name: 'AURORA'},
                {id: 'opt2', name: 'ZEPHYR'},
            ],
        },
        target_id: '',
        target_type: '',
        ...overrides,
    } as PropertyField;
}

function makeResolved(field: PropertyField, rawValue?: unknown): ResolvedChannelAttribute {
    return {
        field,
        value: rawValue === undefined ? undefined : {
            id: 'value1',
            field_id: field.id,
            target_id: 'channel1',
            target_type: 'channel',
            group_id: field.group_id,
            value: rawValue,
            create_at: 0,
            update_at: 0,
            delete_at: 0,
        },
    } as ResolvedChannelAttribute;
}

// The page is the System Console, so the viewer is a system admin and the
// channel is in the store: whether a value can be set is decided from both.
const baseEntities = {
    channels: {channels: {channel1: {id: 'channel1', team_id: 'team1', type: 'O'}}},
    users: {currentUserId: 'admin1', profiles: {admin1: {id: 'admin1', roles: 'system_admin system_user'}}},
};

function renderSettings(ui: React.ReactElement, general: Record<string, unknown> = {}) {
    return renderWithContext(ui, {entities: {...baseEntities, general}} as any);
}

describe('ChannelAttributesSettings', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('renders nothing when the feature is disabled', () => {
        mockUseChannelAttributes.mockReturnValue({enabled: false, loading: false, failed: false, fields: []});
        mockUseResolvedChannelAttributes.mockReturnValue([]);

        const {container} = renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={jest.fn()}
            />,
        );

        expect(container).toBeEmptyDOMElement();
    });

    test('renders a bordered option picker and reports the pending change', async () => {
        const field = makeField();
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

        const onChange = jest.fn();
        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={onChange}
            />,
        );

        await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeInTheDocument());

        await userEvent.click(screen.getByTestId('channelAttributesSettings-program'));
        await userEvent.click(await screen.findByText('ZEPHYR'));

        await waitFor(() => expect(onChange).toHaveBeenCalledWith({[field.id]: 'opt2'}));

        // MUI's Popover logs a spurious "anchorEl" warning the first time a jsdom
        // test opens one -- reproducible on unrelated, already-shipped tests too
        // (e.g. channel_info_attributes.test.tsx run in isolation), not something
        // this menu usage introduces. setup_jest.ts fails the test on any console
        // warning, so drop just this known-noisy one.
        const warnCalls = (console.warn as jest.Mock).mock.calls;
        for (let i = warnCalls.length - 1; i >= 0; i--) {
            if (typeof warnCalls[i][0] === 'string' && warnCalls[i][0].includes('anchorEl')) {
                warnCalls.splice(i, 1);
            }
        }
    });

    test('a multiselect field toggles a value on and off as separate chips', async () => {
        const field = makeField({
            name: 'labels',
            type: 'multiselect',
            attrs: {
                display_name: 'Labels',
                options: [
                    {id: 'opt1', name: 'AURORA'},
                    {id: 'opt2', name: 'ZEPHYR'},
                ],
            },
        });
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, ['opt1'])]);

        const onChange = jest.fn();
        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={onChange}
            />,
        );

        await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-labels')).toBeInTheDocument());
        expect(screen.getByText('AURORA')).toBeInTheDocument();

        await userEvent.click(screen.getByTestId('channelAttributesSettings-labels'));
        await userEvent.click(await screen.findByText('ZEPHYR'));

        await waitFor(() => expect(onChange).toHaveBeenCalledWith({[field.id]: ['opt1', 'opt2']}));

        const warnCalls = (console.warn as jest.Mock).mock.calls;
        for (let i = warnCalls.length - 1; i >= 0; i--) {
            if (typeof warnCalls[i][0] === 'string' && warnCalls[i][0].includes('anchorEl')) {
                warnCalls.splice(i, 1);
            }
        }
    });

    test('a single-select value can be cleared from its chip', async () => {
        const field = makeField();
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, 'opt1')]);

        const onChange = jest.fn();
        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={onChange}
            />,
        );

        const remove = await screen.findByRole('button', {name: 'Remove AURORA'});
        fireEvent.keyDown(remove, {key: 'Enter'});

        expect(onChange).toHaveBeenCalledWith({[field.id]: null});
    });

    test('a value whose change policy forbids clearing has no remove control', async () => {
        const field = makeField({attrs: {display_name: 'Program', change_policy: 'raise_only', options: [{id: 'opt1', name: 'AURORA'}, {id: 'opt2', name: 'ZEPHYR'}]}});
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, 'opt1')]);

        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={jest.fn()}
            />,
        );

        await waitFor(() => expect(screen.getByText('AURORA')).toBeInTheDocument());
        expect(screen.queryByRole('button', {name: 'Remove AURORA'})).not.toBeInTheDocument();
    });

    describe('value rules', () => {
        const advanced = {license: {IsLicensed: 'true', SkuShortName: 'advanced'}};
        const RANKS = [{id: 'low', name: 'LOW', rank: 1}, {id: 'mid', name: 'MID', rank: 2}, {id: 'high', name: 'HIGH', rank: 3}];
        const rankField = (overrides: Partial<PropertyField> = {}) => makeField({type: 'rank', object_type: 'channel', linked_field_id: 'template1', attrs: {display_name: 'Level', options: RANKS}, ...overrides});

        test('offers only the options at or below the server\'s', async () => {
            const field = rankField({bounds: [{operator: 'at_or_below', reference: 'parent'}]});
            const serverField = makeField({id: 'server1', type: 'rank', object_type: 'system', linked_field_id: 'template1', attrs: {options: RANKS}});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, 'low')]);

            renderWithContext(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                />,
                {
                    entities: {
                        ...baseEntities,
                        general: advanced,
                        properties: {
                            groups: {byId: {group1: {id: 'group1', name: 'access_control'}}, byName: {access_control: {id: 'group1', name: 'access_control'}}},
                            fields: {byId: {server1: serverField}, byObjectType: {system: {group1: {server1: serverField}}}},
                            values: {byTargetId: {system: {server1: {id: 'v', field_id: 'server1', target_id: 'system', target_type: 'system', group_id: 'group1', value: 'mid'}}}, byFieldId: {}},
                        },
                    },
                } as any,
            );

            await userEvent.click(await screen.findByTestId('channelAttributesSettings-program'));

            expect(await screen.findByText('MID')).toBeInTheDocument();
            expect(screen.queryByText('HIGH')).not.toBeInTheDocument();
        });

        // Every control is disabled until the values load, so an unlocked
        // sibling shows when the locked one's state can be read.
        const sibling = (attrs: Record<string, unknown> = {}) => makeField({id: 'field2', name: 'other', attrs: {display_name: 'Other', options: [{id: 'o1', name: 'ONE'}], ...attrs}});

        test('a write_once value is read-only', async () => {
            const field = rankField({mutability: 'write_once'});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field, sibling()]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, 'low'), makeResolved(sibling())]);

            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                />,
                advanced,
            );

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-other')).toBeEnabled());
            expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled();
        });

        // Only creating a channel can give it one, so it can't hold back Save here.
        test('a missing required set_on_create value is not reported', async () => {
            const field = rankField({mutability: 'set_on_create', attrs: {display_name: 'Level', options: RANKS, required: true}});
            const other = sibling({required: true});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field, other]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field), makeResolved(other)]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
                {...advanced, config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            );

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: other.id, label: 'Other', cleared: false}]));
        });

        test('says why an empty set_on_create attribute can\'t be set', async () => {
            const missing = rankField({mutability: 'set_on_create', attrs: {display_name: 'Level', options: RANKS, required: true}});
            const set = rankField({id: 'field3', name: 'stamped', mutability: 'set_on_create'});
            const empty = sibling({required: true});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [missing, set, empty]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(missing), makeResolved(set, 'low'), makeResolved(empty)]);

            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                />,
                {...advanced, config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            );

            const reason = 'This attribute can only be set when a channel is created';
            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-other')).toBeEnabled());
            expect(within(screen.getByTestId('channelAttributesSettingsRow-program')).getByText(reason)).toBeInTheDocument();
            expect(within(screen.getByTestId('channelAttributesSettingsRow-stamped')).queryByText(reason)).not.toBeInTheDocument();
            expect(within(screen.getByTestId('channelAttributesSettingsRow-other')).queryByText(reason)).not.toBeInTheDocument();
            expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled();
        });

        // There is no option to pick, so it can't hold back Save either.
        test.each(['mutable', 'set_on_create'] as const)('locks a required %s attribute whose options were withheld, says why, and doesn\'t report it', async (mutability) => {
            const withheld = makeField({mutability, attrs: {display_name: 'Program', required: true, options_omitted: true}});
            const other = sibling({required: true});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [withheld, other]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(withheld), makeResolved(other)]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
                {...advanced, config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            );

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: other.id, label: 'Other', cleared: false}]));
            const row = screen.getByTestId('channelAttributesSettingsRow-program');
            expect(within(row).getByText('This attribute has too many options to be edited here')).toBeInTheDocument();
            expect(within(row).queryByText('This attribute can only be set when a channel is created')).not.toBeInTheDocument();
            expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled();
        });

        // A restore fills missing required values, which a set_on_create one may be.
        test('while restoring, a missing required set_on_create attribute can be set and is reported', async () => {
            const field = rankField({mutability: 'set_on_create', attrs: {display_name: 'Level', options: RANKS, required: true}});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    restoring={true}
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
                {...advanced, config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            );

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: field.id, label: 'Level', cleared: false}]));
            expect(screen.getByTestId('channelAttributesSettings-program')).toBeEnabled();
            expect(screen.queryByText('This attribute can only be set when a channel is created')).not.toBeInTheDocument();
        });

        // Nothing here can fill it, but the restore would be refused without it.
        test('while restoring, a missing required attribute whose options were withheld is reported', async () => {
            const withheld = makeField({attrs: {display_name: 'Program', required: true, options_omitted: true}});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [withheld]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(withheld)]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    restoring={true}
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
                {...advanced, config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            );

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: withheld.id, label: 'Program', cleared: false}]));
            expect(within(screen.getByTestId('channelAttributesSettingsRow-program')).getByText('This attribute has too many options to be edited here')).toBeInTheDocument();
            expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled();
        });

        // Until the channel's values land, a set_on_create attribute that holds one reads as empty.
        test.each([
            ['pending', () => new Promise(() => {})],
            ['rejected', () => Promise.reject(new Error('network'))],
        ])('gives no set_on_create reason while the values fetch is %s', async (_, fetchValues) => {
            const field = rankField({mutability: 'set_on_create', attrs: {display_name: 'Level', options: RANKS, required: true}});
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);
            const {Client4} = jest.requireMock('mattermost-redux/client');
            Client4.getPropertyValues.mockImplementationOnce(fetchValues);

            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                />,
                {...advanced, config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
            );

            await waitFor(() => expect(Client4.getPropertyValues).toHaveBeenCalled());
            await act(async () => {});
            expect(screen.queryByText('This attribute can only be set when a channel is created')).not.toBeInTheDocument();
        });
    });

    describe('required attributes', () => {
        const requiredState = {
            config: {
                FeatureFlagChannelAttributes: 'true',
                FeatureFlagChannelAttributesRequired: 'true',
            },
        };

        const requiredField = () => makeField({attrs: {display_name: 'Program', required: true, options: [{id: 'opt1', name: 'AURORA'}]}});

        test('reports a required value that was never set, as not cleared', async () => {
            const field = requiredField();
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
                requiredState,
            );

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: field.id, label: 'Program', cleared: false}]));
        });

        test('reports a required value cleared on this page, as cleared', async () => {
            const field = requiredField();
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, 'opt1')]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
                requiredState,
            );

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([]));

            fireEvent.keyDown(await screen.findByRole('button', {name: 'Remove AURORA'}), {key: 'Enter'});

            await waitFor(() => expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: field.id, label: 'Program', cleared: true}]));
        });

        test('reports checking until the channel values load', async () => {
            const field = requiredField();
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

            let resolveValues: (values: unknown[]) => void = () => {};
            const {Client4} = jest.requireMock('mattermost-redux/client');
            Client4.getPropertyValues.mockReturnValueOnce(new Promise((resolve) => {
                resolveValues = resolve;
            }));

            const onMissingRequiredChange = jest.fn();
            const onCheckingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                    onCheckingRequiredChange={onCheckingRequiredChange}
                />,
                requiredState,
            );

            await waitFor(() => expect(onCheckingRequiredChange).toHaveBeenLastCalledWith(true));
            expect(onMissingRequiredChange).not.toHaveBeenCalledWith(expect.arrayContaining([expect.anything()]));

            resolveValues([]);

            await waitFor(() => expect(onCheckingRequiredChange).toHaveBeenLastCalledWith(false));
            expect(onMissingRequiredChange).toHaveBeenLastCalledWith([{fieldId: field.id, label: 'Program', cleared: false}]);
        });

        test('reports nothing while required enforcement is off', async () => {
            const field = requiredField();
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

            const onMissingRequiredChange = jest.fn();
            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onMissingRequiredChange={onMissingRequiredChange}
                />,
            );

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeEnabled());
            expect(onMissingRequiredChange).not.toHaveBeenCalledWith(expect.arrayContaining([expect.anything()]));
        });

        test('marks the missing attribute while the page holds back Save', async () => {
            const field = requiredField();
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

            renderSettings(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    showRequiredErrors={true}
                />,
                requiredState,
            );

            expect(await screen.findByText('This attribute is required. Set a value to save.')).toBeInTheDocument();
        });
    });

    test('an edit that lands back on the saved value is not sent', async () => {
        const field = makeField();
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, 'opt1')]);

        const onChange = jest.fn();
        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={onChange}
            />,
        );

        fireEvent.keyDown(await screen.findByRole('button', {name: 'Remove AURORA'}), {key: 'Enter'});
        expect(onChange).toHaveBeenLastCalledWith({[field.id]: null});

        await userEvent.click(screen.getByTestId('channelAttributesSettings-program'));
        await userEvent.click(await screen.findByText('AURORA'));

        await waitFor(() => expect(onChange).toHaveBeenLastCalledWith({}));

        const warnCalls = (console.warn as jest.Mock).mock.calls;
        for (let i = warnCalls.length - 1; i >= 0; i--) {
            if (typeof warnCalls[i][0] === 'string' && warnCalls[i][0].includes('anchorEl')) {
                warnCalls.splice(i, 1);
            }
        }
    });

    test('a source-managed field is read-only and never blocks Save', async () => {
        const field = makeField({attrs: {display_name: 'Program', required: true, protected: true, options: [{id: 'opt1', name: 'AURORA'}]}});
        const notes = makeField({id: 'field2', name: 'notes', type: 'text', attrs: {display_name: 'Notes'}});
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field, notes]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field), makeResolved(notes)]);

        const onMissingRequiredChange = jest.fn();
        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={jest.fn()}
                onMissingRequiredChange={onMissingRequiredChange}
            />,
            {config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}},
        );

        // Values have loaded once the writable field is enabled.
        await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-notes')).toBeEnabled());
        expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled();
        expect(onMissingRequiredChange).not.toHaveBeenCalledWith(expect.arrayContaining([expect.anything()]));
    });

    test('a field locked by permission_values="none" is disabled', async () => {
        const field = makeField({permission_values: 'none'});
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={jest.fn()}
            />,
        );

        await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled());
    });

    test('a text field renders as an input and reports typed values', async () => {
        const field = makeField({name: 'notes', type: 'text', attrs: {display_name: 'Notes'}});
        mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
        mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field)]);

        const onChange = jest.fn();
        renderSettings(
            <ChannelAttributesSettings
                channelId='channel1'
                onChange={onChange}
            />,
        );

        const input = await waitFor(() => screen.getByTestId('channelAttributesSettings-notes'));
        fireEvent.change(input, {target: {value: 'hello'}});

        expect(onChange).toHaveBeenCalledWith({[field.id]: 'hello'});
    });

    describe('required fields', () => {
        const requiredState = {
            entities: {
                ...baseEntities,
                general: {
                    config: {
                        FeatureFlagChannelAttributes: 'true',
                        FeatureFlagChannelAttributesRequired: 'true',
                    },
                },
            },
        };

        // The page passes showRequiredErrors while it holds back Save; here it
        // is always on, so an error shows exactly when a field is reported.
        function setup(field: PropertyField, rawValue: unknown, state: Record<string, unknown> = requiredState, onMissing = jest.fn(), isDisabled = false) {
            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [field]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(field, rawValue)]);
            const onChange = jest.fn();
            renderWithContext(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={onChange}
                    onMissingRequiredChange={onMissing}
                    showRequiredErrors={true}
                    isDisabled={isDisabled}
                />,
                state,
            );
            return {onChange, onMissing};
        }

        function requiredField(overrides: Partial<PropertyField> = {}) {
            return makeField({attrs: {display_name: 'Program', required: true, options: [{id: 'opt1', name: 'AURORA'}, {id: 'opt2', name: 'ZEPHYR'}]}, ...overrides});
        }

        test('shows the error on an empty required field and reports it', async () => {
            const {onMissing} = setup(requiredField(), undefined);

            const error = await screen.findByTestId('channelAttributeRequiredError-program');
            expect(error).toHaveTextContent('This attribute is required.');

            const control = screen.getByTestId('channelAttributesSettings-program');
            expect(control).toHaveAttribute('aria-invalid', 'true');
            expect(control).toHaveAttribute('aria-describedby', error.id);
            expect(control).toHaveClass('ChannelAttributesSettings__select--error');
            await waitFor(() => expect(onMissing).toHaveBeenLastCalledWith([{fieldId: expect.any(String), label: 'Program', cleared: false}]));
        });

        test('marks a required text input invalid and clears the error once it is filled', async () => {
            const field = requiredField({name: 'notes', type: 'text', attrs: {display_name: 'Notes', required: true}});
            const {onMissing} = setup(field, undefined);

            expect(await screen.findByTestId('channelAttributeRequiredError-notes')).toBeInTheDocument();
            const input = screen.getByTestId('channelAttributesSettings-notes');
            expect(input).toHaveAttribute('aria-invalid', 'true');

            fireEvent.change(input, {target: {value: 'hello'}});

            await waitFor(() => expect(screen.queryByTestId('channelAttributeRequiredError-notes')).not.toBeInTheDocument());
            expect(input).not.toHaveAttribute('aria-invalid');
            expect(onMissing).toHaveBeenLastCalledWith([]);
        });

        test('no error when the required field already has a value', async () => {
            const {onMissing} = setup(requiredField(), 'opt1');

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeInTheDocument());
            expect(screen.queryByTestId('channelAttributeRequiredError-program')).not.toBeInTheDocument();
            expect(onMissing).toHaveBeenLastCalledWith([]);
        });

        test('no error for an optional field', async () => {
            setup(makeField(), undefined);

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeInTheDocument());
            expect(screen.queryByTestId('channelAttributeRequiredError-program')).not.toBeInTheDocument();
        });

        test('a field the admin cannot edit never errors', async () => {
            const {onMissing} = setup(requiredField({permission_values: 'none'}), undefined);

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled());
            expect(screen.queryByTestId('channelAttributeRequiredError-program')).not.toBeInTheDocument();
            expect(onMissing).toHaveBeenLastCalledWith([]);
        });

        test('a field type with no editor never errors', async () => {
            const {onMissing} = setup(requiredField({name: 'when', type: 'date'}), undefined);

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-when')).toBeInTheDocument());
            expect(screen.queryByTestId('channelAttributeRequiredError-when')).not.toBeInTheDocument();
            expect(onMissing).toHaveBeenLastCalledWith([]);
        });

        test('no error when the required flag is off', async () => {
            const {onMissing} = setup(requiredField(), undefined, {
                entities: {general: {config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'false'}}},
            });

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeInTheDocument());
            expect(screen.queryByTestId('channelAttributeRequiredError-program')).not.toBeInTheDocument();
            expect(onMissing).toHaveBeenLastCalledWith([]);
        });

        test('still reports for a channel the page is unarchiving', async () => {
            const channel = TestHelper.getChannelMock({id: 'channel1', delete_at: 123});
            const {onMissing} = setup(requiredField(), undefined, {
                entities: {
                    ...requiredState.entities,
                    channels: {channels: {channel1: {...channel, team_id: 'team1'}}},
                },
            });

            expect(await screen.findByTestId('channelAttributeRequiredError-program')).toBeInTheDocument();
            await waitFor(() => expect(onMissing).toHaveBeenLastCalledWith([{fieldId: expect.any(String), label: 'Program', cleared: false}]));
        });

        test('reports nothing while the page is read-only', async () => {
            const {onMissing} = setup(requiredField(), undefined, requiredState, jest.fn(), true);

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled());
            expect(screen.queryByTestId('channelAttributeRequiredError-program')).not.toBeInTheDocument();
            expect(onMissing).not.toHaveBeenCalledWith(expect.arrayContaining([expect.anything()]));
        });

        test('a failed value fetch reports the required check as failed', async () => {
            const {Client4} = jest.requireMock('mattermost-redux/client');
            Client4.getPropertyValues.mockRejectedValueOnce(new Error('network'));
            const onFailed = jest.fn();
            const state: Record<string, unknown> = requiredState;

            mockUseChannelAttributes.mockReturnValue({enabled: true, loading: false, failed: false, fields: [requiredField()]});
            mockUseResolvedChannelAttributes.mockReturnValue([makeResolved(requiredField(), undefined)]);
            renderWithContext(
                <ChannelAttributesSettings
                    channelId='channel1'
                    onChange={jest.fn()}
                    onRequiredCheckFailedChange={onFailed}
                />,
                state,
            );

            await waitFor(() => expect(onFailed).toHaveBeenLastCalledWith(true));
        });

        test('a failed value fetch never reports a missing required field or shows an error, and locks the editor', async () => {
            const {Client4} = jest.requireMock('mattermost-redux/client');
            Client4.getPropertyValues.mockRejectedValueOnce(new Error('network'));

            const {onMissing} = setup(requiredField(), undefined);

            await waitFor(() => expect(screen.getByTestId('channelAttributesSettings-program')).toBeDisabled());
            expect(Client4.getPropertyValues).toHaveBeenCalled();
            expect(screen.queryByTestId('channelAttributeRequiredError-program')).not.toBeInTheDocument();
            expect(onMissing).not.toHaveBeenCalledWith(expect.arrayContaining([expect.anything()]));
            expect(onMissing).toHaveBeenLastCalledWith([]);
        });
    });
});
