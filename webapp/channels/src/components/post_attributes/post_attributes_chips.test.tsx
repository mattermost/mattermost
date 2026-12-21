// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';
import type {Post} from '@mattermost/types/posts';
import type {FieldType, PropertyField, PropertyValue} from '@mattermost/types/properties';

import {act, fireEvent, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {RootHtmlPortalId} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import PostAttributesChips from './post_attributes_chips';

const GROUP_ID = 'group_id';
const CHANNEL_ID = 'channel_id';
const TEAM_ID = 'team_id';
const POST_ID = 'post_id';

const OPTIONS = [
    {id: 'opt_secret', name: 'SECRET', color: 'red'},
    {id: 'opt_unclassified', name: 'UNCLASSIFIED', color: 'green'},
];

function makeField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'field_1',
        group_id: GROUP_ID,
        name: 'classification',
        type: 'select',
        object_type: 'post',
        target_type: 'channel',
        target_id: CHANNEL_ID,
        attrs: {options: OPTIONS},
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: 'user_1',
        updated_by: 'user_1',
        ...overrides,
    };
}

function makeValue(overrides: Partial<PropertyValue<unknown>> = {}): PropertyValue<unknown> {
    return {
        id: 'value_1',
        target_id: POST_ID,
        target_type: 'post',
        group_id: GROUP_ID,
        field_id: 'field_1',
        value: 'opt_secret',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: 'user_1',
        updated_by: 'user_1',
        ...overrides,
    };
}

const alice = TestHelper.getUserMock({id: 'user_alice', username: 'alice'});
const bob = TestHelper.getUserMock({id: 'user_bob', username: 'bob'});

function makeState(fields: PropertyField[], values: Array<PropertyValue<unknown>>) {
    const byId: Record<string, PropertyField> = {};
    fields.forEach((f) => {
        byId[f.id] = f;
    });

    const byTargetId: Record<string, Record<string, PropertyValue<unknown>>> = {};
    values.forEach((v) => {
        byTargetId[v.target_id] = {...byTargetId[v.target_id], [v.field_id]: v};
    });

    return {
        entities: {
            channels: {
                channels: {
                    [CHANNEL_ID]: {id: CHANNEL_ID, team_id: TEAM_ID},
                },
            },
            general: {config: {}, license: {}},
            preferences: {myPreferences: {}},
            users: {
                profiles: {
                    [alice.id]: alice,
                    [bob.id]: bob,
                },
            },
            properties: {
                fields: {byId, byObjectType: {post: {[GROUP_ID]: byId}}},
                values: {byTargetId, byFieldId: {}},
                groups: {byId: {[GROUP_ID]: {id: GROUP_ID, name: 'access_control'}}, byName: {access_control: {id: GROUP_ID, name: 'access_control'}}},
            },
        },
    };
}

const post = {id: POST_ID} as Post;
const channel = {id: CHANNEL_ID, team_id: TEAM_ID} as Channel;

