// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {FieldType, PropertyField, PropertyValue} from '@mattermost/types/properties';
import type {DeepPartial} from '@mattermost/types/utilities';

import {getMissingProfilesByIds} from 'mattermost-redux/actions/users';

import {act, fireEvent, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import PostAttributeChip from './post_attribute_chip';
import type {ChipTooltip} from './post_attribute_chip';

jest.mock('mattermost-redux/actions/users', () => ({
    ...jest.requireActual('mattermost-redux/actions/users'),
    getMissingProfilesByIds: jest.fn(() => ({type: 'MOCK_GET_MISSING_PROFILES'})),
}));

const CHANNEL_ID = 'channel_id';
const TEAM_ID = 'team_id';
const LINKED_POST_ID = 'linked_post';

const OPTIONS = [
    {id: 'opt_secret', name: 'SECRET', color: '#f00'},
    {id: 'opt_open', name: 'OPEN', color: '#0f0'},
    {id: 'opt_draft', name: 'DRAFT', color: '#00f'},
];

function makeField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'field_1',
        group_id: 'group_id',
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

function makeValue(value: unknown): PropertyValue<unknown> {
    return {
        id: 'value_1',
        target_id: 'post_id',
        target_type: 'post',
        group_id: 'group_id',
        field_id: 'field_1',
        value,
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: 'user_1',
        updated_by: 'user_1',
    };
}

function textField(subType?: string): PropertyField {
    return makeField({type: 'text' as FieldType, attrs: subType ? {subType} : {}});
}

const alice = TestHelper.getUserMock({id: 'user_alice', username: 'alice', last_picture_update: 7});
const bob = TestHelper.getUserMock({id: 'user_bob', username: 'bob', last_picture_update: 8});
const carol = TestHelper.getUserMock({id: 'user_carol', username: 'carol', last_picture_update: 9});

const state: DeepPartial<GlobalState> = {
    entities: {
        channels: {
            channels: {
                [CHANNEL_ID]: {id: CHANNEL_ID, team_id: TEAM_ID, type: 'O' as const, display_name: 'Town Square', name: 'town-square'},
            },
        },
        teams: {
            teams: {
                [TEAM_ID]: {id: TEAM_ID, display_name: 'Local Team', name: 'local-team', last_team_icon_update: 0},
            },
        },
        posts: {
            posts: {
                [LINKED_POST_ID]: {id: LINKED_POST_ID, channel_id: CHANNEL_ID, message: 'linked'},
            },
        },
        general: {config: {}, license: {}},
        preferences: {myPreferences: {}},
        users: {
            profiles: {[alice.id]: alice, [bob.id]: bob, [carol.id]: carol},
        },
    },
};

function renderChip(field: PropertyField, value: unknown, interactive = true) {
    return renderWithContext(
        <PostAttributeChip
            field={field}
            value={makeValue(value)}
            interactive={interactive}
        />,
        state,
    );
}

describe('PostAttributeChip', () => {
    test('renders an option as a neutral chip, with no colour of its own', () => {
        renderChip(makeField(), 'opt_secret');

        const chip = screen.getByTestId('select-property');
        expect(chip).toHaveTextContent('SECRET');
        expect(chip).toHaveClass('PostAttributeChip');
        expect(chip.style.backgroundColor).toBe('');
        expect(chip.style.color).toBe('');
    });

    test('renders a multiselect with two options as one chip with them joined, and the same text as its title', () => {
        renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_open']);

        const chips = screen.getAllByTestId('select-property');
        expect(chips).toHaveLength(1);
        expect(chips[0]).toHaveTextContent(/^SECRET, OPEN$/);
        expect(chips[0]).toHaveAttribute('title', 'SECRET, OPEN');
        expect(chips[0]).toHaveClass('PostAttributeChip--capped');
        expect(chips[0].querySelector('.PostAttributeChip__usersMore')).toBeNull();
    });

    test('a multiselect with three options is one chip reading "first + 2 more", with every option in its title', () => {
        renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_open', 'opt_draft']);

        const chips = screen.getAllByTestId('select-property');
        expect(chips).toHaveLength(1);
        expect(chips[0]).toHaveTextContent('SECRET + 2 more');
        expect(chips[0]).toHaveAttribute('title', 'SECRET, OPEN, DRAFT');
        expect(chips[0]).toHaveClass('PostAttributeChip--capped');
        expect(chips[0]).not.toHaveClass('PostAttributeChip--users');
    });

    test('a multiselect with four options counts the other three', () => {
        const options = [...OPTIONS, {id: 'opt_final', name: 'FINAL', color: '#000'}];
        renderChip(makeField({type: 'multiselect', attrs: {options}}), ['opt_secret', 'opt_open', 'opt_draft', 'opt_final']);

        expect(screen.getByTestId('select-property')).toHaveTextContent('SECRET + 3 more');
    });

    test('a multiselect chip keeps the first option and the "+ N more" in their own elements, so only the option is cut short', () => {
        renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_open', 'opt_draft']);

        const chip = screen.getByTestId('select-property');
        const name = chip.querySelector('.PostAttributeChip__userName');
        const more = chip.querySelector('.PostAttributeChip__usersMore');
        expect(name).toHaveTextContent(/^SECRET$/);
        expect(more).toHaveTextContent(/^\+ 2 more$/);
        expect(name).not.toContainElement(more as HTMLElement);
    });

    test('a multiselect entry naming a deleted option is left out of the joined chip', () => {
        renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_gone', 'opt_open']);

        expect(screen.getByTestId('select-property')).toHaveTextContent(/^SECRET, OPEN$/);
    });

    test('a deleted option is left out of the count too', () => {
        renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_gone', 'opt_open', 'opt_draft']);

        const chip = screen.getByTestId('select-property');
        expect(chip).toHaveTextContent('SECRET + 2 more');
        expect(chip).toHaveAttribute('title', 'SECRET, OPEN, DRAFT');
    });

    test('a multiselect whose options are all deleted renders nothing', () => {
        const {container} = renderChip(makeField({type: 'multiselect'}), ['opt_gone']);

        expect(container).toBeEmptyDOMElement();
    });

    test('options are joined as a unit list: no "and"', () => {
        renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_open']);

        expect(screen.getByTestId('select-property')).not.toHaveTextContent(/\band\b/);
    });

    test('a select and a rank are one chip with their one label', () => {
        renderChip(makeField({type: 'rank'}), 'opt_open');

        expect(screen.getAllByTestId('select-property')).toHaveLength(1);
        expect(screen.getByTestId('select-property')).toHaveTextContent(/^OPEN$/);
    });

    // A post attribute keeps its options on the field, so one with none left had
    // every option deleted. The server sends an empty list when they go and no list
    // at all on later reads; either way the stored id must not show as raw text.
    test.each([
        ['an empty options list', {options: []}],
        ['no options list', {}],
    ])('renders nothing for a field with %s', (_, attrs) => {
        const {container} = renderChip(makeField({attrs}), 'opt_secret');

        expect(container).toBeEmptyDOMElement();
        expect(screen.queryByText('opt_secret')).not.toBeInTheDocument();
    });

    test('renders a user with the avatar and the profile name', () => {
        renderChip(makeField({type: 'user'}), alice.id);

        const chip = screen.getByTestId('user-property');
        expect(chip.querySelector('img')).toHaveAttribute('src', expect.stringContaining(`/users/${alice.id}/image?_=7`));
        expect(chip).toHaveTextContent('alice');
    });

    test('renders an unknown user id without an avatar and without throwing', () => {
        renderChip(makeField({type: 'user'}), 'user_unknown');

        const chip = screen.getByTestId('user-property');
        expect(chip.querySelector('img')).toBeNull();
    });

    test('a multiuser with one id renders the user chip, with the profile popover button when interactive', () => {
        renderChip(makeField({type: 'multiuser'}), [alice.id]);

        const chip = screen.getByTestId('user-property');
        expect(chip).toHaveTextContent('alice');
        expect(screen.queryByTestId('multiuser-property')).not.toBeInTheDocument();
        expect(chip.querySelector('button')).not.toBeNull();
    });

    test('a multiuser with three ids is one chip: first name, a count, two avatars and every name in its title', () => {
        renderChip(makeField({type: 'multiuser'}), [alice.id, bob.id, carol.id]);

        const chip = screen.getByTestId('multiuser-property');
        expect(screen.getAllByTestId('multiuser-property')).toHaveLength(1);
        expect(chip).toHaveTextContent('alice + 2 more');
        expect(chip.querySelectorAll('.PostAttributeChip__avatars img')).toHaveLength(2);
        expect(chip).toHaveAttribute('title', 'alice, bob, and carol');
        expect(chip).toHaveClass('PostAttributeChip--capped', 'PostAttributeChip--users');
    });

    test('a multiuser chip keeps the first name and the "+ N more" in their own elements, so only the name is cut short', () => {
        renderChip(makeField({type: 'multiuser'}), [alice.id, bob.id, carol.id]);

        const chip = screen.getByTestId('multiuser-property');
        const name = chip.querySelector('.PostAttributeChip__userName');
        const more = chip.querySelector('.PostAttributeChip__usersMore');
        expect(name).toHaveTextContent(/^alice$/);
        expect(more).toHaveTextContent(/^\+ 2 more$/);
        expect(name).not.toContainElement(more as HTMLElement);
        expect(chip.querySelector('.PostAttributeChip__usersLabel')).toContainElement(name as HTMLElement);
        expect(chip.querySelector('.PostAttributeChip__usersLabel')).toContainElement(more as HTMLElement);
    });

    test('a multiuser with two ids reads "first + 1 more"', () => {
        renderChip(makeField({type: 'multiuser'}), [alice.id, bob.id]);

        expect(screen.getByTestId('multiuser-property')).toHaveTextContent('alice + 1 more');
    });

    test('a multiuser whose first profile is not loaded reads "Someone + 1 more" and requests the missing profiles', () => {
        (getMissingProfilesByIds as jest.Mock).mockClear();
        renderChip(makeField({type: 'multiuser'}), ['user_unknown', bob.id]);

        expect(screen.getByTestId('multiuser-property')).toHaveTextContent('Someone + 1 more');
        expect(getMissingProfilesByIds).toHaveBeenCalledWith(['user_unknown']);
    });

    test('a duplicated id still counts as a stored entry', () => {
        renderChip(makeField({type: 'multiuser'}), [alice.id, alice.id]);

        expect(screen.getByTestId('multiuser-property')).toHaveTextContent('alice + 1 more');
    });

    test('a non-interactive multi-user chip holds no button, and a single one holds none either', () => {
        const {unmount} = renderChip(makeField({type: 'multiuser'}), [alice.id, bob.id], false);
        expect(screen.getByTestId('multiuser-property').querySelector('button')).toBeNull();
        unmount();

        renderChip(makeField({type: 'multiuser'}), [alice.id], false);
        expect(screen.getByTestId('user-property').querySelector('button')).toBeNull();
    });

    test('renders a long text value as one chip with the whole text, capped by width rather than cut', () => {
        const long = 'a long value that is well past what one chip can show in the thread sidebar';
        renderChip(textField(), long);

        const chip = screen.getByTestId('text-property');
        expect(chip).toHaveTextContent(long);
        expect(chip).toHaveAttribute('title', long);
        expect(chip).toHaveClass('PostAttributeChip--capped');
    });

    test('renders a channel value with its name and the channel icon', () => {
        renderChip(textField('channel'), CHANNEL_ID);

        const chip = screen.getByTestId('channel-property');
        expect(chip).toHaveTextContent('Town Square');
        expect(chip.querySelector('svg')).not.toBeNull();
    });

    test('renders a channel the store does not know as deleted, as before', () => {
        renderChip(textField('channel'), 'channel_gone');

        expect(screen.getByTestId('channel-property')).toHaveTextContent('Deleted channel ID: channel_gone');
    });

    test('renders a team value with its name, and no avatar when the team has no image', () => {
        renderChip(textField('team'), TEAM_ID);

        const chip = screen.getByTestId('team-property');
        expect(chip).toHaveTextContent('Local Team');
        expect(chip.querySelector('img')).toBeNull();
    });

    test('renders a linked post as a short chip naming its channel, not a message preview', () => {
        renderChip(textField('post'), LINKED_POST_ID);

        const chip = screen.getByTestId('post-preview-property');
        expect(chip).toHaveTextContent('Message in ~Town Square');
        expect(chip).not.toHaveTextContent('linked');
    });

    test('renders a linked post the store does not know as "Message"', () => {
        renderChip(textField('post'), 'post_gone');

        expect(screen.getByTestId('post-preview-property')).toHaveTextContent('Message');
    });

    test('Enter and Space on a chip remove nothing: the chip takes no onRemove', () => {
        renderChip(makeField(), 'opt_secret');

        const chip = screen.getByTestId('select-property');
        expect(chip).not.toHaveAttribute('role', 'button');
        expect(chip).not.toHaveAttribute('tabindex');
        expect(chip.querySelector('[data-chip-remove]')).toBeNull();

        fireEvent.keyDown(chip, {key: 'Enter'});
        fireEvent.keyDown(chip, {key: ' '});

        expect(screen.getByTestId('select-property')).toBeInTheDocument();
    });
});

describe('PostAttributeChip option colours', () => {
    const COLORED_OPTIONS = [
        {id: 'opt_red', name: 'RED', color: '#C8102E'},
        {id: 'opt_yellow', name: 'YELLOW', color: '#F7EA48'},
        {id: 'opt_plain', name: 'PLAIN'},
        {id: 'opt_odd', name: 'ODD', color: 'chartreuse'},
    ];

    const BG = '--post-attribute-chip-bg';
    const FG = '--post-attribute-chip-color';

    test('colours a select option from its hex colour, through a class and two variables', () => {
        renderChip(makeField({attrs: {options: COLORED_OPTIONS}}), 'opt_red');

        const chip = screen.getByTestId('select-property');
        expect(chip).toHaveClass('PostAttributeChip', 'PostAttributeChip--colored');
        expect(chip.style.getPropertyValue(BG)).toBe('#C8102E');
        expect(chip.style.getPropertyValue(FG)).toBe('#FFFFFF');
    });

    test.each([
        ['no colour', 'opt_plain'],
        ['a colour nothing recognises', 'opt_odd'],
    ])('keeps an option with %s neutral, with no class and no style', (_, optionId) => {
        renderChip(makeField({attrs: {options: COLORED_OPTIONS}}), optionId);

        const chip = screen.getByTestId('select-property');
        expect(chip).not.toHaveClass('PostAttributeChip--colored');
        expect(chip).not.toHaveAttribute('style');
    });

    test('colours a multiselect chip that shows one option', () => {
        renderChip(makeField({type: 'multiselect', attrs: {options: COLORED_OPTIONS}}), ['opt_yellow']);

        const chip = screen.getByTestId('select-property');
        expect(chip).toHaveClass('PostAttributeChip--colored');
        expect(chip.style.getPropertyValue(BG)).toBe('#F7EA48');
        expect(chip.style.getPropertyValue(FG)).toBe('#000000');
    });

    test.each([
        ['two', ['opt_red', 'opt_yellow']],
        ['three or more', ['opt_red', 'opt_yellow', 'opt_plain']],
    ])('keeps a multiselect chip joining %s coloured options neutral', (_, optionIds) => {
        renderChip(makeField({type: 'multiselect', attrs: {options: COLORED_OPTIONS}}), optionIds);

        const chip = screen.getByTestId('select-property');
        expect(chip).not.toHaveClass('PostAttributeChip--colored');
        expect(chip).not.toHaveAttribute('style');
    });

    test('colours a multiselect chip whose other entries name deleted options', () => {
        renderChip(makeField({type: 'multiselect', attrs: {options: COLORED_OPTIONS}}), ['opt_gone', 'opt_red']);

        const chip = screen.getByTestId('select-property');
        expect(chip).toHaveTextContent('RED');
        expect(chip.style.getPropertyValue(BG)).toBe('#C8102E');
    });

    test('colours a rank field like a select', () => {
        renderChip(makeField({type: 'rank' as FieldType, attrs: {options: COLORED_OPTIONS}}), 'opt_red');

        const chip = screen.getByTestId('select-property');
        expect(chip).toHaveClass('PostAttributeChip--colored');
        expect(chip.style.getPropertyValue(BG)).toBe('#C8102E');
    });

    test('draws neutral chips for a field whose options were omitted', () => {
        renderChip(makeField({type: 'multiselect', attrs: {options: COLORED_OPTIONS, options_omitted: true}}), ['opt_red']);

        const chip = screen.getByTestId('select-property');
        expect(chip).not.toHaveClass('PostAttributeChip--colored');
        expect(chip).not.toHaveAttribute('style');
    });

    describe('every chip is a compact small Compass chip', () => {
        const expectCompact = (chip: HTMLElement) => {
            expect(chip.className).toMatch(/chip--size-small/);
            expect(chip.className).toMatch(/chip--compact/);
        };

        test('an option chip', () => {
            renderChip(makeField(), 'opt_secret');
            expectCompact(screen.getByTestId('select-property'));
        });

        test('a multiselect chip', () => {
            renderChip(makeField({type: 'multiselect'}), ['opt_secret', 'opt_open']);
            expectCompact(screen.getByTestId('select-property'));
        });

        test('a user chip', () => {
            renderChip(makeField({type: 'user'}), alice.id);
            expectCompact(screen.getByTestId('user-property'));
        });

        test('a several-people chip', () => {
            renderChip(makeField({type: 'multiuser'}), [alice.id, bob.id, carol.id]);
            expectCompact(screen.getByTestId('multiuser-property'));
        });

        test('a text chip', () => {
            renderChip(textField(), 'some text');
            expectCompact(screen.getByTestId('text-property'));
        });
    });

    // What a chip offers on hover is chosen by the caller: the composer keeps the
    // native title, a post's chips show "{attribute}: {value}" when nothing is
    // hidden, and none at all when the hover card lists them.
    describe('tooltip', () => {
        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            act(() => {
                jest.runOnlyPendingTimers();
            });
            jest.useRealTimers();
        });

        const CASES: Array<[string, PropertyField, unknown, string, string]> = [
            ['an option', makeField({name: 'classification'}), 'opt_secret', 'select-property', 'Classification: SECRET'],
            ['a multiselect, with every option', makeField({name: 'classification', type: 'multiselect'}), ['opt_secret', 'opt_open', 'opt_draft'], 'select-property', 'Classification: SECRET, OPEN, DRAFT'],
            ['a person', makeField({name: 'owner', type: 'user'}), alice.id, 'user-property', 'owner: alice'],
            ['several people, naming everyone', makeField({name: 'reviewers', type: 'multiuser'}), [alice.id, bob.id, carol.id], 'multiuser-property', 'reviewers: alice, bob, and carol'],
            ['text', makeField({name: 'note', type: 'text' as FieldType, attrs: {}}), 'some text', 'text-property', 'note: some text'],
            ['a channel', makeField({name: 'where', type: 'text' as FieldType, attrs: {subType: 'channel'}}), CHANNEL_ID, 'channel-property', 'where: Town Square'],
            ['a team', makeField({name: 'unit', type: 'text' as FieldType, attrs: {subType: 'team'}}), TEAM_ID, 'team-property', 'unit: Local Team'],
        ];

        function renderWith(field: PropertyField, value: unknown, tooltip?: ChipTooltip) {
            return renderWithContext(
                <PostAttributeChip
                    field={field}
                    value={makeValue(value)}
                    tooltip={tooltip}
                />,
                state,
            );
        }

        test.each(CASES)('%s: the attribute mode shows "{attribute}: {value}" on hover and no native title', async (_name, field, value, testId, expected) => {
            renderWith(field, value, 'attribute');

            const chip = screen.getByTestId(testId);
            expect(chip).not.toHaveAttribute('title');

            await userEvent.setup({advanceTimers: jest.advanceTimersByTime}).hover(chip);
            act(() => {
                jest.advanceTimersByTime(1000);
            });

            expect(screen.getByRole('tooltip')).toHaveTextContent(expected);
        });

        test.each(CASES)('%s: the none mode has neither a title nor a tooltip', async (_name, field, value, testId) => {
            renderWith(field, value, 'none');

            const chip = screen.getByTestId(testId);
            expect(chip).not.toHaveAttribute('title');

            await userEvent.setup({advanceTimers: jest.advanceTimersByTime}).hover(chip);
            act(() => {
                jest.advanceTimersByTime(1000);
            });

            expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
        });

        test.each(CASES.filter(([, , , testId]) => testId !== 'user-property' && testId !== 'channel-property' && testId !== 'team-property'))('%s: by default the value is still the native title, as in the composer', async (_name, field, value, testId, expected) => {
            renderWith(field, value);

            const chip = screen.getByTestId(testId);
            expect(chip).toHaveAttribute('title', expected.slice(expected.indexOf(': ') + 2));

            await userEvent.setup({advanceTimers: jest.advanceTimersByTime}).hover(chip);
            act(() => {
                jest.advanceTimersByTime(1000);
            });

            expect(screen.queryByRole('tooltip')).not.toBeInTheDocument();
        });

        // A post's chips are measured with no tooltip and then get theirs, so a
        // chip whose mode changes must keep its element rather than mount again.
        test.each(CASES)('%s: changing the mode keeps the same chip element', (_name, field, value, testId) => {
            const chipFor = (tooltip: ChipTooltip) => (
                <PostAttributeChip
                    field={field}
                    value={makeValue(value)}
                    tooltip={tooltip}
                />
            );
            const {rerender} = renderWithContext(chipFor('none'), state);
            const before = screen.getByTestId(testId);

            rerender(chipFor('attribute'));
            expect(screen.getByTestId(testId)).toBe(before);

            rerender(chipFor('none'));
            expect(screen.getByTestId(testId)).toBe(before);
        });
    });
});
