// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, screen, waitFor, within} from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import React from 'react';

import type {PropertyBoundsBreaches, PropertyField, PropertyValue} from '@mattermost/types/properties';
import type {DeepPartial} from '@mattermost/types/utilities';

import {ChannelTypes, RoleTypes} from 'mattermost-redux/action_types';
import {fetchPropertyFields, fetchSystemPropertyValues} from 'mattermost-redux/actions/properties';
import {Client4} from 'mattermost-redux/client';
import {PROPERTY_TEXT_VALUE_MAX_LENGTH} from 'mattermost-redux/constants/properties';

import {openModal} from 'actions/views/modals';

import {clearPropertyFieldOptionWalks} from 'components/property_fields/graph/page_all_access_control_field_options';
import {clearGraphOptionNameCache} from 'components/property_fields/graph/use_graph_option_names';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import {renderWithContext} from 'tests/react_testing_utils';
import {boardChannelsState} from 'utils/channel_kind_test_utils';

import type {GlobalState} from 'types/store';

import ChannelInfoAttributes from './channel_info_attributes';
import type {ChannelInfoAttributesHandle} from './channel_info_attributes';

jest.mock('mattermost-redux/actions/properties', () => ({
    fetchPropertyFields: jest.fn(() => () => Promise.resolve({data: []})),
    fetchSystemPropertyValues: jest.fn(() => () => Promise.resolve({data: []})),
}));

jest.mock('actions/views/modals', () => ({
    ...jest.requireActual('actions/views/modals'),
    openModal: jest.fn(() => ({type: 'MOCK_OPEN_MODAL'})),
}));

let mockChannelPermissions: Record<string, boolean> = {};
jest.mock('mattermost-redux/selectors/entities/roles', () => ({
    ...jest.requireActual('mattermost-redux/selectors/entities/roles'),
    haveIChannelPermission: jest.fn().mockImplementation((_state, _teamId, _channelId, permission) => (
        mockChannelPermissions[permission] ?? false
    )),
}));

const GROUP_ID = 'group1';
const CHANNEL_ID = 'channel1';
const TEAM_ID = 'team1';

type FieldOptions = {
    required?: boolean;
    editable?: boolean;
    changePolicy?: string;
    options?: Array<{id: string; name: string; color?: string; rank?: number}>;
    actions?: string[];
    permissionValues?: PropertyField['permission_values'];
    type?: PropertyField['type'];

    // Merged last, so a test can add attrs the named options do not cover.
    attrs?: Record<string, unknown>;
};

function field(id: string, {required, editable, changePolicy, options, actions = ['display_label_info'], permissionValues = 'member', type = 'select', attrs = {}}: FieldOptions = {}): PropertyField {
    return {
        id,
        group_id: GROUP_ID,
        name: id,
        type,
        target_id: '',
        target_type: 'system',
        object_type: 'channel',
        permission_values: permissionValues,
        attrs: {
            actions,

            // Option name deliberately unlike the attribute's label, so a query for
            // one cannot accidentally match the other.
            options: options ?? [{id: `opt_${id}`, name: `VALUE_${id.toUpperCase()}`, color: '#1e325c'}],
            display_name: id.charAt(0).toUpperCase() + id.slice(1),
            ...(required === undefined ? {} : {required}),
            ...(editable === undefined ? {} : {editable}),
            ...(changePolicy === undefined ? {} : {change_policy: changePolicy}),
            ...attrs,
        },
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
    };
}

function value(fieldId: string, raw: unknown): PropertyValue<unknown> {
    return {
        id: `value_${fieldId}`,
        target_id: CHANNEL_ID,
        target_type: 'channel',
        group_id: GROUP_ID,
        field_id: fieldId,
        value: raw,
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
    };
}

function makeState(fields: PropertyField[], values: Array<PropertyValue<unknown>>, flag = 'true'): DeepPartial<GlobalState> {
    const byTargetId: Record<string, Record<string, PropertyValue<unknown>>> = {};
    for (const v of values) {
        byTargetId[v.target_id] = {...byTargetId[v.target_id], [v.field_id]: v};
    }

    return {
        entities: {
            general: {
                config: {FeatureFlagChannelAttributes: flag},
                license: {IsLicensed: 'true', SkuShortName: 'advanced'},
            },
            channels: {
                channels: {[CHANNEL_ID]: {id: CHANNEL_ID, team_id: TEAM_ID, type: 'P'}},
            },
            users: {
                currentUserId: 'user1',
                profiles: {user1: {id: 'user1', roles: 'system_user'}},
            },
            properties: {
                groups: {byId: {[GROUP_ID]: {id: GROUP_ID, name: 'access_control'}}, byName: {access_control: {id: GROUP_ID, name: 'access_control'}}},
                fields: {
                    byId: Object.fromEntries(fields.map((f) => [f.id, f])),
                    byObjectType: {channel: {[GROUP_ID]: Object.fromEntries(fields.map((f) => [f.id, f]))}},
                },
                values: {byTargetId, byFieldId: {}},
            },
        },
    } as DeepPartial<GlobalState>;
}