// Three single-valued attributes. With the default layout below two chips and the
// badge fit, so the third is hidden: the row has a "+1" and the card has a reason
// to exist.
const THREE_FIELDS = [
    makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
    makeField({id: 'f_b', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
    makeField({id: 'f_c', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
];
const THREE_VALUES = [
    makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
    makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_unclassified'}),
    makeValue({id: 'v_c', field_id: 'f_c', value: 'opt_secret'}),
];

// jsdom has no layout, so every width is zero and the fit would always show the
// most the cap allows. These widths are what the browser would report: how much
// room the frame has, and how wide each chip and the badge are. With the
// defaults, two chips and the badge fit (60 + 60 + 30 = 150) and three chips do
// not.
type Layout = {
    frame: number;
    chip: (element: Element) => number;
    badge: number;

    // Where the frame starts, where the header it sits in ends and where the column
    // that holds the header ends, for the tests that put the chips in a header.
    frameLeft?: number;
    headerRight?: number;
    columnRight?: number;
};

let layout: Layout;

// Each observer, the elements it observes and the width each had when the observer
// last heard about it.
type MockObserver = {
    callback: (entries: unknown[]) => void;
    widths: Map<Element, number>;
};
let resizeObservers: Set<MockObserver>;
const originalResizeObserver = global.ResizeObserver;

// Stands in for the browser: an observer hears about a resize only when one of the
// elements it observes has changed width since it last heard.
function notifyObservers() {
    resizeObservers.forEach((observer) => {
        let changed = false;
        observer.widths.forEach((width, target) => {
            const now = target.getBoundingClientRect().width;
            if (now !== width) {
                observer.widths.set(target, now);
                changed = true;
            }
        });
        if (changed) {
            observer.callback([]);
        }
    });
}

function resize() {
    act(() => {
        notifyObservers();
    });
}

// The browser calls the observers after layout and before it paints. Outside
// `act`, as in the browser, the DOM right after the call is what that paint would
// show: only what the callback committed synchronously is in it.
function resizeBeforePaint() {
    const reactGlobal = globalThis as {IS_REACT_ACT_ENVIRONMENT?: boolean};
    const wasActEnvironment = reactGlobal.IS_REACT_ACT_ENVIRONMENT;
    reactGlobal.IS_REACT_ACT_ENVIRONMENT = false;
    try {
        notifyObservers();
    } finally {
        reactGlobal.IS_REACT_ACT_ENVIRONMENT = wasActEnvironment;
    }
}

describe('PostAttributesChips', () => {
    beforeEach(() => {
        layout = {frame: 150, chip: () => 60, badge: 30};
        resizeObservers = new Set();

        jest.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function(this: Element) {
            let width = 0;
            let left = 0;
            if (this.classList.contains('PostAttributesChips')) {
                // The row is `fit-content`: as wide as the chips and the badge in it.
                width = Array.from(this.children).reduce((sum, child) => sum + child.getBoundingClientRect().width, 0);
            } else if (this.getAttribute('data-testid') === 'header-column') {
                width = layout.columnRight ?? 0;
            } else if (this.classList.contains('post__header')) {
                width = layout.headerRight ?? 0;
            } else if (this.classList.contains('PostAttributesChipsFrame')) {
                width = layout.frame;
                left = layout.frameLeft ?? 0;
            } else if (this.classList.contains('PostAttributesChips__overflow')) {
                width = layout.badge;
            } else if (this.classList.contains('PostAttributeChip')) {
                width = layout.chip(this);
            }

            return {width, height: 0, top: 0, left, right: left + width, bottom: 0, x: left, y: 0, toJSON: () => ({})} as DOMRect;
        });

        global.ResizeObserver = class {
            private observer: MockObserver;
            constructor(callback: (entries: unknown[]) => void) {
                this.observer = {callback, widths: new Map()};
                resizeObservers.add(this.observer);
            }
            observe(target: Element) {
                this.observer.widths.set(target, target.getBoundingClientRect().width);
            }
            unobserve(target: Element) {
                this.observer.widths.delete(target);
            }
            disconnect() {
                resizeObservers.delete(this.observer);
            }
        } as unknown as typeof ResizeObserver;
    });

    afterEach(() => {
        jest.restoreAllMocks();
        global.ResizeObserver = originalResizeObserver;
    });

    test('renders a chip for a set value, labelled by the option name', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField()], [makeValue()]),
        );

        expect(screen.getByTestId('post-attributes-chips')).toBeInTheDocument();

        // The stored value is the option id; the chip must show the option's name.
        expect(screen.getByText('SECRET')).toBeInTheDocument();
        expect(screen.queryByText('opt_secret')).not.toBeInTheDocument();
    });

    test('renders nothing when the channel has no applicable fields', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([], [makeValue()]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('renders nothing when the post has no values', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField()], []),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('renders nothing without a channel, so no scope chain resolves', () => {
        renderWithContext(
            <PostAttributesChips post={post}/>,
            makeState([makeField()], [makeValue()]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('ignores a channel-scoped field belonging to another channel', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField({target_id: 'other_channel'})], [makeValue()]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('renders a system-scoped field on any channel', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField({target_type: 'system', target_id: ''})], [makeValue()]),
        );

        expect(screen.getByText('SECRET')).toBeInTheDocument();
    });

    // teamId is derived from the channel inside the selector rather than passed in, so
    // these two cover the derivation, not just the filter.
    test('renders a team-scoped field when it targets the channel\'s team', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField({target_type: 'team', target_id: TEAM_ID})], [makeValue()]),
        );

        expect(screen.getByText('SECRET')).toBeInTheDocument();
    });

    test('ignores a team-scoped field belonging to another team', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField({target_type: 'team', target_id: 'other_team'})], [makeValue()]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('skips a hidden field even when it is set', () => {
        const field = makeField();
        field.attrs = {...field.attrs, visibility: 'hidden'};

        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([field], [makeValue()]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('treats an empty string as unset', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField()], [makeValue({value: ''})]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test.each([
        ['zero', 0],
        ['false', false],
    ])('treats %s as set and gives it a chip', (_label, raw) => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField({type: 'text', attrs: {}})], [makeValue({value: raw})]),
        );

        expect(screen.getByTestId('post-attributes-chips')).toBeInTheDocument();
        expect(screen.getByTestId('text-property')).toBeInTheDocument();
    });

    test('treats an empty array as unset', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField()], [makeValue({value: []})]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test.each([
        ['null', null],
        ['undefined', undefined],
    ])('treats %s as unset', (_label, raw) => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField()], [makeValue({value: raw})]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('renders nothing for an always field with no value', () => {
        const field = makeField();
        field.attrs = {...field.attrs, visibility: 'always'};

        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([field], []),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    test('orders chips by sort_order, then by name', () => {
        const fields = [
            makeField({id: 'f_c', name: 'charlie', attrs: {options: OPTIONS, sort_order: 20}}),
            makeField({id: 'f_b', name: 'bravo'}),
            makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
        ];
        const values = fields.map((f, i) => makeValue({id: `v_${i}`, field_id: f.id, value: 'opt_secret'}));

        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState(fields, values),
        );

        // Only the budget's worth renders, so the order is what decides which two.
        expect(screen.getByTestId('post-attributes-chips').textContent).toBe('SECRETSECRET+1');
    });

    // Reaching the same rule through the component: a value the renderer cannot
    // turn into a chip has to be indistinguishable from an unset one, right down
    // to the row not being mounted. Rendering the row would leave an empty
    // flex container with its own vertical margin under the message.
    describe('a value whose option no longer exists', () => {
        test('renders no row at all when it is the post only attribute', () => {
            const fields = [makeField({id: 'f_a', name: 'alpha'})];
            const values = [makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_withdrawn'})];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
            expect(screen.queryByText('opt_withdrawn')).not.toBeInTheDocument();
        });

        test('does not show the stored value as raw text alongside a valid chip', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_gone', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
                makeValue({id: 'v_gone', field_id: 'f_gone', value: 'opt_withdrawn'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['SECRET']);
            expect(screen.queryByText('opt_withdrawn')).not.toBeInTheDocument();
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });

        test('drops only the unresolvable entries of a multiselect', () => {
            const fields = [makeField({id: 'f_tags', name: 'tags', type: 'multiselect', attrs: {options: OPTIONS, sort_order: 10}})];
            const values = [makeValue({id: 'v_tags', field_id: 'f_tags', value: ['opt_secret', 'opt_withdrawn']})];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['SECRET']);
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });
    });

    // `PropertyValueRenderer` draws nothing for `date`, so a set value of that type
    // must be indistinguishable from an unset one, right down to the row not mounting.
    // Otherwise the post carries an empty flex container with its own vertical margin.
    describe('a field type with no renderer', () => {
        test('renders no row when a date field is the post only attribute', () => {
            const fields = [makeField({id: 'f_a', name: 'alpha', type: 'date' as FieldType})];
            const values = [makeValue({id: 'v_a', field_id: 'f_a', value: 1642694400000})];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
        });

        test('does not spend a chip slot or inflate +N', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_due', name: 'bravo', type: 'date', attrs: {sort_order: 20}}),
                makeField({id: 'f_b', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
                makeValue({id: 'v_due', field_id: 'f_due', value: 1642694400000}),
                makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_unclassified'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            // Both selects fit. Counting the date would show only SECRET, with a
            // blank second slot and a +1 nobody could account for.
            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['SECRET', 'UNCLASSIFIED']);
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });
    });

    describe('a multiuser field', () => {
        test('renders one chip for several stored users', () => {
            const fields = [makeField({id: 'f_rev', name: 'reviewers', type: 'multiuser' as FieldType, attrs: {}})];
            const values = [makeValue({id: 'v_rev', field_id: 'f_rev', value: [alice.id, bob.id]})];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('multiuser-property')).toHaveLength(1);
            expect(screen.getByTestId('multiuser-property')).toHaveTextContent('alice + 1 more');
        });

        test('spends one slot on the whole multiuser attribute', () => {
            const fields = [
                makeField({id: 'f_class', name: 'classification', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_rev', name: 'reviewers', type: 'multiuser' as FieldType, attrs: {sort_order: 20}}),
            ];
            const values = [
                makeValue({id: 'v_class', field_id: 'f_class', value: 'opt_secret'}),
                makeValue({id: 'v_rev', field_id: 'f_rev', value: [alice.id, bob.id, 'user_carol']}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            // The select and the people are two attributes, so two chips and
            // nothing left over.
            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['SECRET']);
            expect(screen.getByTestId('multiuser-property')).toHaveTextContent('alice + 2 more');
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });

        // A user id resolves asynchronously, so a count taken at allocation
        // time cannot tell a deleted user from an unfetched one. The
        // slot is kept and the placeholder is drawn rather than the row shrinking
        // under the user after the fact.
        test('counts a user that does not resolve among the others', () => {
            const fields = [makeField({id: 'f_rev', name: 'reviewers', type: 'multiuser' as FieldType, attrs: {}})];
            const values = [makeValue({id: 'v_rev', field_id: 'f_rev', value: [alice.id, 'user_deleted']})];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getByTestId('multiuser-property')).toHaveTextContent('alice + 1 more');
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });
    });

    describe('the chip budget', () => {
        const MULTI_OPTIONS = [
            {id: 'opt_a', name: 'ALPHA', color: 'blue'},
            {id: 'opt_b', name: 'BRAVO', color: 'purple'},
            {id: 'opt_c', name: 'CHARLIE', color: 'pink'},
            {id: 'opt_d', name: 'DELTA', color: 'yellow'},
        ];

        // The budget is spent on attributes: a four-value multiselect is one
        // chip, and the `+N` counts attributes.
        test('renders a four-entry multiselect as one chip, and the select behind it', () => {
            const fields = [
                makeField({id: 'f_tags', name: 'tags', type: 'multiselect', attrs: {options: MULTI_OPTIONS, sort_order: 10}}),
                makeField({id: 'f_class', name: 'classification', attrs: {options: OPTIONS, sort_order: 20}}),
            ];
            const values = [
                makeValue({id: 'v_tags', field_id: 'f_tags', value: ['opt_a', 'opt_b', 'opt_c', 'opt_d']}),
                makeValue({id: 'v_class', field_id: 'f_class', value: 'opt_secret'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['ALPHA + 3 more', 'SECRET']);
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });

        test('a post with three attributes, the first a five-value multiselect, shows two chips and +1, not +5', () => {
            const five = [...MULTI_OPTIONS, {id: 'opt_e', name: 'ECHO', color: 'red'}];
            const fields = [
                makeField({id: 'f_tags', name: 'tags', type: 'multiselect', attrs: {options: five, sort_order: 10}}),
                makeField({id: 'f_class', name: 'classification', attrs: {options: OPTIONS, sort_order: 20}}),
                makeField({id: 'f_other', name: 'other', attrs: {options: OPTIONS, sort_order: 30}}),
            ];
            const values = [
                makeValue({id: 'v_tags', field_id: 'f_tags', value: ['opt_a', 'opt_b', 'opt_c', 'opt_d', 'opt_e']}),
                makeValue({id: 'v_class', field_id: 'f_class', value: 'opt_secret'}),
                makeValue({id: 'v_other', field_id: 'f_other', value: 'opt_unclassified'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('select-property')).toHaveLength(2);
            expect(screen.getByTestId('post-attributes-overflow')).toHaveTextContent('+1');
            expect(screen.getByTestId('post-attributes-overflow')).toHaveAccessibleName('1 more attribute');
        });

        test('the value chips and the +N chip are compact small Compass chips', () => {
            const fields = [
                makeField({id: 'f_a', name: 'a', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_b', name: 'b', attrs: {options: OPTIONS, sort_order: 20}}),
                makeField({id: 'f_c', name: 'c', attrs: {options: OPTIONS, sort_order: 30}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
                makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_secret'}),
                makeValue({id: 'v_c', field_id: 'f_c', value: 'opt_secret'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            const chips = [...screen.getAllByTestId('select-property'), screen.getByTestId('post-attributes-overflow')];
            expect(chips).toHaveLength(3);
            for (const chip of chips) {
                expect(chip.className).toMatch(/chip--size-small/);
                expect(chip.className).toMatch(/chip--compact/);
            }
        });

        test('renders a multiselect that follows a select as one chip', () => {
            const fields = [
                makeField({id: 'f_class', name: 'classification', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_tags', name: 'tags', type: 'multiselect', attrs: {options: MULTI_OPTIONS, sort_order: 20}}),
            ];
            const values = [
                makeValue({id: 'v_class', field_id: 'f_class', value: 'opt_secret'}),
                makeValue({id: 'v_tags', field_id: 'f_tags', value: ['opt_a', 'opt_b', 'opt_c']}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['SECRET', 'ALPHA + 2 more']);
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });

        test('renders a multiselect as one chip', () => {
            const fields = [
                makeField({id: 'f_tags', name: 'tags', type: 'multiselect', attrs: {options: MULTI_OPTIONS, sort_order: 10}}),
            ];
            const values = [
                makeValue({id: 'v_tags', field_id: 'f_tags', value: ['opt_a', 'opt_b']}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getAllByTestId('select-property').map((chip) => chip.textContent)).toEqual(['ALPHA, BRAVO']);
            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });

        test('renders two chips and +1 for three set single-valued fields', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_b', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
                makeField({id: 'f_c', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
                makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_unclassified'}),
                makeValue({id: 'v_c', field_id: 'f_c', value: 'opt_secret'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.getByText('SECRET')).toBeInTheDocument();
            expect(screen.getByText('UNCLASSIFIED')).toBeInTheDocument();
            expect(screen.getByTestId('post-attributes-overflow')).toHaveTextContent('+1');
        });

        // The badge counts what the row could not show, not what the channel
        // defines. A field the rules exclude was never a chip, so it must not reach
        // the budget: counting it would tell the user there are attributes to see
        // when the excluded ones are unset or deliberately hidden.
        test('leaves fields that earn no chip out of the overflow count', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_hidden', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20, visibility: 'hidden'}}),
                makeField({id: 'f_b', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
                makeField({id: 'f_unset', name: 'delta', attrs: {options: OPTIONS, sort_order: 40, visibility: 'when_set'}}),
                makeField({id: 'f_c', name: 'echo', attrs: {options: OPTIONS, sort_order: 50}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),

                // Set, but its field is hidden.
                makeValue({id: 'v_hidden', field_id: 'f_hidden', value: 'opt_secret'}),
                makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_unclassified'}),

                // when_set with nothing in it — a cleared attribute, which is a real
                // row rather than a missing one.
                makeValue({id: 'v_unset', field_id: 'f_unset', value: ''}),
                makeValue({id: 'v_c', field_id: 'f_c', value: 'opt_secret'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            // Five fields, three of which earn a chip: alpha and charlie render, echo
            // overflows. The hidden and the cleared one are not +2 on top of that.
            expect(screen.getByTestId('post-attributes-chips').textContent).toBe('SECRETUNCLASSIFIED+1');
        });

        test('renders no overflow badge when everything fits', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_b', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
                makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_unclassified'}),
            ];

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
        });

        test('names the overflow badge', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_b', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
                makeField({id: 'f_c', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
            ];
            const values = fields.map((f, i) => makeValue({id: `v_${i}`, field_id: f.id, value: 'opt_secret'}));

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            const badge = screen.getByTestId('post-attributes-overflow');

            expect(badge).not.toHaveAttribute('aria-hidden');

            // `role='img'` is what makes the label conforming: a bare span is `generic`,
            // which ARIA prohibits naming.
            expect(badge).toHaveAttribute('role', 'img');
            expect(badge).toHaveAccessibleName('1 more attribute');

            // The label replaces the visible text for assistive technology; it does not
            // change what is drawn.
            expect(badge).toHaveTextContent('+1');
        });

        // The count in the label has to track the badge, not the field total: four
        // fields, two chips drawn, two hidden.
        test('pluralises the label and counts hidden chips, not fields', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_b', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
                makeField({id: 'f_c', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
                makeField({id: 'f_d', name: 'delta', attrs: {options: OPTIONS, sort_order: 40}}),
            ];
            const values = fields.map((f, i) => makeValue({id: `v_${i}`, field_id: f.id, value: 'opt_secret'}));

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            const badge = screen.getByTestId('post-attributes-overflow');

            expect(badge).toHaveAccessibleName('2 more attributes');
            expect(badge).toHaveTextContent('+2');
        });
    });

    test('renders a value whose field is unknown as nothing, without throwing', () => {
        renderWithContext(
            <PostAttributesChips
                post={post}
                channel={channel}
            />,
            makeState([makeField()], [makeValue({field_id: 'deleted_field'})]),
        );

        expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
    });

    // The server sets this when it was asked for a post's values and could not read
    // them. Saying so is the whole point: a post whose marking failed to load must not
    // look like a post that has no marking.
    describe('when the values could not be loaded', () => {
        const unavailablePost = {
            id: POST_ID,
            metadata: {property_values_unavailable: true},
        } as Post;

        test('says so instead of rendering chips', () => {
            renderWithContext(
                <PostAttributesChips
                    post={unavailablePost}
                    channel={channel}
                />,
                makeState([makeField()], [makeValue()]),
            );

            expect(screen.getByTestId('post-attributes-unavailable')).toBeInTheDocument();
            expect(screen.getByText('Attributes unavailable')).toBeInTheDocument();

            // The label takes the chips' line, without the margins of a row of its own.
            expect(screen.getByTestId('post-attributes-chips-unavailable')).toHaveClass('PostAttributesChips--fit');
            expect(screen.queryByText('SECRET')).not.toBeInTheDocument();
        });

        // Values left over from an earlier successful fetch are exactly what must not
        // show: they are the stale reading the marker exists to warn about.
        test('says so even with values still in the store', () => {
            renderWithContext(
                <PostAttributesChips
                    post={unavailablePost}
                    channel={channel}
                />,
                makeState([makeField()], [makeValue()]),
            );

            expect(screen.queryByTestId('post-attributes-chips')).not.toBeInTheDocument();
        });

        // The server only marks a post unavailable for a channel that has fields
        // so an empty field list here means this client has not loaded them or failed
        // to — not that the channel has no attributes. The marker is the more reliable
        // of the two.
        test('says so even before this client has loaded the fields', () => {
            renderWithContext(
                <PostAttributesChips
                    post={unavailablePost}
                    channel={channel}
                />,
                makeState([], []),
            );

            expect(screen.getByTestId('post-attributes-unavailable')).toBeInTheDocument();
        });

        test('stays quiet on a post that was hydrated successfully', () => {
            renderWithContext(
                <PostAttributesChips
                    post={{id: POST_ID, metadata: {property_values_unavailable: false}} as Post}
                    channel={channel}
                />,
                makeState([makeField()], [makeValue()]),
            );

            expect(screen.queryByTestId('post-attributes-unavailable')).not.toBeInTheDocument();
            expect(screen.getByText('SECRET')).toBeInTheDocument();
        });
    });

    describe('the hover trigger', () => {
        // The open delay is 300ms, so nothing here happens without controlling time.
        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            act(() => {
                jest.runOnlyPendingTimers();
            });
            jest.useRealTimers();
        });

        // Three attributes, so the row hides one behind its badge: the card is
        // only there when the row has something to add to what it shows.
        function renderRow(postOverride: Post = post) {
            renderWithContext(
                <PostAttributesChips
                    post={postOverride}
                    channel={channel}
                />,
                makeState(THREE_FIELDS, THREE_VALUES),
            );
        }

        function rest() {
            act(() => {
                jest.advanceTimersByTime(300);
            });
        }

        test('opens the card once the pointer has rested on the row', () => {
            renderRow();

            expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();

            fireEvent.mouseEnter(screen.getByTestId('post-attributes-chips'));

            // Still shut: the delay is what keeps the card from flashing as the
            // pointer crosses the message list on its way somewhere else.
            expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();

            rest();

            expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();
        });

        test('closes the card when the pointer leaves the row', () => {
            renderRow();

            const row = screen.getByTestId('post-attributes-chips');

            fireEvent.mouseEnter(row);
            rest();
            expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();

            fireEvent.mouseLeave(row);

            expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
        });

        test('gives the unavailable row no card at all', () => {
            renderRow({id: POST_ID, metadata: {property_values_unavailable: true}} as Post);

            const row = screen.getByTestId('post-attributes-chips-unavailable');

            fireEvent.mouseEnter(row);
            fireEvent.mouseMove(row);
            rest();

            expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
        });
    });

    describe('the hover card', () => {
        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            act(() => {
                jest.runOnlyPendingTimers();
            });
            jest.useRealTimers();
        });

        function open(fields: PropertyField[], values: Array<PropertyValue<unknown>>) {
            const rendered = renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(fields, values),
            );

            fireEvent.mouseEnter(screen.getByTestId('post-attributes-chips'));
            act(() => {
                jest.advanceTimersByTime(300);
            });

            return rendered;
        }

        function cardRows() {
            return screen.getAllByRole('listitem').map((row) => row.textContent);
        }

        function chipLabels() {
            return screen.queryAllByTestId('select-property').map((chip) => chip.textContent);
        }

        function overflowCount() {
            const badge = screen.queryByTestId('post-attributes-overflow');
            return badge ? Number(badge.textContent!.replace('+', '')) : 0;
        }

        const MANY_OPTIONS = [
            {id: 'opt_a', name: 'ALPHA', color: 'blue'},
            {id: 'opt_b', name: 'BRAVO', color: 'purple'},
            {id: 'opt_c', name: 'CHARLIE', color: 'pink'},
        ];

        const FOUR_FIELDS = [
            makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
            makeField({id: 'f_b', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
            makeField({id: 'f_c', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
            makeField({id: 'f_d', name: 'delta', attrs: {options: OPTIONS, sort_order: 40}}),
        ];
        const FOUR_VALUES = [
            makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
            makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_unclassified'}),
            makeValue({id: 'v_c', field_id: 'f_c', value: 'opt_secret'}),
            makeValue({id: 'v_d', field_id: 'f_d', value: 'opt_unclassified'}),
        ];

        test('lists every attribute, including the ones the row could not fit', () => {
            open(FOUR_FIELDS, FOUR_VALUES);

            expect(chipLabels()).toEqual(['SECRET', 'UNCLASSIFIED']);
            expect(screen.getByTestId('post-attributes-overflow')).toHaveTextContent('+2');

            expect(cardRows()).toEqual([
                'alphaSECRET',
                'bravoUNCLASSIFIED',
                'charlieSECRET',
                'deltaUNCLASSIFIED',
            ]);
        });

        // Catches any future divergence between the row's filter and the card's.
        // Holds for single-valued fields, where one attribute is worth one chip.
        test.each([
            ['four attributes, two of them hidden behind the badge', FOUR_FIELDS, FOUR_VALUES, 4],
            ['three attributes', FOUR_FIELDS.slice(0, 3), FOUR_VALUES.slice(0, 3), 3],
        ])('lists as many rows as the row shows chips plus its overflow, for %s', (_name, fields, values, expected) => {
            open(fields, values);

            expect(cardRows()).toHaveLength(expected);
            expect(chipLabels().length + overflowCount()).toBe(expected);
        });

        // A multiselect is one row and one chip, however many values it holds. The
        // card only exists while the row hides something, so two more attributes
        // follow the multiselect and one of them is the hidden one.
        test('counts a multiselect as one row and one chip', () => {
            const fields = [
                makeField({id: 'f_tags', name: 'tags', type: 'multiselect', attrs: {options: MANY_OPTIONS, sort_order: 5}}),
                ...FOUR_FIELDS.slice(0, 2),
            ];
            const values = [
                makeValue({id: 'v_tags', field_id: 'f_tags', value: ['opt_a', 'opt_b', 'opt_c']}),
                ...FOUR_VALUES.slice(0, 2),
            ];

            open(fields, values);

            expect(cardRows()).toEqual(['tagsALPHA, BRAVO, and CHARLIE', 'alphaSECRET', 'bravoUNCLASSIFIED']);
            expect(chipLabels()).toEqual(['ALPHA + 2 more', 'SECRET']);
            expect(overflowCount()).toBe(1);
        });

        // Three attributes are set and a fourth holds a deleted option: the badge
        // counts the third only, so the stale one is not in it, and not in the card.
        test('leaves out a value whose option no longer exists, exactly as the badge does', () => {
            const fields = [
                makeField({id: 'f_a', name: 'alpha', attrs: {options: OPTIONS, sort_order: 10}}),
                makeField({id: 'f_stale', name: 'bravo', attrs: {options: OPTIONS, sort_order: 20}}),
                makeField({id: 'f_b', name: 'charlie', attrs: {options: OPTIONS, sort_order: 30}}),
                makeField({id: 'f_c', name: 'delta', attrs: {options: OPTIONS, sort_order: 40}}),
            ];
            const values = [
                makeValue({id: 'v_a', field_id: 'f_a', value: 'opt_secret'}),
                makeValue({id: 'v_stale', field_id: 'f_stale', value: 'opt_deleted'}),
                makeValue({id: 'v_b', field_id: 'f_b', value: 'opt_secret'}),
                makeValue({id: 'v_c', field_id: 'f_c', value: 'opt_unclassified'}),
            ];

            open(fields, values);

            expect(cardRows()).toEqual(['alphaSECRET', 'charlieSECRET', 'deltaUNCLASSIFIED']);
            expect(overflowCount()).toBe(1);
        });

        // A keyboard user reaches its Edit button, so it is a dialog the row opens,
        // named by its heading, rather than a preview hidden from assistive technology.
        test('is a dialog named by its heading', () => {
            open(FOUR_FIELDS, FOUR_VALUES);

            const card = screen.getByTestId('post-attributes-card');

            expect(screen.getByRole('dialog', {name: 'Attributes'})).toBe(card);
            expect(card).not.toHaveAttribute('aria-label');
            expect(card).not.toHaveAttribute('aria-hidden');
        });

        // Portalled so it escapes the post's stacking and overflow contexts.
        test('mounts outside the chip row', () => {
            open(FOUR_FIELDS, FOUR_VALUES);

            const card = screen.getByTestId('post-attributes-card');

            expect(screen.getByTestId('post-attributes-chips')).not.toContainElement(card);
            expect(document.getElementById(RootHtmlPortalId)).toContainElement(card);
        });
    });

    describe('the one-line fit', () => {
        const FIVE_FIELDS = ['a', 'b', 'c', 'd', 'e'].map((id, index) => makeField({id: `f_${id}`, name: `field_${id}`, attrs: {options: OPTIONS, sort_order: (index + 1) * 10}}));
        const FIVE_VALUES = FIVE_FIELDS.map((field, index) => makeValue({id: `v_${index}`, field_id: field.id, value: 'opt_secret'}));

        function renderFive() {
            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(FIVE_FIELDS, FIVE_VALUES),
            );
        }

        function chipCount() {
            return screen.queryAllByTestId('select-property').length;
        }

        function badge() {
            return screen.queryByTestId('post-attributes-overflow');
        }

        test('shows three chips and +2 for five attributes on a line with room to spare', () => {
            layout.frame = 1000;
            renderFive();

            expect(chipCount()).toBe(3);
            expect(badge()).toHaveTextContent('+2');
        });

        test('shows fewer chips when the line has less room, keeping room for the badge', () => {
            // 60 + 60 + 30: two chips and the badge, exactly.
            layout.frame = 150;
            renderFive();

            expect(chipCount()).toBe(2);
            expect(badge()).toHaveTextContent('+3');
        });

        test('shows one chip and +N when the line holds the badge and little else', () => {
            // The chip is 60 and the badge 30, so 70 holds neither pair whole; the
            // 40px left beside the badge is the least a chip is shown in.
            layout.frame = 70;
            renderFive();

            expect(chipCount()).toBe(1);
            expect(badge()).toHaveTextContent('+4');
        });

        // Something outside the chips, such as a custom status widening the name
        // before them, takes room from the line without rendering the chips again.
        test('fits the chips to a narrower line before the browser paints it', () => {
            layout.frame = 150;
            renderFive();
            expect(chipCount()).toBe(2);

            layout.frame = 100;
            resizeBeforePaint();

            expect(chipCount()).toBe(1);
            expect(badge()).toHaveTextContent('+4');
        });

        test('shows only +N when the line is narrower than the badge plus a minimum chip', () => {
            layout.frame = 50;
            renderFive();

            expect(chipCount()).toBe(0);
            expect(badge()).toHaveTextContent('+5');
        });

        test('shows a single chip even when it is wider than the line', () => {
            layout.frame = 20;
            layout.chip = () => 200;

            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState([makeField()], [makeValue()]),
            );

            expect(chipCount()).toBe(1);
            expect(badge()).not.toBeInTheDocument();
        });

        test('shows the most the cap allows, with no layout to measure against', () => {
            layout.frame = 0;
            renderFive();

            expect(chipCount()).toBe(3);
            expect(badge()).toHaveTextContent('+2');
        });

        // In compact display the header is floated, so it and the frame are only as
        // wide as the chips in them: the frame says nothing about the room.
        describe('in a post header', () => {
            function renderFiveInHeader(headerStyle?: React.CSSProperties) {
                renderWithContext(
                    <div data-testid='header-column'>
                        <div
                            className='post__header'
                            style={headerStyle}
                        >
                            <PostAttributesChips
                                post={post}
                                channel={channel}
                            />
                        </div>
                    </div>,
                    makeState(FIVE_FIELDS, FIVE_VALUES),
                );
            }

            describe('that is floated', () => {
                test('has the room from the frame to the end of the column that holds the header', () => {
                    // The frame is 60px wide, the room after it 900px.
                    layout.frame = 60;
                    layout.frameLeft = 100;
                    layout.headerRight = 160;
                    layout.columnRight = 1000;
                    renderFiveInHeader({float: 'left'});

                    expect(chipCount()).toBe(3);
                    expect(badge()).toHaveTextContent('+2');
                });

                test('measures again when the column changes width', () => {
                    layout.frame = 60;
                    layout.frameLeft = 100;
                    layout.headerRight = 160;
                    layout.columnRight = 1000;
                    renderFiveInHeader({float: 'left'});
                    expect(chipCount()).toBe(3);

                    // 180px of room: two chips and the badge.
                    layout.columnRight = 280;
                    resize();
                    expect(chipCount()).toBe(2);
                    expect(badge()).toHaveTextContent('+3');
                });
            });

            test('has the room from the frame to the end of the header when the header is not floated', () => {
                // The frame is 60px wide, the room after it 900px up to the header's end;
                // the column goes on past the header and does not count.
                layout.frame = 60;
                layout.frameLeft = 100;
                layout.headerRight = 1000;
                layout.columnRight = 5000;
                renderFiveInHeader();

                expect(chipCount()).toBe(3);
                expect(badge()).toHaveTextContent('+2');

                // 180px of room: two chips and the badge.
                layout.headerRight = 280;
                resize();
                expect(chipCount()).toBe(2);
                expect(badge()).toHaveTextContent('+3');
            });

            // In search results the frame reaches into the header's right padding,
            // which only keeps the name's line clear of the post menu.
            test('has the room to the frame\'s own end when it reaches past the header\'s content', () => {
                // The header's content ends 120px after the frame's left edge, the
                // frame 300px after it.
                layout.frame = 300;
                layout.frameLeft = 100;
                layout.headerRight = 220;
                layout.columnRight = 5000;
                renderFiveInHeader();

                expect(chipCount()).toBe(3);
                expect(badge()).toHaveTextContent('+2');
            });

            test('has only the frame\'s width outside a header', () => {
                layout.frame = 60;
                layout.frameLeft = 100;
                layout.columnRight = 1000;
                renderFive();

                expect(chipCount()).toBe(0);
                expect(badge()).toHaveTextContent('+5');
            });
        });

        test('measures again when the width of the line changes', () => {
            layout.frame = 150;
            renderFive();
            expect(chipCount()).toBe(2);

            layout.frame = 1000;
            resize();
            expect(chipCount()).toBe(3);
            expect(badge()).toHaveTextContent('+2');

            layout.frame = 70;
            resize();
            expect(chipCount()).toBe(1);
            expect(badge()).toHaveTextContent('+4');

            layout.frame = 50;
            resize();
            expect(chipCount()).toBe(0);
            expect(badge()).toHaveTextContent('+5');
        });

        test('drops the badge when the line grows to hold every chip', () => {
            layout.frame = 150;
            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(THREE_FIELDS, THREE_VALUES),
            );
            expect(chipCount()).toBe(2);
            expect(badge()).toHaveTextContent('+1');

            // 3 x 60 and no badge.
            layout.frame = 180;
            resize();

            expect(chipCount()).toBe(3);
            expect(badge()).not.toBeInTheDocument();
        });

        // A name that loads after the chips were measured makes its chip wider than
        // the width the fit used.
        test('measures again when a chip on the line has grown', () => {
            // Three chips and the badge: 3 x 60 + 30.
            layout.frame = 210;
            renderFive();
            expect(chipCount()).toBe(3);

            // Once the first chip is 100px the three no longer fit with the badge.
            layout.chip = (element) => (element.parentElement?.firstElementChild === element ? 100 : 60);
            resize();

            expect(chipCount()).toBe(2);
            expect(badge()).toHaveTextContent('+3');
        });

        test('never wraps: the row is the no-wrap row, and its chips are siblings in it', () => {
            layout.frame = 1000;
            renderFive();

            const row = screen.getByTestId('post-attributes-chips');

            expect(row).toHaveClass('PostAttributesChips--fit');
            expect(row).not.toHaveClass('PostAttributesChips--measuring');
            expect(row.children).toHaveLength(4);
        });

        test('draws each chip and test id once, with no second copy of the chips to measure', () => {
            layout.frame = 150;
            renderFive();

            expect(screen.getAllByText('SECRET')).toHaveLength(2);
            expect(screen.getAllByTestId('post-attributes-overflow')).toHaveLength(1);
        });

        test('keeps the badge a compact small chip, as before', () => {
            layout.frame = 150;
            renderFive();

            expect(badge()!.className).toMatch(/chip--size-small/);
            expect(badge()!.className).toMatch(/chip--compact/);
        });
    });

    describe('the card and the tooltips', () => {
        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            act(() => {
                jest.runOnlyPendingTimers();
            });
            jest.useRealTimers();
        });

        function renderThree() {
            renderWithContext(
                <PostAttributesChips
                    post={post}
                    channel={channel}
                />,
                makeState(THREE_FIELDS, THREE_VALUES),
            );
        }

        // A line that holds all three chips: nothing is hidden.
        function renderThreeThatFit() {
            layout.frame = 1000;
            renderThree();
        }

        // user-event waits on timers between actions; with fake timers it has to be
        // told how to advance them.
        function user() {
            return userEvent.setup({advanceTimers: jest.advanceTimersByTime});
        }

        function rest(ms = 1000) {
            act(() => {
                jest.advanceTimersByTime(ms);
            });
        }

        describe('with chips hidden behind +N', () => {
            test('opens the card when the pointer rests on the row', () => {
                renderThree();
                expect(screen.getByTestId('post-attributes-overflow')).toHaveTextContent('+1');

                fireEvent.mouseEnter(screen.getByTestId('post-attributes-chips'));
                rest();

                expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();
            });

            test('opens the card when the row takes keyboard focus, and Escape closes it', async () => {
                renderThree();

                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();

                await user().tab();

                expect(screen.getByTestId('post-attributes-chips')).toHaveFocus();
                expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();

                await user().keyboard('{Escape}');

                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
            });

            test('puts focus back on the row when Escape closes the card from its Edit button', async () => {
                renderThree();

                await user().tab();
                expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();

                await user().tab();
                expect(screen.getByRole('button', {name: 'Edit'})).toHaveFocus();

                await user().keyboard('{Escape}');

                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
                expect(screen.getByTestId('post-attributes-chips')).toHaveFocus();
            });

            test('makes the row a tab stop', () => {
                renderThree();

                expect(screen.getByTestId('post-attributes-chips')).toHaveAttribute('tabindex', '0');
            });

            test('makes the row a button that says it opens the card, and whether it is open', () => {
                renderThree();

                const row = screen.getByRole('button', {name: 'Show all 3 attributes'});
                expect(row).toBe(screen.getByTestId('post-attributes-chips'));
                expect(row).toHaveAttribute('aria-haspopup', 'dialog');
                expect(row).toHaveAttribute('aria-expanded', 'false');

                fireEvent.mouseEnter(row);
                rest();

                expect(screen.getByRole('dialog')).toBe(screen.getByTestId('post-attributes-card'));
                expect(row).toHaveAttribute('aria-expanded', 'true');
                expect(row).toHaveAttribute('aria-controls', screen.getByRole('dialog').id);
            });

            test('opens the card again with Enter after Escape closed it', async () => {
                renderThree();

                await user().tab();
                await user().keyboard('{Escape}');
                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
                expect(screen.getByTestId('post-attributes-chips')).toHaveFocus();

                await user().keyboard('{Enter}');

                expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();
            });

            test('leaves the chips with no tooltip of their own, native or otherwise', () => {
                renderThree();

                for (const chip of screen.getAllByTestId('select-property')) {
                    expect(chip).not.toHaveAttribute('title');
                    fireEvent.mouseEnter(chip);
                }
                rest();

                // The card is the only floating surface, and the pointer has not rested
                // long enough on the row for it: nothing is a tooltip.
                expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
            });

            test('closes the card when the line grows until nothing is hidden', () => {
                renderThree();

                fireEvent.mouseEnter(screen.getByTestId('post-attributes-chips'));
                rest();
                expect(screen.getByTestId('post-attributes-card')).toBeInTheDocument();

                layout.frame = 1000;
                resize();

                expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
            });
        });

        describe('with nothing hidden', () => {
            test('has no badge, no tab stop and no card', () => {
                renderThreeThatFit();

                const row = screen.getByTestId('post-attributes-chips');

                expect(screen.getAllByTestId('select-property')).toHaveLength(3);
                expect(screen.queryByTestId('post-attributes-overflow')).not.toBeInTheDocument();
                expect(row).not.toHaveAttribute('tabindex');
                expect(row).not.toHaveAttribute('role');
                expect(row).not.toHaveAttribute('aria-label');
                expect(row).not.toHaveAttribute('aria-expanded');
                expect(row).not.toHaveAttribute('aria-haspopup');

                fireEvent.mouseEnter(row);
                fireEvent.mouseMove(row);
                rest();

                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
            });

            test('is not a tab stop, and focus opens nothing', async () => {
                renderThreeThatFit();

                await user().tab();

                expect(screen.getByTestId('post-attributes-chips')).not.toHaveFocus();
                expect(screen.queryByTestId('post-attributes-card')).not.toBeInTheDocument();
            });

            test('gives each chip a tooltip naming its attribute, and no native title', async () => {
                renderThreeThatFit();

                const [first, second] = screen.getAllByTestId('select-property');
                expect(first).not.toHaveAttribute('title');

                await user().hover(first);
                rest();

                expect(screen.getByRole('tooltip')).toHaveTextContent('alpha: SECRET');

                await user().unhover(first);
                await user().hover(second);
                rest();

                expect(screen.getByText('bravo: UNCLASSIFIED')).toBeInTheDocument();
            });

            test('names the attribute by its label, not its field name, when it has a display name', async () => {
                layout.frame = 1000;
                const field = makeField({name: 'caveat', attrs: {display_name: 'Handling caveat', options: [{id: 'opt_noforn', name: 'NOFORN'}]}});

                renderWithContext(
                    <PostAttributesChips
                        post={post}
                        channel={channel}
                    />,
                    makeState([field], [makeValue({value: 'opt_noforn'})]),
                );

                await user().hover(screen.getByTestId('select-property'));
                rest();

                // The whole text, so the field name alone ("caveat: NOFORN") does not pass.
                expect(screen.getByRole('tooltip')).toHaveTextContent(/^Handling caveat: NOFORN$/);
            });

            test('lists everyone in a people chip\'s tooltip', async () => {
                layout.frame = 1000;
                const fields = [makeField({id: 'f_rev', name: 'reviewers', type: 'multiuser' as FieldType, attrs: {}})];
                const values = [makeValue({id: 'v_rev', field_id: 'f_rev', value: [alice.id, bob.id]})];

                renderWithContext(
                    <PostAttributesChips
                        post={post}
                        channel={channel}
                    />,
                    makeState(fields, values),
                );

                const chip = screen.getByTestId('multiuser-property');
                expect(chip).not.toHaveAttribute('title');

                await user().hover(chip);
                rest();

                expect(screen.getByRole('tooltip')).toHaveTextContent('reviewers: alice and bob');
            });

            test('names the person in a single-person chip\'s tooltip', async () => {
                layout.frame = 1000;
                const fields = [makeField({id: 'f_owner', name: 'owner', type: 'user' as FieldType, attrs: {}})];
                const values = [makeValue({id: 'v_owner', field_id: 'f_owner', value: alice.id})];

                renderWithContext(
                    <PostAttributesChips
                        post={post}
                        channel={channel}
                    />,
                    makeState(fields, values),
                );

                await user().hover(screen.getByTestId('user-property'));
                rest();

                expect(screen.getByRole('tooltip')).toHaveTextContent('owner: alice');
            });

            test('gives a text chip a tooltip with the whole text', async () => {
                layout.frame = 1000;
                const long = 'a long value that the chip cuts short with an ellipsis';
                const fields = [makeField({id: 'f_note', name: 'note', type: 'text', attrs: {}})];
                const values = [makeValue({id: 'v_note', field_id: 'f_note', value: long})];

                renderWithContext(
                    <PostAttributesChips
                        post={post}
                        channel={channel}
                    />,
                    makeState(fields, values),
                );

                const chip = screen.getByTestId('text-property');
                expect(chip).not.toHaveAttribute('title');

                await user().hover(chip);
                rest();

                expect(screen.getByRole('tooltip')).toHaveTextContent(`note: ${long}`);
            });
        });
    });
});
