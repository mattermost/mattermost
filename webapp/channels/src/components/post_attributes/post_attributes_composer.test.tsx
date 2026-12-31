// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import userEvent from '@testing-library/user-event';
import React, {useEffect} from 'react';

import type {FieldType, PropertyField} from '@mattermost/types/properties';
import type {DeepPartial} from '@mattermost/types/utilities';

import {renderWithContext, screen, waitFor, within} from 'tests/react_testing_utils';
import {getPostAttributeChipColors} from 'utils/post_attribute_chip_colors';

import type {GlobalState} from 'types/store';

import PostAttributesComposer from './post_attributes_composer';
import {useComposerAttributes} from './use_composer_attributes';
import type {ComposerPropertyValue} from './use_staged_post_attributes';
import {useStagedPostAttributes} from './use_staged_post_attributes';

/*
 * The user picker is stubbed the same way `post_attributes_modal.test.tsx`
 * stubs it: react-select's async menu needs a debounce, a profile search and
 * a portal to reach a selectable option, none of which this suite is about.
 */
type UserSelectorStubProps = {
    id: string;
    isMulti: boolean;
    ariaLabel?: string;
    menuPlacement?: string;
    menuPosition?: string;
    menuShouldScrollIntoView?: boolean;
    singleSelectOnChange?: (userId: string) => void;
    multiSelectInitialValue?: string[];
    multiSelectOnChange?: (userIds: string[]) => void;
};

jest.mock('components/admin_console/content_flagging/user_multiselector/user_multiselector', () => ({
    __esModule: true,
    UserSelector: ({id, isMulti, ariaLabel, menuPlacement, menuPosition, menuShouldScrollIntoView, singleSelectOnChange, multiSelectOnChange, multiSelectInitialValue}: UserSelectorStubProps) => (
        <div
            data-testid={`user-selector-${id}`}
            data-menu-placement={menuPlacement}
            data-menu-position={menuPosition}
            data-menu-should-scroll-into-view={menuShouldScrollIntoView === undefined ? undefined : String(menuShouldScrollIntoView)}
        >
            <input
                id={`${id}_input`}
                role='combobox'
                aria-label={ariaLabel}
                data-testid={`${id}-input`}
            />
            <button
                data-testid={`${id}-pick`}
                onClick={() => (isMulti ? multiSelectOnChange?.([...(multiSelectInitialValue ?? []), 'user_carol']) : singleSelectOnChange?.('user_carol'))}
            >
                {'pick'}
            </button>
        </div>
    ),
}));

const GROUP_ID = 'group_id';
const CHANNEL_ID = 'channel_id';
const TEAM_ID = 'team_id';
const CURRENT_USER_ID = 'user_current';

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
        attrs: {options: OPTIONS, display_name: 'Classification'},
        permission_values: 'member',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: 'user_1',
        updated_by: 'user_1',
        ...overrides,
    };
}

function makeState(fields: PropertyField[]): DeepPartial<GlobalState> {
    const byId: Record<string, PropertyField> = {};
    fields.forEach((field) => {
        byId[field.id] = field;
    });

    return {
        entities: {
            channels: {
                channels: {
                    [CHANNEL_ID]: {id: CHANNEL_ID, team_id: TEAM_ID, type: 'O', display_name: 'Town Square'},
                },
                myMembers: {},
            },
            general: {config: {}, license: {}},
            preferences: {myPreferences: {}},
            roles: {roles: {}},
            teams: {currentTeamId: TEAM_ID, teams: {[TEAM_ID]: {id: TEAM_ID}}, myMembers: {}},
            users: {
                currentUserId: CURRENT_USER_ID,
                profiles: {
                    [CURRENT_USER_ID]: {id: CURRENT_USER_ID, username: 'bob', roles: 'system_user'},
                },
            },
            properties: {
                fields: {byId, byObjectType: {post: {[GROUP_ID]: byId}}},
                values: {byTargetId: {}, byFieldId: {}},
                groups: {
                    byId: {[GROUP_ID]: {id: GROUP_ID, name: 'access_control'}},
                    byName: {access_control: {id: GROUP_ID, name: 'access_control'}},
                },
            },
        },
    } as DeepPartial<GlobalState>;
}

/*
 * A spare field the picker will offer in addition to the field under test —
 * several assertions need the `+ Add attribute` control on screen, which is
 * not drawn once the channel has nothing left to offer.
 */
function spareField(): PropertyField {
    return makeField({id: 'f_spare', name: 'spare', attrs: {options: OPTIONS, display_name: 'Spare'}});
}

/**
 * A thin host around the same hook the real caller (`advanced_text_editor.tsx`)
 * uses, so the suite exercises the composer and its state together. The staged
 * values are echoed into the DOM so a test can see what would be sent, not just
 * what a chip shows.
 */