describe('ChannelInfoAttributes', () => {
    beforeEach(() => {
        mockChannelPermissions = {read_channel: true, manage_channel_roles: true};
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('renders a row for an attribute with a value', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program')], [value('program', 'opt_program')]),
        );

        expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
        expect(screen.getByTestId('attributeChip')).toHaveTextContent('VALUE_PROGRAM');
    });

    test('calls them Channel Attributes on a channel and Board Attributes on a board', () => {
        const {unmount} = renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program')], [value('program', 'opt_program')]),
        );
        expect(screen.getByText('Channel Attributes')).toBeInTheDocument();
        unmount();

        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            mergeObjects(makeState([field('program')], [value('program', 'opt_program')]), boardChannelsState(CHANNEL_ID)),
        );
        expect(screen.getByText('Board Attributes')).toBeInTheDocument();
        expect(screen.queryByText('Channel Attributes')).not.toBeInTheDocument();
    });

    test('renders a required attribute with no value as Not set', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program', {required: true})], []),
        );

        expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
        expect(screen.getByText('Not set')).toBeInTheDocument();
        expect(screen.queryByTestId('attributeChip')).not.toBeInTheDocument();
    });

    test('shows Classification rather than the stored unique name', () => {
        const classification = field('classification', {required: true, type: 'rank'});
        delete classification.attrs!.display_name;

        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([classification], []),
        );

        expect(screen.getByTestId('channelInfoAttributeRow-classification')).toBeInTheDocument();
        expect(screen.getByText('Classification')).toBeInTheDocument();
        expect(screen.queryByText('classification')).not.toBeInTheDocument();
    });

    test('omits an optional attribute with no value rather than showing an empty row', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program')], []),
        );

        // Reachable through Add Attribute instead, which is why the section itself
        // still renders for a user who may set it.
        expect(screen.queryByTestId('channelInfoAttributeRow-program')).not.toBeInTheDocument();
        expect(screen.getByTestId('channelInfoAddAttributeButton')).toBeInTheDocument();
    });

    test('renders nothing at all when there is neither a row nor anything to add', () => {
        mockChannelPermissions = {};

        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program', {permissionValues: 'admin'})], []),
        );

        expect(screen.queryByTestId('channelInfoAttributes')).not.toBeInTheDocument();
    });

    test('marks a locked attribute rather than hiding it', () => {
        // Hiding it would make a correctly configured channel look like one
        // missing a marking.
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program', {editable: false})], [value('program', 'opt_program')]),
        );

        expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
        expect(screen.getByLabelText('This attribute cannot be changed after it is set')).toBeInTheDocument();
    });

    test('treats an attribute with no editable key as editable', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program')], [value('program', 'opt_program')]),
        );

        expect(screen.queryByLabelText('This attribute cannot be changed after it is set')).not.toBeInTheDocument();
    });

    test('renders nothing when the feature flag is off', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program')], [value('program', 'opt_program')], 'false'),
        );

        expect(screen.queryByTestId('channelInfoAttributes')).not.toBeInTheDocument();
    });

    // This panel is the only place a value can be edited, so a display setting
    // must not be able to hide an attribute from the people who administer it.
    test('renders an attribute designated only for the header, with its edit affordance', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program', {actions: ['display_label_header']})], [value('program', 'opt_program')]),
        );

        expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
        expect(screen.getByTestId('channelInfoAttributeEdit-program')).toBeInTheDocument();
    });

    test('renders an attribute with no display designation at all', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            makeState([field('program', {actions: []})], [value('program', 'opt_program')]),
        );

        expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
    });

    describe('a regular member', () => {
        beforeEach(() => {
            mockChannelPermissions = {read_channel: true};
        });

        test('sees the value but no way to change it, even on a member-tier field', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program')], [value('program', 'opt_program')]),
            );

            expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });

        // An unset required attribute is the admin's problem to fix; showing a
        // member an empty row they cannot fill only reads as a broken channel.
        test('is not shown a required attribute that is still unset', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], []),
            );

            expect(screen.queryByTestId('channelInfoAttributes')).not.toBeInTheDocument();
        });
    });

    describe('editing', () => {
        test('offers an edit affordance to a user with the setter tier', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program')], [value('program', 'opt_program')]),
            );

            expect(screen.getByTestId('channelInfoAttributeEdit-program')).toBeInTheDocument();
        });

        test('withholds the edit affordance from a user without the setter tier', () => {
            mockChannelPermissions = {};

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {permissionValues: 'admin'})], [value('program', 'opt_program')]),
            );

            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
        });

        test('requires the admin tier to be satisfied by manage_channel_roles', () => {
            mockChannelPermissions = {read_channel: true};

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {permissionValues: 'admin'})], [value('program', 'opt_program')]),
            );

            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
        });

        // The lock means "may not be changed once set". A required, locked
        // attribute whose creation-time write failed has no value to protect, and
        // blocking it there would strand the channel as "Not set" forever — with
        // no way to fix it, since that is the documented retry path.
        test('still allows the first set of a locked attribute that was never filled', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {editable: false, required: true})], []),
            );

            expect(screen.getByTestId('channelInfoAttributeEdit-program')).toBeInTheDocument();
            expect(screen.queryByLabelText('This attribute cannot be changed after it is set')).not.toBeInTheDocument();
        });

        test('never offers editing for a locked attribute, whatever the tier', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {editable: false})], [value('program', 'opt_program')]),
            );

            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
            expect(screen.getByLabelText('This attribute cannot be changed after it is set')).toBeInTheDocument();
        });

        test('writes the selected value through the property API', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            // A required-but-unset row is the one reachable without a value.
            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            await userEvent.click(await screen.findByText('VALUE_PROGRAM'));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: 'opt_program'}],
            ));
        });

        test('clears a single-select value from the chip remove control with the keyboard', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program')], [value('program', 'opt_program')]),
            );

            await userEvent.tab();
            expect(screen.getByRole('button', {name: 'Edit Program'})).toHaveFocus();

            await userEvent.tab();
            expect(screen.getByRole('button', {name: 'Remove VALUE_PROGRAM'})).toHaveFocus();
            await userEvent.keyboard('{Enter}');

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: null}],
            ));
            expect(patchSpy).toHaveBeenCalledTimes(1);
        });

        test('opens the menu via keyboard and selects an option', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            await userEvent.tab();
            const trigger = screen.getByRole('button', {name: 'Edit Program'});
            expect(trigger).toHaveFocus();

            await userEvent.keyboard('{Enter}');

            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
            await userEvent.click(screen.getByText('VALUE_PROGRAM'));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: 'opt_program'}],
            ));
        });

        test('renders a remove control inside a single-select chip and no Clear menu item', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program')], [value('program', 'opt_program')]),
            );

            expect(screen.getByTestId('channelInfoAttributeEdit-program')).toHaveAccessibleName('Edit Program');
            expect(screen.getByTestId('channelInfoAttributeEdit-program')).toHaveTextContent('VALUE_PROGRAM');
            expect(screen.getByRole('button', {name: 'Remove VALUE_PROGRAM'})).toBeInTheDocument();

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
            expect(screen.queryByRole('menuitem', {name: 'Clear Program'})).not.toBeInTheDocument();
            expect(screen.queryByTestId('channelAttributeClear-program')).not.toBeInTheDocument();
        });

        test('clears a single-select value from the chip remove control', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program')], [value('program', 'opt_program')]),
            );

            await userEvent.click(screen.getByRole('button', {name: 'Remove VALUE_PROGRAM'}));

            expect(screen.queryByRole('menu', {name: 'Program'})).not.toBeInTheDocument();
            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: null}],
            ));
        });

        test('names a select editor with the attribute label, not the shared placeholder', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));

            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
        });

        test('names a text editor with the attribute label, not the shared placeholder', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('note', {required: true, type: 'text'})], [value('note', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-note'));

            expect(await screen.findByLabelText('Note')).toBeInTheDocument();
        });

        test('stops a text value at the length the server accepts', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('note', {required: true, type: 'text'})], [value('note', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-note'));

            const input = await screen.findByTestId('channelAttributeEdit-note');
            expect(input).toHaveAttribute('maxLength', String(PROPERTY_TEXT_VALUE_MAX_LENGTH));

            await userEvent.type(input, 'x'.repeat(PROPERTY_TEXT_VALUE_MAX_LENGTH + 5));
            await userEvent.type(input, '{Enter}');

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'note', value: 'x'.repeat(PROPERTY_TEXT_VALUE_MAX_LENGTH)}],
            ));
        });

        test('names the attribute when the write fails, and keeps the row', async () => {
            jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(new Error('403'));

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            await userEvent.click(await screen.findByText('VALUE_PROGRAM'));

            expect(await screen.findByTestId('channelInfoAttributeError-program')).toHaveTextContent("Couldn't save Program");
            expect(screen.getByTestId('channelInfoAttributeRow-program')).toBeInTheDocument();
        });

        test('an earlier save resolving cannot clobber a later save still in flight', async () => {
            let resolveFirst: (value: Array<PropertyValue<unknown>>) => void = () => {};
            let resolveSecond: (value: Array<PropertyValue<unknown>>) => void = () => {};
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').
                mockImplementationOnce(() => new Promise((resolve) => {
                    resolveFirst = resolve;
                })).
                mockImplementationOnce(() => new Promise((resolve) => {
                    resolveSecond = resolve;
                }));

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState(
                    [field('program', {required: true}), field('team', {required: true})],
                    [value('program', null), value('team', null)],
                ),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            await userEvent.click(await screen.findByText('VALUE_PROGRAM'));
            await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));

            // Program's save is still in flight -- submit team before it
            // resolves, so both requests overlap within one visit.
            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-team'));
            await userEvent.click(await screen.findByText('VALUE_TEAM'));
            await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(2));

            // The earlier (program) request resolving must not mark team as
            // failed -- only team's own request owns that row.
            await act(async () => {
                resolveFirst([]);
            });
            expect(screen.queryByTestId('channelInfoAttributeError-team')).not.toBeInTheDocument();

            resolveSecond([]);
            await waitFor(() => expect(screen.queryByTestId('channelInfoAttributeError-program')).not.toBeInTheDocument());
        });
    });

    test('drops editing state when the channel changes', async () => {
        // Channel Info stays mounted across a switch, so a row left open would
        // otherwise reappear open over a different channel's value.
        const state = makeState([field('program', {required: true})], []);
        const {rerender} = renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state);

        await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
        expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();

        rerender(<ChannelInfoAttributes channelId='channel2'/>);

        expect(screen.queryByRole('menu', {name: 'Program'})).not.toBeInTheDocument();
    });

    describe('add attribute', () => {
        test('offers an optional unset attribute', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('shown', {required: true}), field('optional')], [value('shown', 'opt_shown')]),
            );

            expect(screen.getByTestId('channelInfoAddAttributeButton')).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeRow-optional')).not.toBeInTheDocument();
        });

        test('does not offer an attribute that already has a value', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program')], [value('program', 'opt_program')]),
            );

            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });

        test('does not offer a required attribute, which is already listed', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], []),
            );

            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });

        test('is absent for a user without the setter tier', () => {
            mockChannelPermissions = {};

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('shown', {required: true}), field('optional', {permissionValues: 'admin'})], [value('shown', 'opt_shown')]),
            );

            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });
    });
    describe('change policy', () => {
        const RANKS = [
            {id: 'opt_low', name: 'LOW', rank: 1},
            {id: 'opt_mid', name: 'MID', rank: 2},
            {id: 'opt_high', name: 'HIGH', rank: 3},
        ];

        const rankField = (changePolicy: string) => field('level', {changePolicy, options: RANKS, type: 'rank'});

        test('raise_only offers only the rungs above the current one', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField('raise_only')], [value('level', 'opt_mid')]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));

            expect(await screen.findByText('HIGH')).toBeInTheDocument();
            expect(screen.queryByText('LOW')).not.toBeInTheDocument();
        });

        test('lower_only is the mirror', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField('lower_only')], [value('level', 'opt_mid')]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));

            expect(await screen.findByText('LOW')).toBeInTheDocument();
            expect(screen.queryByText('HIGH')).not.toBeInTheDocument();
        });

        // Offering the editor here would open a dropdown with nothing in it.
        test('reads as locked at the top rung under raise_only', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField('raise_only')], [value('level', 'opt_high')]),
            );

            const reason = "This attribute can only be raised, and it's already at the highest value allowed";
            expect(screen.queryByTestId('channelInfoAttributeEdit-level')).not.toBeInTheDocument();
            expect(screen.getByLabelText(reason)).toBeInTheDocument();

            await userEvent.hover(screen.getByTestId('channelInfoAttributeLock-level'));
            expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
        });

        test('names the rule that applies rather than a generic lock', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField('lower_only')], [value('level', 'opt_low')]),
            );

            const reason = "This attribute can only be lowered, and it's already at the lowest value allowed";
            expect(screen.getByLabelText(reason)).toBeInTheDocument();

            // Keyboard focus opens the tooltip too.
            act(() => screen.getByTestId('channelInfoAttributeLock-level').focus());
            expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
        });

        // The stored option is gone from the field, so the chip renders nothing.
        // The value is still there, and the server will refuse to replace it.
        test('a value that fails to render still counts as set', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {editable: false})], [value('program', 'opt_deleted')]),
            );

            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
            expect(screen.getByLabelText('This attribute cannot be changed after it is set')).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });
    });

    describe('value rules', () => {
        const RANKS = [
            {id: 'opt_low', name: 'LOW', rank: 1},
            {id: 'opt_mid', name: 'MID', rank: 2},
            {id: 'opt_high', name: 'HIGH', rank: 3},
        ];

        const rankField = (rules: Partial<PropertyField>, fieldOptions: FieldOptions = {}) => ({
            ...field('level', {options: RANKS, type: 'rank', ...fieldOptions}),
            linked_field_id: 'template1',
            ...rules,
        });
        const serverField = {...field('server_level', {options: RANKS, type: 'rank'}), object_type: 'system', linked_field_id: 'template1'};

        // A second channel holding the same value, so the panel stays up after a switch.
        const withSecondChannel = (state: DeepPartial<GlobalState>) => mergeObjects(state, {
            entities: {
                channels: {channels: {channel2: {id: 'channel2', team_id: TEAM_ID, type: 'P', display_name: 'Beta', delete_at: 0}}},
                properties: {values: {byTargetId: {channel2: {level: {...value('level', 'opt_mid'), target_id: 'channel2'}}}}},
            },
        });

        const withServer = (state: DeepPartial<GlobalState>, serverValue?: string) => mergeObjects(state, {
            entities: {
                properties: {
                    fields: {byObjectType: {system: {[GROUP_ID]: {[serverField.id]: serverField}}}},
                    values: {byTargetId: serverValue ? {system: {[serverField.id]: {...value(serverField.id, serverValue), target_id: 'system', target_type: 'system'}}} : {}},
                },
            },
        });

        test('offers only the options at or below the server\'s', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                withServer(makeState([rankField({bounds: [{operator: 'at_or_below', reference: 'parent'}]})], [value('level', 'opt_low')]), 'opt_mid'),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));

            expect(await screen.findByText('MID')).toBeInTheDocument();
            expect(screen.queryByText('HIGH')).not.toBeInTheDocument();
        });

        test('loads the server\'s field and value once when the store has neither', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField({bounds: [{operator: 'at_or_below', reference: 'parent'}]})], [value('level', 'opt_low')]),
            );

            expect(fetchPropertyFields).toHaveBeenCalledWith('access_control', 'system', {targetType: 'system', targetId: ''});

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                withServer(makeState([rankField({bounds: [{operator: 'at_or_below', reference: 'parent'}]})], [value('level', 'opt_low')])),
            );

            expect(fetchSystemPropertyValues).toHaveBeenCalledTimes(1);
        });

        test('shows a write_once value locked, with no picker', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField({mutability: 'write_once'})], [value('level', 'opt_mid')]),
            );

            expect(screen.queryByTestId('channelInfoAttributeEdit-level')).not.toBeInTheDocument();
            expect(screen.getByLabelText('This attribute cannot be changed after it is set')).toBeInTheDocument();
        });

        describe('raising under raise-only', () => {
            const raiseOnly = () => rankField({bounds: [{operator: 'at_or_above', reference: 'self'}]});
            const state = () => mergeObjects(
                makeState([raiseOnly()], [value('level', 'opt_mid')]),
                {entities: {channels: {channels: {[CHANNEL_ID]: {display_name: 'Alpha'}}}}},
            );

            test('asks first, and writes only once confirmed', async () => {
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state());

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByText('HIGH'));

                expect(await screen.findByText('Raise Alpha to HIGH?')).toBeInTheDocument();
                expect(screen.getByText('Level changes from MID to HIGH. It can\'t be lowered again after this.')).toBeInTheDocument();
                expect(patchSpy).not.toHaveBeenCalled();

                await userEvent.click(screen.getByRole('button', {name: 'Raise'}));

                await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'channel', CHANNEL_ID, [{field_id: 'level', value: 'opt_high'}]));
            });

            test('writes nothing when cancelled', async () => {
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state());

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByText('HIGH'));
                await userEvent.click(await screen.findByRole('button', {name: 'Cancel'}));

                await waitFor(() => expect(screen.queryByText('Raise Alpha to HIGH?')).not.toBeInTheDocument());
                expect(patchSpy).not.toHaveBeenCalled();
            });

            test('closes without writing when the channel changes', async () => {
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);
                const {rerender} = renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, withSecondChannel(state()));

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByText('HIGH'));
                expect(await screen.findByText('Raise Alpha to HIGH?')).toBeInTheDocument();

                rerender(<ChannelInfoAttributes channelId='channel2'/>);

                expect(screen.getByTestId('channelInfoAttributes')).toBeInTheDocument();
                await waitFor(() => expect(screen.queryByRole('button', {name: 'Raise'})).not.toBeInTheDocument());
                expect(patchSpy).not.toHaveBeenCalled();
            });

            test('a first value doesn\'t ask', async () => {
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, makeState([rankField({bounds: [{operator: 'at_or_above', reference: 'self'}]}, {required: true})], [value('level', null)]));

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByText('HIGH'));

                await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'channel', CHANNEL_ID, [{field_id: 'level', value: 'opt_high'}]));
            });
        });

        describe('lowering below the channel\'s posts', () => {
            const refusal = {server_error_id: 'app.property_value.bounds_contained_values_channel.app_error', message: 'refused'};
            const state = () => mergeObjects(
                makeState([rankField({})], [value('level', 'opt_high')]),
                {entities: {channels: {channels: {[CHANNEL_ID]: {display_name: 'Alpha', name: 'alpha', delete_at: 0}}}}},
            );
            const lower = async () => {
                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                expect(await screen.findByRole('menu', {name: 'Level'})).toBeInTheDocument();
                await userEvent.click(screen.getByRole('menuitem', {name: 'LOW'}));
            };

            test('says how many posts are above the value and offers to archive', async () => {
                mockChannelPermissions = {...mockChannelPermissions, delete_private_channel: true};
                jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(refusal);
                const readSpy = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({
                    total_count: 3,
                    target_type_counts: {post: 3},
                    breaches: [{field_id: 'post_level', target_type: 'post', target_id: 'post1', value: 'opt_high'}],
                    targets: null,
                });
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state());

                await lower();

                expect(await screen.findByText('Can\'t lower Alpha to LOW')).toBeInTheDocument();
                expect(screen.getByText('3 posts in this channel are marked up to HIGH. A channel can\'t be lower than its posts, so those posts have to be changed to LOW or below first.')).toBeInTheDocument();
                expect(readSpy).toHaveBeenCalledWith('access_control', {value: {field_id: 'level', target_type: 'channel', target_id: CHANNEL_ID, value: 'opt_low'}}, 'post', 0, 1);
                expect(screen.queryByTestId('channelInfoAttributeError-level')).not.toBeInTheDocument();

                await userEvent.click(screen.getByRole('button', {name: 'Archive channel'}));

                expect(openModal).toHaveBeenCalledWith(expect.objectContaining({modalId: 'delete_channel', dialogProps: {channel: expect.objectContaining({id: CHANNEL_ID})}}));
            });

            test('still explains without the count when the posts can\'t be read, and offers no archive without the permission', async () => {
                jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(refusal);
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockRejectedValue({server_error_id: 'api.property.bounds_breaches.contained_values_hidden.app_error', status_code: 403});
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state());

                await lower();

                expect(await screen.findByText('Some posts in this channel are marked above LOW. A channel can\'t be lower than its posts, so those posts have to be changed to LOW or below first.')).toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Archive channel'})).not.toBeInTheDocument();
                expect(screen.queryByText(/Or archive this channel/)).not.toBeInTheDocument();
            });

            test('offers no archive for a channel that is already archived', async () => {
                mockChannelPermissions = {...mockChannelPermissions, delete_private_channel: true};
                jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(refusal);
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockRejectedValue(new Error('offline'));
                renderWithContext(
                    <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                    mergeObjects(state(), {entities: {channels: {channels: {[CHANNEL_ID]: {delete_at: 1}}}}}),
                );

                await lower();

                expect(await screen.findByText('Can\'t lower Alpha to LOW')).toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Archive channel'})).not.toBeInTheDocument();
            });

            test('closes when the channel changes', async () => {
                mockChannelPermissions = {...mockChannelPermissions, delete_private_channel: true};
                jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(refusal);
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockRejectedValue(new Error('offline'));
                const {rerender} = renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, withSecondChannel(state()));

                await lower();
                expect(await screen.findByText('Can\'t lower Alpha to LOW')).toBeInTheDocument();

                rerender(<ChannelInfoAttributes channelId='channel2'/>);

                expect(screen.getByTestId('channelInfoAttributes')).toBeInTheDocument();
                await waitFor(() => expect(screen.queryByRole('button', {name: 'Archive channel'})).not.toBeInTheDocument());
            });

            test('explains a refusal from a deferred save too', async () => {
                jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(refusal);
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockRejectedValue(new Error('offline'));
                const ref = React.createRef<ChannelInfoAttributesHandle>();
                renderWithContext(
                    <ChannelInfoAttributes
                        ref={ref}
                        channelId={CHANNEL_ID}
                        deferred={true}
                    />,
                    state(),
                );

                await lower();
                await waitFor(() => expect(ref.current!.hasPendingChanges()).toBe(true));
                let flushed: boolean | undefined;
                await act(async () => {
                    flushed = await ref.current!.flush();
                });

                expect(flushed).toBe(false);
                expect(await screen.findByText('Can\'t lower Alpha to LOW')).toBeInTheDocument();
                expect(screen.queryByTestId('channelInfoAttributeError-level')).not.toBeInTheDocument();
            });

            test('drops the explanation once a newer save has gone through', async () => {
                mockChannelPermissions = {...mockChannelPermissions, delete_private_channel: true};
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').
                    mockRejectedValueOnce(refusal).
                    mockResolvedValueOnce([]);
                let resolveBreaches: (value: PropertyBoundsBreaches) => void = () => {};
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockImplementation(() => new Promise((resolve) => {
                    resolveBreaches = resolve;
                }));
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state());

                await lower();
                await waitFor(() => expect(Client4.getPropertyBoundsBreaches).toHaveBeenCalledTimes(1));

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByRole('menuitem', {name: 'MID'}));
                await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(2));

                await act(async () => {
                    resolveBreaches({total_count: 3, target_type_counts: {post: 3}, breaches: [], targets: null});
                });

                expect(screen.queryByText('Can\'t lower Alpha to LOW')).not.toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Archive channel'})).not.toBeInTheDocument();
            });

            test('drops the explanation once a newer deferred save has gone through', async () => {
                mockChannelPermissions = {...mockChannelPermissions, delete_private_channel: true};
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').
                    mockRejectedValueOnce(refusal).
                    mockResolvedValueOnce([]);
                let resolveBreaches: (value: PropertyBoundsBreaches) => void = () => {};
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockImplementation(() => new Promise((resolve) => {
                    resolveBreaches = resolve;
                }));
                const ref = React.createRef<ChannelInfoAttributesHandle>();
                renderWithContext(
                    <ChannelInfoAttributes
                        ref={ref}
                        channelId={CHANNEL_ID}
                        deferred={true}
                    />,
                    state(),
                );

                await lower();
                await waitFor(() => expect(ref.current!.hasPendingChanges()).toBe(true));
                let flushed: boolean | undefined;
                await act(async () => {
                    flushed = await ref.current!.flush();
                });
                expect(flushed).toBe(false);
                await waitFor(() => expect(Client4.getPropertyBoundsBreaches).toHaveBeenCalledTimes(1));

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByRole('menuitem', {name: 'MID'}));
                await act(async () => {
                    flushed = await ref.current!.flush();
                });
                expect(flushed).toBe(true);
                expect(patchSpy).toHaveBeenCalledTimes(2);

                await act(async () => {
                    resolveBreaches({total_count: 3, target_type_counts: {post: 3}, breaches: [], targets: null});
                });

                expect(screen.queryByText('Can\'t lower Alpha to LOW')).not.toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Archive channel'})).not.toBeInTheDocument();
            });

            test('drops the explanation when a later deferred save went through before the refusal came back', async () => {
                mockChannelPermissions = {...mockChannelPermissions, delete_private_channel: true};
                let rejectFirstPatch: (err: unknown) => void = () => {};
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').
                    mockImplementationOnce(() => new Promise((_resolve, reject) => {
                        rejectFirstPatch = reject;
                    })).
                    mockResolvedValueOnce([]);
                const breachesSpy = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 3, target_type_counts: {post: 3}, breaches: [], targets: null});
                const ref = React.createRef<ChannelInfoAttributesHandle>();
                renderWithContext(
                    <ChannelInfoAttributes
                        ref={ref}
                        channelId={CHANNEL_ID}
                        deferred={true}
                    />,
                    state(),
                );

                await lower();
                await waitFor(() => expect(ref.current!.hasPendingChanges()).toBe(true));
                let firstFlush: Promise<boolean> = Promise.resolve(true);
                await act(async () => {
                    firstFlush = ref.current!.flush();
                });
                expect(patchSpy).toHaveBeenCalledTimes(1);

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-level'));
                await userEvent.click(await screen.findByRole('menuitem', {name: 'MID'}));
                let flushed: boolean | undefined;
                await act(async () => {
                    flushed = await ref.current!.flush();
                });
                expect(flushed).toBe(true);

                await act(async () => {
                    rejectFirstPatch(refusal);
                    await firstFlush;
                });
                await waitFor(() => expect(breachesSpy).toHaveBeenCalledTimes(1));
                await act(async () => {});

                expect(screen.queryByText('Can\'t lower Alpha to LOW')).not.toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Archive channel'})).not.toBeInTheDocument();
            });

            test('still explains a refusal after a save of a different attribute went through', async () => {
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').
                    mockRejectedValueOnce(refusal).
                    mockResolvedValueOnce([]);
                let resolveBreaches: (value: PropertyBoundsBreaches) => void = () => {};
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockImplementation(() => new Promise((resolve) => {
                    resolveBreaches = resolve;
                }));
                const program = field('program', {options: [{id: 'opt_a', name: 'PROGRAM_A'}, {id: 'opt_b', name: 'PROGRAM_B'}]});
                renderWithContext(
                    <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                    mergeObjects(
                        makeState([rankField({}), program], [value('level', 'opt_high'), value('program', 'opt_a')]),
                        {entities: {channels: {channels: {[CHANNEL_ID]: {display_name: 'Alpha', name: 'alpha', delete_at: 0}}}}},
                    ),
                );

                await lower();
                await waitFor(() => expect(Client4.getPropertyBoundsBreaches).toHaveBeenCalledTimes(1));

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
                await userEvent.click(await screen.findByRole('menuitem', {name: 'PROGRAM_B'}));
                await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'channel', CHANNEL_ID, [{field_id: 'program', value: 'opt_b'}]));

                await act(async () => {
                    resolveBreaches({total_count: 3, target_type_counts: {post: 3}, breaches: [], targets: null});
                });

                expect(await screen.findByText('Can\'t lower Alpha to LOW')).toBeInTheDocument();
            });

            test('still explains a refusal that comes back after a save of a different attribute went through', async () => {
                let rejectFirstPatch: (err: unknown) => void = () => {};
                const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').
                    mockImplementationOnce(() => new Promise((_resolve, reject) => {
                        rejectFirstPatch = reject;
                    })).
                    mockResolvedValueOnce([]);
                jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 3, target_type_counts: {post: 3}, breaches: [], targets: null});
                const program = field('program', {options: [{id: 'opt_a', name: 'PROGRAM_A'}, {id: 'opt_b', name: 'PROGRAM_B'}]});
                renderWithContext(
                    <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                    mergeObjects(
                        makeState([rankField({}), program], [value('level', 'opt_high'), value('program', 'opt_a')]),
                        {entities: {channels: {channels: {[CHANNEL_ID]: {display_name: 'Alpha', name: 'alpha', delete_at: 0}}}}},
                    ),
                );

                await lower();
                await waitFor(() => expect(patchSpy).toHaveBeenCalledTimes(1));

                await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
                await userEvent.click(await screen.findByRole('menuitem', {name: 'PROGRAM_B'}));
                await waitFor(() => expect(patchSpy).toHaveBeenCalledWith('access_control', 'channel', CHANNEL_ID, [{field_id: 'program', value: 'opt_b'}]));

                await act(async () => {
                    rejectFirstPatch(refusal);
                });

                expect(await screen.findByText('Can\'t lower Alpha to LOW')).toBeInTheDocument();
            });

            test('another refusal keeps the error in the row', async () => {
                jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue({server_error_id: 'app.property_value.bounds_violated.app_error'});
                const readSpy = jest.spyOn(Client4, 'getPropertyBoundsBreaches');
                renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state());

                await lower();

                expect(await screen.findByTestId('channelInfoAttributeError-level')).toBeInTheDocument();
                expect(readSpy).not.toHaveBeenCalled();
            });
        });

        test('locks an empty set_on_create attribute and leaves it out of Add attribute', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([rankField({mutability: 'set_on_create'}, {required: true}), {...rankField({mutability: 'set_on_create'}), id: 'optional', name: 'optional'}], []),
            );

            expect(screen.queryByTestId('channelInfoAttributeEdit-level')).not.toBeInTheDocument();
            expect(screen.getByLabelText('This attribute can only be set when a channel is created')).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });

        // Over 1000 options, the server sends none, so there is nothing to pick from.
        test('locks an attribute whose option list was withheld, and says why', () => {
            const withheld = (id: string, required?: boolean) => field(id, {required, options: [], attrs: {options: undefined, options_omitted: true}});
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([withheld('program', true), withheld('region'), withheld('optional')], [value('region', 'opt_region')]),
            );

            expect(screen.getAllByLabelText('This attribute has too many options to be edited here')).toHaveLength(2);
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-region')).not.toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAddAttributeButton')).not.toBeInTheDocument();
        });
    });

    // The server refuses every session write to these, so an editor here can only
    // ever end in "Couldn't save".
    describe('an attribute whose values an integration owns', () => {
        const SOURCE_MANAGED_LOCK = 'This attribute is managed by an integration and cannot be changed here';

        const ownership: Array<[string, Record<string, unknown>]> = [
            ['a protected plugin attribute', {protected: true, source_plugin_id: 'com.example.markings'}],
            ['an owner-managed attribute', {owners: [{id: 'com.example.scim', type: 'plugin', scopes: []}]}],
            ['an ldap-synced attribute', {ldap: 'department'}],
            ['a saml-synced attribute', {saml: 'Department'}],
        ];

        test.each(ownership)('%s shows its value as a read-only chip behind a lock', (_name, attrs) => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {attrs})], [value('program', 'opt_program')]),
            );

            expect(screen.getByTestId('attributeChip')).toHaveTextContent('VALUE_PROGRAM');
            expect(screen.getByLabelText(SOURCE_MANAGED_LOCK)).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
        });

        // The lock must not be type-partial: every option-valued shape a marking
        // takes has to reach it, not just the plain select the other cases use.
        test.each(['select', 'multiselect', 'rank'] as const)('a %s attribute an integration owns has no editor', (type) => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState(
                    [field('program', {type, attrs: {protected: true, source_plugin_id: 'com.example.markings'}})],
                    [value('program', type === 'multiselect' ? ['opt_program'] : 'opt_program')],
                ),
            );

            expect(screen.getByTestId('attributeChip')).toHaveTextContent('VALUE_PROGRAM');
            expect(screen.getByLabelText(SOURCE_MANAGED_LOCK)).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
        });

        // Unlike the change policy, the integration owns the value before there
        // is one, so the lock has to survive an empty row.
        test.each(ownership)('%s is locked and unfillable while still unset', (_name, attrs) => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true, attrs})], []),
            );

            expect(screen.getByTestId('channelInfoAttributeUnset-program')).toBeInTheDocument();
            expect(screen.getByLabelText(SOURCE_MANAGED_LOCK)).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
        });

        // A second, ordinary attribute keeps the menu itself on screen, so the
        // assertion is that this one entry is missing rather than the whole menu.
        test.each(ownership)('%s is not offered in the Add attribute menu', async (_name, attrs) => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {attrs}), field('region')], []),
            );

            // Optional and unset, so it must not have leaked in as a locked empty
            // row either.
            expect(screen.queryByTestId('channelInfoAttributeRow-program')).not.toBeInTheDocument();

            await userEvent.click(screen.getByTestId('channelInfoAddAttributeButton'));

            expect(await screen.findByTestId('channelInfoAddAttribute-region')).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAddAttribute-program')).not.toBeInTheDocument();
        });

        // Both reasons apply; the one the user cannot work around is the useful one.
        test('names the integration rather than the change policy when both would lock it', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState(
                    [field('program', {changePolicy: 'never', attrs: {protected: true, source_plugin_id: 'com.example.markings'}})],
                    [value('program', 'opt_program')],
                ),
            );

            expect(screen.getByLabelText(SOURCE_MANAGED_LOCK)).toBeInTheDocument();
            expect(screen.queryByLabelText('This attribute cannot be changed after it is set')).not.toBeInTheDocument();
        });

        test('a text attribute an integration owns renders as text with no editor to open', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState(
                    [field('program', {type: 'text', attrs: {protected: true, source_plugin_id: 'com.example.markings'}})],
                    [value('program', 'REL TO USA')],
                ),
            );

            expect(screen.getByTestId('channelInfoAttributeRow-program')).toHaveTextContent('REL TO USA');
            expect(screen.getByLabelText(SOURCE_MANAGED_LOCK)).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
            expect(screen.queryByTestId('channelAttributeEdit-program')).not.toBeInTheDocument();
        });

        // Ownership is the only thing that locks: a field the same plugin created
        // but left unreserved must keep its editor.
        test('leaves a plugin-created attribute that is not reserved editable', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {attrs: {source_plugin_id: 'com.example.markings'}})], [value('program', 'opt_program')]),
            );

            expect(screen.getByTestId('channelInfoAttributeEdit-program')).toBeInTheDocument();
            expect(screen.queryByLabelText(SOURCE_MANAGED_LOCK)).not.toBeInTheDocument();
        });
    });

    describe('graph attributes', () => {
        const graphProgram = (overrides: FieldOptions = {}) => field('program', {type: 'graph', ...overrides});

        beforeEach(() => {
            // The picker pages the options endpoint and caches the walk and the
            // option names at module level, so both outlive a single test.
            clearPropertyFieldOptionWalks();
            clearGraphOptionNameCache();
            jest.spyOn(Client4, 'getPropertyFieldOptions').mockResolvedValue({
                options: [{id: 'opt_program', name: 'VALUE_PROGRAM', create_at: 1}],
                has_more: false,
            });
        });

        test('saves a picked option as an array of ids', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([graphProgram({required: true})], [value('program', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            await userEvent.click(await screen.findByRole('menuitemcheckbox', {name: 'VALUE_PROGRAM'}));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: ['opt_program']}],
            ));
        });

        test('deselecting the only selected value saves null', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([graphProgram()], [value('program', ['opt_program'])]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            const option = await screen.findByRole('menuitemcheckbox', {name: 'VALUE_PROGRAM'});
            expect(option).toHaveAttribute('aria-checked', 'true');

            await userEvent.click(option);

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: null}],
            ));
        });

        test('offers an unset graph attribute in the Add attribute menu', async () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('shown', {required: true}), graphProgram()], [value('shown', 'opt_shown')]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAddAttributeButton'));

            expect(await screen.findByTestId('channelInfoAddAttribute-program')).toBeInTheDocument();
        });

        test('a locked graph attribute renders the read-only chip and no picker', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([graphProgram({changePolicy: 'never'})], [value('program', ['opt_program'])]),
            );

            expect(screen.getByTestId('attributeChip')).toHaveTextContent('VALUE_PROGRAM');
            expect(screen.getByTestId('channelInfoAttributeLock-program')).toBeInTheDocument();
            expect(screen.queryByTestId('channelInfoAttributeEdit-program')).not.toBeInTheDocument();
        });
    });

    describe('multiselect', () => {
        const multiOptions = [
            {id: 'opt_a', name: 'VALUE_A'},
            {id: 'opt_b', name: 'VALUE_B'},
        ];
        const multiField = (overrides: FieldOptions = {}) => field('tags', {type: 'multiselect', options: multiOptions, ...overrides});

        test('a read-only multiselect renders one chip per value, not a joined list', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([multiField({changePolicy: 'never'})], [value('tags', ['opt_a', 'opt_b'])]),
            );

            const chips = screen.getAllByTestId('attributeChip');
            expect(chips).toHaveLength(2);
            expect(chips[0]).toHaveTextContent('VALUE_A');
            expect(chips[1]).toHaveTextContent('VALUE_B');

            // The joined displayValue reads as one marking rather than two.
            expect(screen.queryByText('VALUE_A, VALUE_B')).not.toBeInTheDocument();
        });

        test('picking a second option adds a chip alongside the first', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([multiField()], [value('tags', ['opt_a'])]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-tags'));
            await userEvent.click(await screen.findByText('VALUE_B'));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'tags', value: ['opt_a', 'opt_b']}],
            ));
        });

        test('removing one chip keeps the other, without opening the menu', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([multiField()], [value('tags', ['opt_a', 'opt_b'])]),
            );

            await userEvent.click(screen.getByRole('button', {name: 'Remove VALUE_A'}));

            expect(screen.queryByRole('menu', {name: 'Tags'})).not.toBeInTheDocument();
            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'tags', value: ['opt_b']}],
            ));
            expect(patchSpy).toHaveBeenCalledTimes(1);
        });

        test('removing the last chip saves null', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([multiField()], [value('tags', ['opt_a'])]),
            );

            await userEvent.click(screen.getByRole('button', {name: 'Remove VALUE_A'}));

            await waitFor(() => expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'tags', value: null}],
            ));
        });
    });

    describe('a required attribute with Required on', () => {
        const requiredState = (fields: PropertyField[], values: Array<PropertyValue<unknown>>) => {
            const state = makeState(fields, values);
            state.entities!.general!.config!.FeatureFlagChannelAttributesRequired = 'true';

            // Already loaded, so the missing-value indicators don't fetch.
            state.entities!.properties!.loadedValueTargets = {[CHANNEL_ID]: true};
            return state;
        };
        const multiOptions = [
            {id: 'opt_a', name: 'VALUE_A'},
            {id: 'opt_b', name: 'VALUE_B'},
        ];

        test('offers no remove control on a set single-select value', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                requiredState([field('program', {required: true})], [value('program', 'opt_program')]),
            );

            expect(screen.getByTestId('channelInfoAttributeEdit-program')).toHaveTextContent('VALUE_PROGRAM');
            expect(screen.queryByRole('button', {name: 'Remove VALUE_PROGRAM'})).not.toBeInTheDocument();
        });

        test('still offers the remove control while Required is off', () => {
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], [value('program', 'opt_program')]),
            );

            expect(screen.getByRole('button', {name: 'Remove VALUE_PROGRAM'})).toBeInTheDocument();
        });

        test('keeps the last multiselect value but lets either of two go', () => {
            const tags = field('tags', {type: 'multiselect', options: multiOptions, required: true});
            const {unmount} = renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                requiredState([tags], [value('tags', ['opt_a'])]),
            );
            expect(screen.queryByRole('button', {name: 'Remove VALUE_A'})).not.toBeInTheDocument();
            unmount();

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                requiredState([tags], [value('tags', ['opt_a', 'opt_b'])]),
            );
            expect(screen.getByRole('button', {name: 'Remove VALUE_A'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Remove VALUE_B'})).toBeInTheDocument();
        });

        test('unpicking the last multiselect value from the menu sends nothing', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                requiredState([field('tags', {type: 'multiselect', options: multiOptions, required: true})], [value('tags', ['opt_a'])]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-tags'));
            await userEvent.click(within(await screen.findByRole('menu', {name: 'Tags'})).getByText('VALUE_A'));

            expect(patchSpy).not.toHaveBeenCalled();
        });

        test('emptying a text value sends nothing and keeps the old value', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                requiredState([field('note', {required: true, type: 'text'})], [value('note', 'hello')]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-note'));
            const input = await screen.findByTestId('channelAttributeEdit-note');
            await userEvent.clear(input);
            await userEvent.type(input, '{Enter}');

            expect(patchSpy).not.toHaveBeenCalled();
            expect(await screen.findByText('hello')).toBeInTheDocument();
        });

        test('says the attribute is required when the server refuses an empty value', async () => {
            jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue({
                message: 'This attribute is required and cannot be left empty.',
                server_error_id: 'app.property_value.required.app_error',
                status_code: 400,
            });

            // Required off: the remove control is offered, the server still refuses.
            renderWithContext(
                <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
                makeState([field('program', {required: true})], [value('program', 'opt_program')]),
            );

            await userEvent.click(screen.getByRole('button', {name: 'Remove VALUE_PROGRAM'}));

            const error = await screen.findByTestId('channelInfoAttributeError-program');
            expect(error).toHaveTextContent('Program is required. Choose a value instead of clearing it.');
            expect(error).not.toHaveTextContent('Try again');
        });
    });

    describe('deferred mode', () => {
        test('stages an edit locally, without writing through the property API', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);

            renderWithContext(
                <ChannelInfoAttributes
                    channelId={CHANNEL_ID}
                    deferred={true}
                />,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
            await userEvent.click(screen.getByRole('menuitem', {name: 'VALUE_PROGRAM'}));

            // The menu closes on pick, so this chip can only be the trigger's.
            await waitFor(() => expect(screen.queryByRole('menu', {name: 'Program'})).not.toBeInTheDocument());
            expect(await screen.findByTestId('attributeChip')).toHaveTextContent('VALUE_PROGRAM');
            expect(patchSpy).not.toHaveBeenCalled();
        });

        test('reports pending state through onPendingChange as edits are staged and flushed', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);
            const onPendingChange = jest.fn();
            const ref = React.createRef<ChannelInfoAttributesHandle>();

            renderWithContext(
                <ChannelInfoAttributes
                    ref={ref}
                    channelId={CHANNEL_ID}
                    deferred={true}
                    onPendingChange={onPendingChange}
                />,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            expect(onPendingChange).toHaveBeenLastCalledWith(false);

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
            await userEvent.click(screen.getByRole('menuitem', {name: 'VALUE_PROGRAM'}));

            await waitFor(() => expect(onPendingChange).toHaveBeenLastCalledWith(true));
            expect(ref.current?.hasPendingChanges()).toBe(true);

            await act(async () => {
                await ref.current?.flush();
            });

            expect(patchSpy).toHaveBeenCalledWith(
                'access_control',
                'channel',
                CHANNEL_ID,
                [{field_id: 'program', value: 'opt_program'}],
            );
            expect(ref.current?.hasPendingChanges()).toBe(false);
            expect(onPendingChange).toHaveBeenLastCalledWith(false);
        });

        test('discard reverts a staged edit without ever saving it', async () => {
            const patchSpy = jest.spyOn(Client4, 'patchPropertyValues').mockResolvedValue([]);
            const ref = React.createRef<ChannelInfoAttributesHandle>();

            renderWithContext(
                <ChannelInfoAttributes
                    ref={ref}
                    channelId={CHANNEL_ID}
                    deferred={true}
                />,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
            await userEvent.click(screen.getByRole('menuitem', {name: 'VALUE_PROGRAM'}));
            await waitFor(() => expect(ref.current?.hasPendingChanges()).toBe(true));

            act(() => {
                ref.current?.discard();
            });

            expect(screen.queryByTestId('attributeChip')).not.toBeInTheDocument();
            expect(ref.current?.hasPendingChanges()).toBe(false);
            expect(patchSpy).not.toHaveBeenCalled();
        });

        test('flush reports failure and keeps the edit staged for a retry', async () => {
            jest.spyOn(Client4, 'patchPropertyValues').mockRejectedValue(new Error('403'));
            const ref = React.createRef<ChannelInfoAttributesHandle>();

            renderWithContext(
                <ChannelInfoAttributes
                    ref={ref}
                    channelId={CHANNEL_ID}
                    deferred={true}
                />,
                makeState([field('program', {required: true})], [value('program', null)]),
            );

            await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-program'));
            expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
            await userEvent.click(screen.getByRole('menuitem', {name: 'VALUE_PROGRAM'}));
            await waitFor(() => expect(ref.current?.hasPendingChanges()).toBe(true));

            let flushed: boolean | undefined;
            await act(async () => {
                flushed = await ref.current?.flush();
            });

            expect(flushed).toBe(false);
            expect(ref.current?.hasPendingChanges()).toBe(true);
            expect(await screen.findByTestId('channelInfoAttributeError-program')).toBeInTheDocument();
        });
    });
});