function Host({initialValues = []}: {initialValues?: ComposerPropertyValue[]}) {
    const staged = useStagedPostAttributes();
    const {chips, addable, allowedOptionIds, disallowed} = useComposerAttributes(CHANNEL_ID, staged.values, staged.added);

    // Seeds the hook through its own `change`, the only way a value gets in.
    useEffect(() => {
        initialValues.forEach(({field_id: fieldId, value}) => staged.change(fieldId, value));

    // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    return (
        <>
            <PostAttributesComposer
                chips={chips}
                addable={addable}
                allowedOptionIds={allowedOptionIds}
                justAdded={staged.justAdded}
                onAdd={staged.add}
                onChange={staged.change}
                onRemove={staged.remove}
            />
            <output data-testid='staged-values'>{JSON.stringify(staged.values)}</output>
            <output data-testid='disallowed'>{JSON.stringify(disallowed ? {field_id: disallowed.field.id, value: disallowed.value} : null)}</output>
        </>
    );
}

function stagedValues(): ComposerPropertyValue[] {
    return JSON.parse(screen.getByTestId('staged-values').textContent || '[]');
}

function disallowedValue(): ComposerPropertyValue | null {
    return JSON.parse(screen.getByTestId('disallowed').textContent || 'null');
}

function renderComposer(fields: PropertyField[], initialValues: ComposerPropertyValue[] = [], state = makeState(fields)) {
    return renderWithContext(
        <Host initialValues={initialValues}/>,
        state,
    );
}

async function addAttribute(fieldName: string) {
    await userEvent.click(screen.getByTestId('post-attributes-add'));
    await userEvent.click(screen.getByTestId(`post-attribute-add-${fieldName}`));

    // The picker's items defer their `onClick` until the menu has finished
    // closing, so the chip is not there yet when the click returns.
    await waitFor(() => expect(screen.getByTestId(`post-attribute-chip-${fieldName}`)).toBeInTheDocument());
}

/*
 * jsdom has no layout, so the popover is given one: the trigger sits at y=500,
 * 20px tall, and any popover paper is 100px tall. The menu then ends at the
 * trigger's top edge (top 400) when it opens above and starts at its bottom
 * edge (top 520) when it opens below.
 */
function mockLayout() {
    const rect = jest.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function(this: Element) {
        const isTrigger = this.getAttribute('data-testid')?.startsWith('post-attribute-trigger-');
        return {x: 0, y: isTrigger ? 500 : 0, top: isTrigger ? 500 : 0, bottom: isTrigger ? 520 : 0, left: 0, right: 100, width: 100, height: isTrigger ? 20 : 0, toJSON: () => ({})};
    });
    const height = jest.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function(this: HTMLElement) {
        return this.classList.contains('MuiPaper-root') ? 100 : 0;
    });

    return () => {
        rect.mockRestore();
        height.mockRestore();
    };
}

describe('PostAttributesComposer', () => {
    test('renders nothing with nothing staged, even if the channel has fields', () => {
        renderComposer([makeField(), spareField()]);

        expect(screen.queryByTestId('post-attributes-composer')).not.toBeInTheDocument();
    });

    test('an `always` field is treated like any other: no chip until the user picks it, and nothing staged', async () => {
        const always = makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'always'}});

        renderComposer([always, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.getByTestId('post-attribute-add-classification')).toBeInTheDocument();
        await userEvent.keyboard('{Escape}');

        await addAttribute('classification');

        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();
        expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]);
    });

    test('an `always` field alone renders nothing in the chip row', () => {
        renderComposer([makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'always'}})]);

        expect(screen.queryByTestId('post-attributes-composer')).not.toBeInTheDocument();
        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
    });

    test('a `when_set` field is absent until picked, then appears as a chip', async () => {
        // The composer's own `+ Add attribute` only appears once something is
        // already staged (see the "renders nothing" test above) — the spare
        // field, pre-staged, is what makes it reachable here. Picking the
        // very first attribute of a message is the separate `+` already in
        // the action row (`PostAttributesButton`), outside this component.
        renderComposer(
            [makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}}), spareField()],
            [{field_id: 'f_spare', value: 'opt_secret'}],
        );

        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();

        await addAttribute('classification');

        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();
    });

    test('picking a field from the picker opens its value menu immediately', async () => {
        renderComposer(
            [makeField(), spareField()],
            [{field_id: 'field_1', value: 'opt_secret'}],
        );

        await addAttribute('spare');

        expect(screen.getByTestId('post-attribute-trigger-spare')).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByRole('menuitemradio', {name: /SECRET/})).toBeInTheDocument();
    });

    test('a composer option menu opens above its chip, and caps its height', async () => {
        const restore = mockLayout();
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));

        const menu = screen.getByRole('menu', {name: 'Classification: SECRET'});
        expect(menu.closest('.MuiPaper-root')).toHaveStyle({top: '400px'});
        expect(menu).toHaveClass('PostAttributesComposerChip__menu');
        restore();
    });

    test('the chip stays visible, and its trigger expanded, while its menu is open', async () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));

        expect(screen.getByTestId('post-attribute-chip-classification')).toBeVisible();
        expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveAttribute('aria-expanded', 'true');
    });

    test.each([
        ['multiselect', 'multiselect', ['opt_secret']],
        ['rank', 'rank', 'opt_secret'],
    ])('a %s menu opens above its chip too', async (_name, type, stored) => {
        const restore = mockLayout();
        renderComposer([makeField({type: type as FieldType})], [{field_id: 'field_1', value: stored}]);

        await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));

        expect(screen.getByRole('menu').closest('.MuiPaper-root')).toHaveStyle({top: '400px'});
        restore();
    });

    test('clicking a staged chip reopens its value menu', async () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        const trigger = screen.getByTestId('post-attribute-trigger-classification');
        expect(trigger).toHaveAttribute('aria-expanded', 'false');

        await userEvent.click(trigger);

        expect(trigger).toHaveAttribute('aria-expanded', 'true');
    });

    test('a staged value renders through the same PostAttributeChip a sent post would show', () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        const trigger = screen.getByTestId('post-attribute-trigger-classification');
        const chip = within(trigger).getByTestId('select-property');
        expect(chip).toHaveTextContent('SECRET');
        expect(chip).toHaveClass('PostAttributeChip');
    });

    test('a staged chip is a compact small Compass chip', () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        const chip = within(screen.getByTestId('post-attribute-trigger-classification')).getByTestId('select-property');
        expect(chip.className).toMatch(/chip--size-small/);
        expect(chip.className).toMatch(/chip--compact/);
    });

    test('a staged option with a hex colour renders the same coloured chip a sent post would show', () => {
        const colored = makeField({attrs: {options: [{id: 'opt_red', name: 'RED', color: '#C8102E'}], display_name: 'Classification'}});
        renderComposer([colored], [{field_id: 'field_1', value: 'opt_red'}]);

        const chip = within(screen.getByTestId('post-attribute-trigger-classification')).getByTestId('select-property');
        expect(chip).toHaveClass('PostAttributeChip--colored');
        expect(chip.style.getPropertyValue('--post-attribute-chip-bg')).toBe('#C8102E');
        expect(chip.style.getPropertyValue('--post-attribute-chip-color')).toBe('#FFFFFF');
    });

    test('the composer chip wrapper, which draws the background, carries the option colour', () => {
        const colored = makeField({attrs: {options: [{id: 'opt_red', name: 'RED', color: '#C8102E'}], display_name: 'Classification'}});
        renderComposer([colored], [{field_id: 'field_1', value: 'opt_red'}]);

        const wrapper = screen.getByTestId('post-attribute-chip-classification');
        expect(wrapper).toHaveClass('PostAttributesComposerChip--colored');
        expect(wrapper.style.getPropertyValue('--post-attribute-chip-bg')).toBe('#C8102E');
        expect(wrapper.style.getPropertyValue('--post-attribute-chip-color')).toBe('#FFFFFF');
    });

    test('a composer chip with an uncoloured option has no colour class or style', () => {
        const plain = makeField({attrs: {options: [{id: 'opt_plain', name: 'PLAIN'}], display_name: 'Classification'}});
        renderComposer([plain], [{field_id: 'field_1', value: 'opt_plain'}]);

        const wrapper = screen.getByTestId('post-attribute-chip-classification');
        expect(wrapper).not.toHaveClass('PostAttributesComposerChip--colored');
        expect(wrapper).not.toHaveAttribute('style');
    });

    test('a chip with a value shows only the value; the field name is its tooltip', async () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        const chip = screen.getByTestId('post-attribute-chip-classification');
        expect(chip).not.toHaveTextContent('Classification');
        expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveAccessibleName('Classification: SECRET');

        await userEvent.hover(screen.getByTestId('post-attribute-trigger-classification'));
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Classification');
    });

    test("picking a value writes the composer's state, keyed by field id", async () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));
        await userEvent.click(screen.getByRole('menuitemradio', {name: /UNCLASSIFIED/}));

        await waitFor(() => expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('UNCLASSIFIED'));
    });

    test('the picker offers only fields not already staged', async () => {
        renderComposer(
            [makeField(), spareField()],
            [{field_id: 'field_1', value: 'opt_secret'}],
        );

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.queryByTestId('post-attribute-add-classification')).not.toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-add-spare')).toBeInTheDocument();
    });

    test('with nothing left to offer, the add control is not rendered', () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        expect(screen.queryByTestId('post-attributes-add')).not.toBeInTheDocument();
    });

    test('a locked field is neither shown nor offered by the picker', async () => {
        const locked = makeField({permission_values: 'none'});
        const lockedAlways = makeField({
            id: 'f_locked_always',
            name: 'locked_always',
            permission_values: 'none',
            attrs: {options: OPTIONS, display_name: 'Locked always', visibility: 'always'},
        });
        const editable = makeField({id: 'f_editable', name: 'editable', attrs: {options: OPTIONS, display_name: 'Editable'}});

        renderComposer(
            [locked, lockedAlways, editable, spareField()],
            [{field_id: 'field_1', value: 'opt_secret'}, {field_id: 'f_editable', value: 'opt_secret'}],
        );

        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
        expect(screen.queryByTestId('post-attribute-chip-locked_always')).not.toBeInTheDocument();
        expect(screen.queryByRole('img', {name: "You don't have permission to modify this attribute."})).not.toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-chip-editable')).toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-trigger-editable')).toBeInTheDocument();

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.queryByTestId('post-attribute-add-classification')).not.toBeInTheDocument();
        expect(screen.queryByTestId('post-attribute-add-locked_always')).not.toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-add-spare')).toBeInTheDocument();
    });

    test('a field the composer has no control for is neither shown nor offered by the picker', async () => {
        const due = makeField({id: 'f_due', name: 'due', type: 'date' as FieldType, attrs: {display_name: 'Due'}});

        renderComposer([due, makeField(), spareField()], [{field_id: 'f_due', value: 1700000000000}, {field_id: 'field_1', value: 'opt_secret'}]);

        expect(screen.queryByTestId('post-attribute-chip-due')).not.toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.queryByTestId('post-attribute-add-due')).not.toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-add-spare')).toBeInTheDocument();
    });

    test('with only locked fields, nothing is rendered', () => {
        renderComposer(
            [makeField({permission_values: 'none', attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'always'}})],
            [{field_id: 'field_1', value: 'opt_secret'}],
        );

        expect(screen.queryByTestId('post-attributes-composer')).not.toBeInTheDocument();
    });

    test('removing a picked chip drops both its value and the chip', async () => {
        renderComposer(
            [makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}}), spareField()],
            [{field_id: 'f_spare', value: 'opt_secret'}],
        );

        await addAttribute('classification');
        await userEvent.click(screen.getByRole('menuitemradio', {name: /UNCLASSIFIED/}));
        await waitFor(() => expect(stagedValues()).toContainEqual({field_id: 'field_1', value: 'opt_unclassified'}));

        await userEvent.click(screen.getByRole('button', {name: 'Remove Classification'}));

        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
        expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]);

        // Removed, it is offered again.
        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.getByTestId('post-attribute-add-classification')).toBeInTheDocument();
    });

    test('a picked text chip left with no value is un-staged, and offered again', async () => {
        const field = makeField({type: 'text', attrs: {display_name: 'Note'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');
        await waitFor(() => expect(screen.getByTestId('post-attribute-input-classification')).toHaveFocus());

        // Nothing typed: it has no × to remove it with, so leaving it does.
        await userEvent.tab();

        await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument());
        expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.getByTestId('post-attribute-add-classification')).toBeInTheDocument();
    });

    test('a picked user chip left with no value is un-staged', async () => {
        const field = makeField({type: 'user', attrs: {display_name: 'Owner'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');
        await waitFor(() => expect(screen.getByTestId('postAttributeValueUser-field_1-input')).toHaveFocus());

        // The stubbed picker has a second control after its input.
        await userEvent.tab();
        await userEvent.tab();

        await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument());
    });

    test('a text chip left with a value is kept', async () => {
        const field = makeField({type: 'text', attrs: {display_name: 'Note'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');
        await userEvent.type(screen.getByTestId('post-attribute-input-classification'), 'hello');
        await userEvent.tab();

        await waitFor(() => expect(stagedValues()).toContainEqual({field_id: 'field_1', value: 'hello'}));
        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();
    });

    test('a just-added chip has no × and is outlined as empty; the × appears with the first pick', async () => {
        renderComposer(
            [makeField({type: 'multiselect', attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}}), spareField()],
            [{field_id: 'f_spare', value: 'opt_secret'}],
        );

        await addAttribute('classification');

        const chip = screen.getByTestId('post-attribute-chip-classification');
        expect(chip).toHaveClass('PostAttributesComposerChip--empty');
        expect(screen.queryByTestId('post-attribute-remove-classification')).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('menuitemcheckbox', {name: /^SECRET/}));
        await waitFor(() => expect(screen.getByTestId('post-attribute-remove-classification')).toBeInTheDocument());
        expect(chip).not.toHaveClass('PostAttributesComposerChip--empty');

        // Toggled back to empty, the × goes again.
        await userEvent.click(screen.getByRole('menuitemcheckbox', {name: /^SECRET/}));
        await waitFor(() => expect(screen.queryByTestId('post-attribute-remove-classification')).not.toBeInTheDocument());
        expect(chip).toHaveClass('PostAttributesComposerChip--empty');
    });

    test('the × is a button of its own beside the value trigger, not inside it', () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        const trigger = screen.getByTestId('post-attribute-trigger-classification');
        const remove = screen.getByRole('button', {name: 'Remove Classification'});
        expect(trigger).not.toContainElement(remove);
        expect(screen.getByTestId('post-attribute-chip-classification')).toContainElement(remove);
    });

    test('Tab reaches the value trigger, then the ×', async () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        await userEvent.tab();
        expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveFocus();

        await userEvent.tab();
        expect(screen.getByRole('button', {name: 'Remove Classification'})).toHaveFocus();
    });

    test('the composer\'s add control reads "+ Add"', () => {
        renderComposer([makeField(), spareField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        expect(screen.getByTestId('post-attributes-add')).toHaveTextContent(/^Add$/);
    });

    test('a picked option chip with no value shows the field name and has its own accessible name', async () => {
        renderComposer(
            [makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}}), spareField()],
            [{field_id: 'f_spare', value: 'opt_secret'}],
        );

        await addAttribute('classification');

        const trigger = screen.getByTestId('post-attribute-trigger-classification');
        expect(trigger).toHaveTextContent('Classification');
        expect(trigger).toHaveAccessibleName('Select value for Classification');
    });

    test('closing a just-picked option chip without a value un-stages it', async () => {
        renderComposer(
            [makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}}), spareField()],
            [{field_id: 'f_spare', value: 'opt_secret'}],
        );

        await addAttribute('classification');
        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument());
        expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.getByTestId('post-attribute-add-classification')).toBeInTheDocument();
    });

    test('picking a single-choice value closes the menu and keeps the chip', async () => {
        renderComposer(
            [makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}}), spareField()],
            [{field_id: 'f_spare', value: 'opt_secret'}],
        );

        await addAttribute('classification');
        await userEvent.click(screen.getByRole('menuitemradio', {name: /^SECRET/}));

        await waitFor(() => expect(stagedValues()).toContainEqual({field_id: 'field_1', value: 'opt_secret'}));
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('SECRET');
    });

    test('reopening a chip that has a value and closing it changes nothing', async () => {
        renderComposer([makeField()], [{field_id: 'field_1', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));
        await userEvent.keyboard('{Escape}');
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());

        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();
        expect(stagedValues()).toEqual([{field_id: 'field_1', value: 'opt_secret'}]);
    });

    test('removing an `always` field\'s chip drops it, as for any other field, and offers it again', async () => {
        const field = makeField({attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'always'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');
        await userEvent.click(screen.getByRole('menuitemradio', {name: /^SECRET/}));
        await waitFor(() => expect(stagedValues()).toContainEqual({field_id: 'field_1', value: 'opt_secret'}));

        await userEvent.click(screen.getByRole('button', {name: 'Remove Classification'}));

        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
        expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]);

        await userEvent.click(screen.getByTestId('post-attributes-add'));
        expect(screen.getByTestId('post-attribute-add-classification')).toBeInTheDocument();
    });

    test('an emptied multiselect is dropped from the staged values, keeps its chip while open, and loses it on close', async () => {
        const field = makeField({type: 'multiselect', attrs: {options: OPTIONS, display_name: 'Classification', visibility: 'when_set'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');

        await userEvent.click(screen.getByRole('menuitemcheckbox', {name: /^SECRET/}));
        await waitFor(() => expect(stagedValues()).toContainEqual({field_id: 'field_1', value: ['opt_secret']}));

        await userEvent.click(screen.getByRole('menuitemcheckbox', {name: /^SECRET/}));
        await waitFor(() => expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]));

        expect(screen.getByTestId('post-attribute-chip-classification')).toBeInTheDocument();

        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument());
        expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]);
    });

    test('an emptied text value is dropped from the staged values, and its chip with it', async () => {
        const field = makeField({type: 'text', attrs: {display_name: 'Note'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');

        await userEvent.type(screen.getByTestId('post-attribute-input-classification'), 'hello');
        await userEvent.tab();
        await waitFor(() => expect(stagedValues()).toContainEqual({field_id: 'field_1', value: 'hello'}));

        // Left, it rests as a chip; editing it again goes through the chip.
        await userEvent.click(screen.getByTestId('post-attribute-rest-classification'));
        await userEvent.clear(screen.getByTestId('post-attribute-input-classification'));
        await userEvent.tab();

        await waitFor(() => expect(stagedValues()).toEqual([{field_id: 'f_spare', value: 'opt_secret'}]));

        // With no value it has no ×, so leaving it empty un-stages it.
        await waitFor(() => expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument());
    });

    test('picking a text field focuses its input', async () => {
        const field = makeField({type: 'text', attrs: {display_name: 'Note'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');

        await waitFor(() => expect(screen.getByTestId('post-attribute-input-classification')).toHaveFocus());
    });

    test('picking a user field focuses its search input', async () => {
        const field = makeField({type: 'user', attrs: {display_name: 'Owner'}});

        renderComposer([field, spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');

        await waitFor(() => expect(screen.getByTestId('postAttributeValueUser-field_1-input')).toHaveFocus());
    });

    test.each([
        ['user', 'Owner'],
        ['multiuser', 'Owners'],
    ])("a %s chip's picker combobox is named after the field", async (type, display) => {
        renderComposer([makeField({type: type as FieldType, attrs: {display_name: display}}), spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');

        expect(screen.getByRole('combobox', {name: display})).toBeInTheDocument();
    });

    test('a staged multiselect with two options is one chip inside its trigger, still named "{field}: {value}"', () => {
        renderComposer([makeField({type: 'multiselect'})], [{field_id: 'field_1', value: ['opt_secret', 'opt_unclassified']}]);

        const trigger = screen.getByTestId('post-attribute-trigger-classification');
        const chips = within(trigger).getAllByTestId('select-property');
        expect(chips).toHaveLength(1);
        expect(chips[0]).toHaveTextContent('SECRET, UNCLASSIFIED');
        expect(trigger).toHaveAccessibleName('Classification: SECRET and UNCLASSIFIED');
    });

    test('a staged multiuser with two people is one chip with no button inside the trigger', () => {
        renderComposer([makeField({type: 'multiuser', attrs: {display_name: 'Owners'}})], [{field_id: 'field_1', value: [CURRENT_USER_ID, 'user_other']}]);

        const rest = screen.getByTestId('post-attribute-rest-classification');
        expect(within(rest).getAllByTestId('multiuser-property')).toHaveLength(1);
        expect(within(rest).getByTestId('multiuser-property')).toHaveTextContent('+ 1 more');
        expect(within(rest).queryByRole('button')).not.toBeInTheDocument();
    });

    test.each(['user', 'multiuser'])("a %s chip's picker opens its menu above, fixed to the window, without scrolling the page", async (type) => {
        renderComposer([makeField({type: type as FieldType, attrs: {display_name: 'Owner'}}), spareField()], [{field_id: 'f_spare', value: 'opt_secret'}]);

        await addAttribute('classification');

        const selector = screen.getByTestId('user-selector-postAttributeValueUser-field_1');
        expect(selector).toHaveAttribute('data-menu-placement', 'top');
        expect(selector).toHaveAttribute('data-menu-position', 'fixed');
        expect(selector).toHaveAttribute('data-menu-should-scroll-into-view', 'false');
    });

    test('a staged text field that was not just picked rests as a chip and does not take focus', () => {
        renderComposer([makeField({type: 'text', attrs: {display_name: 'Note'}})], [{field_id: 'field_1', value: 'hello'}]);

        const rest = screen.getByTestId('post-attribute-rest-classification');
        expect(rest).not.toHaveFocus();
        expect(rest).toHaveAccessibleName('Note: hello');
        expect(within(rest).getByTestId('text-property')).toHaveTextContent('hello');
        expect(screen.queryByTestId('post-attribute-input-classification')).not.toBeInTheDocument();
    });

    test('a text chip at rest turns into its input on click, and back into a chip on blur', async () => {
        renderComposer([makeField({type: 'text', attrs: {display_name: 'Note'}})], [{field_id: 'field_1', value: 'hello'}]);

        await userEvent.click(screen.getByTestId('post-attribute-rest-classification'));

        const input = screen.getByTestId('post-attribute-input-classification');
        await waitFor(() => expect(input).toHaveFocus());
        expect(input).toHaveValue('hello');

        await userEvent.type(input, ' there');
        await userEvent.tab();

        await waitFor(() => expect(stagedValues()).toEqual([{field_id: 'field_1', value: 'hello there'}]));
        expect(screen.queryByTestId('post-attribute-input-classification')).not.toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-rest-classification')).toHaveAccessibleName('Note: hello there');
    });

    test('pressing the × on a text chip being edited keeps focus in its input, so one click removes the chip', async () => {
        renderComposer([makeField({type: 'text', attrs: {display_name: 'Note'}})], [{field_id: 'field_1', value: 'hello'}]);

        await userEvent.click(screen.getByTestId('post-attribute-rest-classification'));
        const input = screen.getByTestId('post-attribute-input-classification');
        await waitFor(() => expect(input).toHaveFocus());

        // jsdom has no layout, so the × can't move away from the pointer here;
        // what the browser needs is that the press doesn't blur the input.
        const remove = screen.getByRole('button', {name: 'Remove Note'});
        await userEvent.pointer({keys: '[MouseLeft>]', target: remove});
        expect(input).toHaveFocus();

        await userEvent.click(remove);
        expect(screen.queryByTestId('post-attribute-chip-classification')).not.toBeInTheDocument();
        expect(stagedValues()).toEqual([]);
    });

    test('a user chip at rest shows the name with no profile popover, and turns into the user picker on click', async () => {
        renderComposer([makeField({type: 'user', attrs: {display_name: 'Owner'}})], [{field_id: 'field_1', value: CURRENT_USER_ID}]);

        const rest = screen.getByTestId('post-attribute-rest-classification');
        expect(rest).toHaveAccessibleName(/^Owner: /);
        expect(within(rest).getByTestId('user-property')).toBeInTheDocument();

        // The name is plain text: a button inside the chip's button would be
        // invalid, and the click belongs to the chip.
        expect(within(rest).queryByRole('button')).not.toBeInTheDocument();

        await userEvent.click(rest);

        await waitFor(() => expect(screen.getByTestId('postAttributeValueUser-field_1-input')).toHaveFocus());
    });

    test('`permission_values: creator` is writable for any user — there is no post yet, so the author is the composer', () => {
        const field = makeField({permission_values: 'creator', attrs: {options: OPTIONS, display_name: 'Classification'}});

        renderComposer([field], [{field_id: 'field_1', value: 'opt_secret'}]);

        expect(screen.getByTestId('post-attribute-trigger-classification')).toBeInTheDocument();
    });

    describe('a limited field', () => {
        const RANKED = [
            {id: 'opt_ts', name: 'TOP SECRET', rank: 4},
            {id: 'opt_s', name: 'SECRET', rank: 3},
            {id: 'opt_c', name: 'CONFIDENTIAL', rank: 2},
            {id: 'opt_u', name: 'UNCLASSIFIED', rank: 1},
        ];
        const LIMIT = [{operator: 'at_or_below', reference: 'parent'}];
        const TEMPLATE_ID = 'template_classification';

        const postField = makeField({type: 'rank', linked_field_id: TEMPLATE_ID, bounds: LIMIT, attrs: {options: RANKED, display_name: 'Classification'}});

        // The channel's field and the server's, linked to the same template.
        function limitedState({channelValue, channelLimited = false, licensed = true}: {channelValue?: string; channelLimited?: boolean; licensed?: boolean}): DeepPartial<GlobalState> {
            const channelField = makeField({id: 'f_channel', object_type: 'channel', target_type: 'system', target_id: '', type: 'rank', linked_field_id: TEMPLATE_ID, bounds: channelLimited ? LIMIT : undefined, attrs: {options: RANKED}});
            const systemField = makeField({id: 'f_system', object_type: 'system', target_type: 'system', target_id: '', type: 'rank', linked_field_id: TEMPLATE_ID, attrs: {options: RANKED}});
            const base = makeState([postField]);
            const value = (fieldId: string, targetId: string, v: string) => ({[fieldId]: {id: `v_${fieldId}`, field_id: fieldId, target_id: targetId, value: v}});

            return {
                ...base,
                entities: {
                    ...base.entities,
                    general: {
                        config: {FeatureFlagChannelAttributes: 'true'},
                        license: licensed ? {IsLicensed: 'true', SkuShortName: 'advanced'} : {},
                    },
                    properties: {
                        ...base.entities!.properties,
                        fields: {
                            byId: {[postField.id]: postField, [channelField.id]: channelField, [systemField.id]: systemField},
                            byObjectType: {
                                post: {[GROUP_ID]: {[postField.id]: postField}},
                                channel: {[GROUP_ID]: {[channelField.id]: channelField}},
                                system: {[GROUP_ID]: {[systemField.id]: systemField}},
                            },
                        },
                        values: {
                            byTargetId: {
                                [CHANNEL_ID]: channelValue ? value('f_channel', CHANNEL_ID, channelValue) : {},
                                system: value('f_system', 'system', 'opt_c'),
                            },
                            byFieldId: {},
                        },
                        loadedValueTargets: {[CHANNEL_ID]: true},
                    },
                },
            } as DeepPartial<GlobalState>;
        }

        async function listedOptions() {
            await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));
            return screen.getAllByRole('menuitemradio').map((item) => item.textContent);
        }

        test('lists only options at or below the channel\'s value', async () => {
            renderComposer([postField], [{field_id: 'field_1', value: 'opt_u'}], limitedState({channelValue: 'opt_s'}));

            expect(await listedOptions()).toEqual(['SECRET', 'CONFIDENTIAL', 'UNCLASSIFIED']);
        });

        test('falls back to the server\'s value when the channel has none and its field carries the limit', async () => {
            renderComposer([postField], [{field_id: 'field_1', value: 'opt_u'}], limitedState({channelLimited: true}));

            expect(await listedOptions()).toEqual(['CONFIDENTIAL', 'UNCLASSIFIED']);
        });

        test('has no limit when the channel has no value and its field carries no limit', async () => {
            renderComposer([postField], [{field_id: 'field_1', value: 'opt_u'}], limitedState({}));

            expect(await listedOptions()).toEqual(['TOP SECRET', 'SECRET', 'CONFIDENTIAL', 'UNCLASSIFIED']);
        });

        test('lists every option without Enterprise Advanced', async () => {
            renderComposer([postField], [{field_id: 'field_1', value: 'opt_u'}], limitedState({channelValue: 'opt_c', licensed: false}));

            expect(await listedOptions()).toEqual(['TOP SECRET', 'SECRET', 'CONFIDENTIAL', 'UNCLASSIFIED']);
        });

        // The value stays so the user sees what they picked; the editor
        // refuses to send while it is disallowed.
        test('keeps a staged value the limit no longer allows, and names it as disallowed', () => {
            renderComposer([postField], [{field_id: 'field_1', value: 'opt_ts'}], limitedState({channelValue: 'opt_c'}));

            expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('TOP SECRET');
            expect(stagedValues()).toEqual([{field_id: 'field_1', value: 'opt_ts'}]);
            expect(disallowedValue()).toEqual({field_id: 'field_1', value: 'opt_ts'});
        });

        test('names nothing as disallowed when the staged value is within the limit', () => {
            renderComposer([postField], [{field_id: 'field_1', value: 'opt_c'}], limitedState({channelValue: 'opt_c'}));

            expect(disallowedValue()).toBeNull();
        });
    });

    describe('the colour swatch in the value menu', () => {
        // One option for each way the chip helper can answer: a six-digit hex
        // (with and without #), a palette name, no colour, a name the palette
        // does not know, a neutral name and a three-digit hex.
        const swatchOptions = [
            {id: 'opt_hex', name: 'RED HEX', color: '#C8102E'},
            {id: 'opt_bare_hex', name: 'BARE HEX', color: '00AA55'},
            {id: 'opt_named', name: 'NAMED', color: 'red'},
            {id: 'opt_none', name: 'NO COLOUR'},
            {id: 'opt_unknown', name: 'UNKNOWN NAME', color: 'chartreuse'},
            {id: 'opt_grey', name: 'GREY', color: 'light_grey'},
            {id: 'opt_short_hex', name: 'SHORT HEX', color: '#C00'},
        ];

        async function openMenu(type: FieldType = 'select', stored: unknown = 'opt_none') {
            renderComposer(
                [makeField({type, attrs: {options: swatchOptions, display_name: 'Classification'}})],
                [{field_id: 'field_1', value: stored}],
            );
            await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));
        }

        function itemNamed(name: string) {
            return within(screen.getByRole('menu')).getByText(name).closest('[role^="menuitem"]') as HTMLElement;
        }

        function swatchOf(name: string) {
            return itemNamed(name).querySelector<HTMLElement>('.PostAttributeOptionSwatch');
        }

        test('an option with a six-digit hex colour has a swatch in that colour, with or without the #', async () => {
            await openMenu();

            expect(swatchOf('RED HEX')?.style.getPropertyValue('--post-attribute-chip-bg')).toBe('#C8102E');
            expect(swatchOf('BARE HEX')?.style.getPropertyValue('--post-attribute-chip-bg')).toBe('#00AA55');
        });

        test('a palette name has the swatch its chip has', async () => {
            await openMenu();

            // The helper's colour for the name, which is what the chip of a
            // post carrying that option is filled with.
            const expected = getPostAttributeChipColors('red')?.backgroundColor;
            expect(expected).toBeDefined();
            expect(swatchOf('NAMED')?.style.getPropertyValue('--post-attribute-chip-bg')).toBe(expected);
        });

        test('the swatch is decoration: hidden from assistive technology, and the name stays the item\'s text', async () => {
            await openMenu();

            const item = itemNamed('RED HEX');
            expect(swatchOf('RED HEX')).toHaveAttribute('aria-hidden', 'true');
            expect(item).toHaveTextContent('RED HEX');
            expect(screen.getByRole('menuitemradio', {name: 'RED HEX'})).toBe(item);
        });

        test.each([
            ['has no colour', 'NO COLOUR'],
            ['has a colour name the palette does not know', 'UNKNOWN NAME'],
            ['has the neutral light_grey name', 'GREY'],
            ['has a three-digit hex, which chips do not colour', 'SHORT HEX'],
        ])('an option that %s has no swatch and no leading slot', async (_case, name) => {
            await openMenu();

            expect(swatchOf(name)).toBeNull();
            expect(itemNamed(name).querySelector('.leading-element')).toBeNull();
        });

        test('a swatch agrees with the chip the same option draws once picked', async () => {
            await openMenu('select', 'opt_hex');

            const chip = within(screen.getByTestId('post-attribute-trigger-classification')).getByTestId('select-property');
            expect(swatchOf('RED HEX')?.style.getPropertyValue('--post-attribute-chip-bg')).toBe(chip.style.getPropertyValue('--post-attribute-chip-bg'));
        });

        test.each([
            ['multiselect', ['opt_none']],
            ['rank', 'opt_none'],
        ])('a %s menu shows swatches too', async (type, stored) => {
            await openMenu(type as FieldType, stored);

            expect(swatchOf('RED HEX')).not.toBeNull();
            expect(swatchOf('NO COLOUR')).toBeNull();
        });
    });
});