describe('ChannelInfoAttributes missing required attributes', () => {
    const OTHER_CHANNEL_ID = 'channel2';

    function loadedState(fields: PropertyField[], values: Array<PropertyValue<unknown>> = [], pending: {channelId: string; fieldId: string} | null = null, memberLoaded = true): DeepPartial<GlobalState> {
        return mergeObjects(makeState(fields, values), {
            entities: {
                general: {config: {FeatureFlagChannelAttributesRequired: 'true'}},
                properties: {loadedValueTargets: {[CHANNEL_ID]: true}},
                ...(memberLoaded ? {
                    channels: {myMembers: {[CHANNEL_ID]: {channel_id: CHANNEL_ID, user_id: 'user1', roles: 'channel_user channel_admin'}}},
                    roles: {roles: {channel_user: {name: 'channel_user', permissions: []}, channel_admin: {name: 'channel_admin', permissions: []}}},
                } : {}),
            },
            views: {rhs: {pendingChannelAttributeEdit: pending}},
        } as DeepPartial<GlobalState>);
    }

    const pendingFor = (fieldId: string, channelId = CHANNEL_ID) => ({channelId, fieldId});

    beforeEach(() => {
        mockChannelPermissions = {read_channel: true, manage_channel_roles: true};
        Element.prototype.scrollIntoView = jest.fn();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('a missing required select row shows a red label and a Select a value pill', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('program', {required: true})]),
        );

        expect(screen.getByTestId('channelInfoAttributeMissing-program')).toHaveTextContent('Select a value');
        expect(screen.getByText('Program')).toHaveClass('ChannelInfoAttributes__label--missing');
        expect(screen.queryByText('Not set')).not.toBeInTheDocument();
    });

    test('a missing required text row shows an Enter a value pill that opens the editor', async () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('notes', {required: true, type: 'text', options: []})]),
        );

        expect(screen.getByTestId('channelInfoAttributeMissing-notes')).toHaveTextContent('Enter a value');
        await userEvent.click(screen.getByTestId('channelInfoAttributeEdit-notes'));
        expect(screen.getByTestId('channelAttributeEdit-notes')).toHaveFocus();
    });

    test('a row with a value, an optional row and a row the viewer cannot set are not highlighted', () => {
        renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([
                field('program', {required: true}),
                field('tempo', {required: true, permissionValues: 'sysadmin'}),
            ], [value('program', 'opt_program')]),
        );

        expect(screen.queryByTestId('channelInfoAttributeMissing-program')).not.toBeInTheDocument();
        expect(screen.queryByTestId('channelInfoAttributeMissing-tempo')).not.toBeInTheDocument();
        expect(screen.getByText('Tempo')).not.toHaveClass('ChannelInfoAttributes__label--missing');
    });

    test('a pending edit opens the select editor with focus inside it, scrolls to it and is cleared', async () => {
        const {store} = renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('program', {required: true})], [], pendingFor('program')),
        );

        const menu = await screen.findByRole('menu', {name: 'Program'});
        await waitFor(() => expect(Element.prototype.scrollIntoView).toHaveBeenCalled());

        // The scroll runs a frame after the menu opens; focus must still be in the menu after it.
        await waitFor(() => expect(menu).toContainElement(document.activeElement as HTMLElement));
        expect(store.getState().views.rhs.pendingChannelAttributeEdit).toBeNull();
    });

    test('a pending edit moves focus into a text editor', async () => {
        const {store} = renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('notes', {required: true, type: 'text', options: []})], [], pendingFor('notes')),
        );

        await waitFor(() => expect(screen.getByTestId('channelAttributeEdit-notes')).toHaveFocus());
        expect(store.getState().views.rhs.pendingChannelAttributeEdit).toBeNull();
    });

    test('a pending edit for another channel opens nothing and is cleared', async () => {
        const {store} = renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('program', {required: true})], [], pendingFor('program', OTHER_CHANNEL_ID)),
        );

        await waitFor(() => expect(store.getState().views.rhs.pendingChannelAttributeEdit).toBeNull());
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('an editor opened by a pending edit does not reopen on the next channel', async () => {
        const state = mergeObjects(loadedState([field('program', {required: true})], [], pendingFor('program')), {
            entities: {
                channels: {
                    channels: {[OTHER_CHANNEL_ID]: {id: OTHER_CHANNEL_ID, team_id: TEAM_ID, type: 'P'}},
                    myMembers: {[OTHER_CHANNEL_ID]: {channel_id: OTHER_CHANNEL_ID, user_id: 'user1', roles: 'channel_user channel_admin'}},
                },
                properties: {loadedValueTargets: {[OTHER_CHANNEL_ID]: true}},
            },
        } as DeepPartial<GlobalState>);
        const {rerender} = renderWithContext(<ChannelInfoAttributes channelId={CHANNEL_ID}/>, state);

        expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();

        rerender(<ChannelInfoAttributes channelId={OTHER_CHANNEL_ID}/>);

        expect(await screen.findByTestId('channelInfoAttributeEdit-program')).toBeInTheDocument();
        await waitFor(() => expect(screen.queryByRole('menu', {name: 'Program'})).not.toBeInTheDocument());
    });

    test('a pending edit for a row the viewer cannot edit opens nothing and is cleared', async () => {
        const {store} = renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('program', {required: true}), field('tempo', {required: true, permissionValues: 'sysadmin'})], [], pendingFor('tempo')),
        );

        await waitFor(() => expect(store.getState().views.rhs.pendingChannelAttributeEdit).toBeNull());
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
    });

    test('the deferred instance ignores a pending edit and leaves it for the panel', () => {
        const {store} = renderWithContext(
            <ChannelInfoAttributes
                channelId={CHANNEL_ID}
                deferred={true}
            />,
            loadedState([field('program', {required: true})], [], pendingFor('program')),
        );

        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
        expect(store.getState().views.rhs.pendingChannelAttributeEdit).toEqual(pendingFor('program'));
    });

    test('a pending edit waits for the member and roles to load, then opens the editor and clears', async () => {
        const {store} = renderWithContext(
            <ChannelInfoAttributes channelId={CHANNEL_ID}/>,
            loadedState([field('program', {required: true})], [], pendingFor('program'), false),
        );

        // Nothing decides editability yet: the request stays and no editor opens.
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
        expect(store.getState().views.rhs.pendingChannelAttributeEdit).toEqual(pendingFor('program'));

        act(() => {
            store.dispatch({type: RoleTypes.RECEIVED_ROLES, data: [{name: 'channel_user', permissions: []}, {name: 'channel_admin', permissions: []}]});
            store.dispatch({type: ChannelTypes.RECEIVED_MY_CHANNEL_MEMBER, data: {channel_id: CHANNEL_ID, user_id: 'user1', roles: 'channel_user channel_admin'}});
        });

        expect(await screen.findByRole('menu', {name: 'Program'})).toBeInTheDocument();
        await waitFor(() => expect(store.getState().views.rhs.pendingChannelAttributeEdit).toBeNull());
    });
});
