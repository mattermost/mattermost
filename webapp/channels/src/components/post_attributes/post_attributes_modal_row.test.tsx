// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import userEvent from '@testing-library/user-event';
import React from 'react';

import type {FieldType, PropertyField, PropertyValue} from '@mattermost/types/properties';
import type {DeepPartial} from '@mattermost/types/utilities';

import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import PostAttributesModalRow from './post_attributes_modal_row';

const GROUP_ID = 'group_id';
const CHANNEL_ID = 'channel_id';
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

// `UserSelector` reads profiles, the license and the team list, so the user
// controls need a store even though the row itself does not.
const baseState: DeepPartial<GlobalState> = {
    entities: {
        general: {config: {}, license: {}},
        preferences: {myPreferences: {}},
        teams: {teams: {}},
        users: {
            profiles: {
                [alice.id]: alice,
                [bob.id]: bob,
            },
        },
    },
};

function renderRow(props: Partial<React.ComponentProps<typeof PostAttributesModalRow>> = {}) {
    const onChange = props.onChange ?? jest.fn();

    renderWithContext(
        <PostAttributesModalRow
            field={props.field ?? makeField()}
            value={'value' in props ? props.value : makeValue()}
            canEdit={props.canEdit ?? true}
            writing={props.writing ?? false}
            onChange={onChange}
        />,
        baseState,
    );

    return onChange;
}

function userField(overrides: Partial<PropertyField> = {}): PropertyField {
    return makeField({
        id: 'field_user',
        name: 'reviewer',
        type: 'user',
        attrs: {display_name: 'Reviewer'},
        ...overrides,
    });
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

describe('PostAttributesModalRow', () => {
    test('a writable set row renders a trigger and a trash button', () => {
        renderRow();

        expect(screen.getByTestId('post-attribute-trigger-classification')).toBeInTheDocument();
        expect(screen.getByTestId('post-attribute-clear-classification')).toBeInTheDocument();
    });

    test('a writable unset row renders a trigger and no trash button', () => {
        renderRow({value: undefined});

        expect(screen.getByTestId('post-attribute-trigger-classification')).toBeInTheDocument();
        expect(screen.queryByTestId('post-attribute-clear-classification')).not.toBeInTheDocument();
    });

    test('an unset row keeps its empty trigger after its menu is opened and closed without a pick', async () => {
        const onChange = renderRow({value: undefined});

        const trigger = screen.getByTestId('post-attribute-trigger-classification');
        await userEvent.click(trigger);
        expect(screen.getByRole('menu')).toBeInTheDocument();

        await userEvent.keyboard('{Escape}');

        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
        expect(screen.getByTestId('post-attribute-trigger-classification')).toHaveTextContent('');
        expect(onChange).not.toHaveBeenCalled();
    });

    test("the modal's option menu keeps opening downward", async () => {
        const restore = mockLayout();
        renderRow();

        await userEvent.click(screen.getByTestId('post-attribute-trigger-classification'));

        const menu = screen.getByRole('menu');
        expect(menu.closest('.MuiPaper-root')).toHaveStyle({top: '520px'});
        restore();
        expect(menu).not.toHaveClass('PostAttributesComposerChip__menu');
    });

    test('a locked row renders the padlock, no trigger and no trash button', () => {
        renderRow({canEdit: false});

        expect(screen.queryByTestId('post-attribute-trigger-classification')).not.toBeInTheDocument();
        expect(screen.queryByTestId('post-attribute-clear-classification')).not.toBeInTheDocument();

        expect(screen.getByRole('img', {name: "You don't have permission to modify this attribute."})).toBeInTheDocument();

        // The value is still readable.
        expect(screen.getByText('SECRET')).toBeInTheDocument();
    });

    test('the trash button is named after the attribute', () => {
        renderRow();

        expect(screen.getByRole('button', {name: 'Clear Classification'})).toBeInTheDocument();
    });

    test('the trash button is a destructive Compass icon button with its name as a tooltip', async () => {
        renderRow();

        const trash = screen.getByRole('button', {name: 'Clear Classification'});
        expect(trash).toHaveClass('PostAttributesModalRow__clear');
        expect(trash.className).toMatch(/icon-button--size-x-small/);
        expect(trash.className).toMatch(/icon-button--destructive/);

        await userEvent.hover(trash);
        expect(await screen.findByRole('tooltip')).toHaveTextContent('Clear Classification');
    });

    test('the trash button clears by writing an empty value', async () => {
        const onChange = renderRow();

        await userEvent.click(screen.getByTestId('post-attribute-clear-classification'));

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('field_1', '');
    });

    test('the trailing slot is the same width with and without the trash button', () => {
        const {unmount} = renderWithContext(
            <PostAttributesModalRow
                field={makeField()}
                value={makeValue()}
                canEdit={true}
                writing={false}
                onChange={jest.fn()}
            />,
        );

        const withButton = screen.getByTestId('post-attribute-row-classification').lastElementChild;
        expect(withButton).toHaveClass('PostAttributesModalRow__trailing');
        expect(withButton?.querySelector('button')).toBeInTheDocument();

        unmount();

        renderWithContext(
            <PostAttributesModalRow
                field={makeField()}
                value={undefined}
                canEdit={true}
                writing={false}
                onChange={jest.fn()}
            />,
        );

        const withoutButton = screen.getByTestId('post-attribute-row-classification').lastElementChild;

        // The slot itself is present and carries the same class in both cases, so
        // the fixed-width grid column reserves it either way. Revealing the
        // button on hover therefore cannot reflow the row.
        expect(withoutButton).toHaveClass('PostAttributesModalRow__trailing');
        expect(withoutButton?.querySelector('button')).not.toBeInTheDocument();
    });

    test('a writing row disables both the trigger and the trash button', () => {
        renderRow({writing: true});

        expect(screen.getByTestId('post-attribute-trigger-classification')).toBeDisabled();
        expect(screen.getByTestId('post-attribute-clear-classification')).toBeDisabled();
    });

    test('a text field commits on blur, not on every keystroke', async () => {
        const field = makeField({id: 'field_text', name: 'reason', type: 'text', attrs: {display_name: 'Reason'}});
        const onChange = renderRow({
            field,
            value: makeValue({field_id: 'field_text', value: 'before'}),
        });

        const input = screen.getByTestId('post-attribute-input-reason');

        await userEvent.clear(input);
        await userEvent.type(input, 'after');

        expect(onChange).not.toHaveBeenCalled();

        await userEvent.tab();

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('field_text', 'after');
    });

    test('a text field stops at the server limit of 64 UTF-8 bytes', async () => {
        const field = makeField({id: 'field_text', name: 'reason', type: 'text', attrs: {display_name: 'Reason'}});
        const onChange = renderRow({field, value: undefined});

        const input = screen.getByTestId('post-attribute-input-reason');

        await userEvent.type(input, 'a'.repeat(70));
        expect(input).toHaveValue('a'.repeat(64));

        await userEvent.clear(input);
        await userEvent.click(input);
        await userEvent.paste('€'.repeat(22));
        expect(input).toHaveValue('€'.repeat(21));

        await userEvent.tab();
        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('field_text', '€'.repeat(21));
    });

    test('a text field at the limit refuses a keystroke before the end, rather than dropping its last character', async () => {
        const field = makeField({id: 'field_text', name: 'reason', type: 'text', attrs: {display_name: 'Reason'}});
        const atLimit = 'a'.repeat(63) + 'z';
        renderRow({field, value: makeValue({field_id: 'field_text', value: atLimit})});

        const input = screen.getByTestId('post-attribute-input-reason');

        await userEvent.type(input, 'b', {initialSelectionStart: 0, initialSelectionEnd: 0});
        expect(input).toHaveValue(atLimit);
    });

    test('a text field refuses a value its value type rejects, with an inline error, until it is fixed', async () => {
        const field = makeField({id: 'field_text', name: 'contact', type: 'text', attrs: {display_name: 'Contact', value_type: 'email'}});
        const onChange = renderRow({field, value: undefined});

        const input = screen.getByTestId('post-attribute-input-contact');

        await userEvent.type(input, 'not-an-email');

        // Not flagged while still being typed.
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();

        await userEvent.keyboard('{Enter}');
        expect(screen.getByRole('alert')).toHaveTextContent('Enter a valid email address');
        expect(input).toHaveFocus();
        expect(input).toHaveAttribute('aria-invalid', 'true');
        expect(input).toHaveAccessibleDescription('Enter a valid email address');

        await userEvent.tab();
        expect(onChange).not.toHaveBeenCalled();
        expect(input).toHaveValue('not-an-email');

        await userEvent.clear(input);
        await userEvent.type(input, 'ok@example.com');
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();
        expect(input).not.toHaveAttribute('aria-invalid');

        await userEvent.keyboard('{Enter}');
        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('field_text', 'ok@example.com');
    });

    test.each([
        ['email', 'Foo@bar.com'],
        ['email', 'not-an-email'],
        ['url', 'example.com'],
    ])('a text field leaves an untouched stored %s value its value type rejects alone on blur and Enter (%s)', async (valueType, stored) => {
        const field = makeField({id: 'field_text', name: 'contact', type: 'text', attrs: {display_name: 'Contact', value_type: valueType}});
        const onChange = renderRow({
            field,
            value: makeValue({field_id: 'field_text', value: stored}),
        });

        const input = screen.getByTestId('post-attribute-input-contact');

        await userEvent.click(input);
        await userEvent.tab();
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();
        expect(input).not.toHaveAttribute('aria-invalid');

        await userEvent.click(input);
        await userEvent.keyboard('{Enter}');
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();
        expect(input).not.toHaveFocus();

        expect(onChange).not.toHaveBeenCalled();
    });

    test('a text field clears its error when an invalid edit is put back to the stored value', async () => {
        const field = makeField({id: 'field_text', name: 'contact', type: 'text', attrs: {display_name: 'Contact', value_type: 'email'}});
        const onChange = renderRow({
            field,
            value: makeValue({field_id: 'field_text', value: 'Foo@bar.com'}),
        });

        const input = screen.getByTestId('post-attribute-input-contact');

        await userEvent.type(input, 'x');
        await userEvent.tab();
        expect(screen.getByRole('alert')).toHaveTextContent('Use lowercase letters only');

        await userEvent.click(input);
        await userEvent.keyboard('{End}{Backspace}');
        await userEvent.tab();
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();
        expect(onChange).not.toHaveBeenCalled();
    });

    test('a text field is a bare input, with none of the form widget chrome around it', () => {
        const field = makeField({id: 'field_text', name: 'reason', type: 'text', attrs: {display_name: 'Reason'}});
        renderRow({
            field,
            value: makeValue({field_id: 'field_text', value: 'before'}),
        });

        const input = screen.getByTestId('post-attribute-input-reason');

        expect(input.tagName).toBe('INPUT');
        expect(input.closest('.Input_fieldset')).toBeNull();
        expect(input.closest('.Input_container')).toBeNull();
    });

    /*
     * The `user` and `multiuser` controls. Rendered for real rather than
     * mocked: these assert that the row wires the stored value
     * into `UserSelector` and that `disabled` reaches it, which is exactly what
     * the modal suite's stub cannot say.
     */
    describe('the user controls', () => {
        test('a writable user row renders a picker showing the stored user, and a trash button', () => {
            renderRow({
                field: userField(),
                value: makeValue({field_id: 'field_user', value: alice.id}),
            });

            expect(screen.getByTestId('post-attribute-user-reviewer')).toBeInTheDocument();
            expect(screen.getByRole('combobox')).toBeInTheDocument();
            expect(screen.getByTestId('post-attribute-user-reviewer')).toHaveTextContent('alice');
            expect(screen.getByTestId('post-attribute-clear-reviewer')).toBeInTheDocument();
        });

        test("the user picker's combobox is named after the field", () => {
            renderRow({
                field: userField(),
                value: makeValue({field_id: 'field_user', value: alice.id}),
            });

            expect(screen.getByRole('combobox', {name: 'Reviewer'})).toBeInTheDocument();
        });

        test("the multiuser picker's combobox is named after the field", () => {
            renderRow({
                field: userField({id: 'field_multiuser', name: 'reviewers', type: 'multiuser', attrs: {display_name: 'Reviewers'}}),
                value: makeValue({field_id: 'field_multiuser', value: [alice.id]}),
            });

            expect(screen.getByRole('combobox', {name: 'Reviewers'})).toBeInTheDocument();
        });

        test('a writable multiuser row renders every stored user', () => {
            renderRow({
                field: userField({id: 'field_multiuser', name: 'reviewers', type: 'multiuser', attrs: {display_name: 'Reviewers'}}),
                value: makeValue({field_id: 'field_multiuser', value: [alice.id, bob.id]}),
            });

            const control = screen.getByTestId('post-attribute-user-reviewers');
            expect(control).toHaveTextContent('alice');
            expect(control).toHaveTextContent('bob');
        });

        /*
         * Backspace removes a name from the control and writes nothing, so
         * another can be typed in its place; leaving the control writes what it
         * is left showing. The two halves are one gesture — the same bargain the
         * text control makes with its draft.
         */
        test('backspace empties a single user control without writing, and leaving it commits the empty value', async () => {
            const onChange = renderRow({
                field: userField(),
                value: makeValue({field_id: 'field_user', value: alice.id}),
            });

            const picker = screen.getByTestId('post-attribute-user-reviewer');
            expect(picker).toHaveTextContent('alice');

            await userEvent.click(screen.getByRole('combobox'));
            await userEvent.keyboard('{Backspace}');

            // * Verify the control is empty and ready for a search term, with
            // nothing written yet.
            expect(picker).not.toHaveTextContent('alice');
            expect(screen.getByText('Unassigned')).toBeInTheDocument();
            expect(onChange).not.toHaveBeenCalled();

            await userEvent.tab();

            // * Verify leaving wrote the removal, as the trash button would
            // have: an empty value rather than a deleted row.
            expect(onChange).toHaveBeenCalledTimes(1);
            expect(onChange).toHaveBeenCalledWith('field_user', '');
        });

        test('backspace on a multiuser control removes the last user without writing, and leaving it commits the rest', async () => {
            const onChange = renderRow({
                field: userField({id: 'field_multiuser', name: 'reviewers', type: 'multiuser', attrs: {display_name: 'Reviewers'}}),
                value: makeValue({field_id: 'field_multiuser', value: [alice.id, bob.id]}),
            });

            // The names the control is showing, rather than the whole picker:
            // react-select keeps a live region inside it that announces the
            // focused option, so the name just removed is still spoken there.
            const names = () => screen.getByTestId('post-attribute-user-reviewers').querySelector('.UserMultiSelector__value-container');

            await userEvent.click(screen.getByRole('combobox'));
            await userEvent.keyboard('{Backspace}');

            // * Verify only the last name went, and nothing was written.
            expect(names()).toHaveTextContent('alice');
            expect(names()).not.toHaveTextContent('bob');
            expect(onChange).not.toHaveBeenCalled();

            await userEvent.tab();

            expect(onChange).toHaveBeenCalledTimes(1);
            expect(onChange).toHaveBeenCalledWith('field_multiuser', [alice.id]);
        });

        // Nothing was edited, so there is nothing to write. Without this, every
        // pass over a picker on the way to another row would PATCH the post.
        test('leaving a user control that was not edited writes nothing', async () => {
            const onChange = renderRow({
                field: userField(),
                value: makeValue({field_id: 'field_user', value: alice.id}),
            });

            await userEvent.click(screen.getByRole('combobox'));
            await userEvent.tab();

            expect(onChange).not.toHaveBeenCalled();
        });

        test('an unset user row renders the picker with its placeholder and no trash button', () => {
            renderRow({field: userField(), value: undefined});

            expect(screen.getByTestId('post-attribute-user-reviewer')).toBeInTheDocument();
            expect(screen.getByText('Unassigned')).toBeInTheDocument();
            expect(screen.queryByTestId('post-attribute-clear-reviewer')).not.toBeInTheDocument();
        });

        test.each([
            ['user', 'reviewer', alice.id],
            ['multiuser', 'reviewers', [alice.id, bob.id]],
        ])('a writing %s row disables the picker and the trash button', (type, name, stored) => {
            renderRow({
                field: userField({id: `field_${type}`, name, type: type as FieldType, attrs: {display_name: name}}),
                value: makeValue({field_id: `field_${type}`, value: stored}),
                writing: true,
            });

            const picker = screen.getByTestId(`post-attribute-user-${name}`);
            expect(picker.querySelector('input')).toBeDisabled();
            expect(picker.querySelector('.UserMultiSelector__control--is-disabled')).toBeInTheDocument();
            expect(screen.getByTestId(`post-attribute-clear-${name}`)).toBeDisabled();
        });

        /*
         * Absence, not `disabled`. A locked row has no write to make,
         * so the picker and the trash button are omitted outright rather than
         * drawn as controls the user has to learn to ignore. The value is still
         * readable as text.
         */
        test.each([
            ['user', 'reviewer', alice.id, 'alice'],
            ['multiuser', 'reviewers', [alice.id, bob.id], 'alice and bob'],
        ])('a locked %s row renders the padlock, read-only text, no picker and no trash button', (type, name, stored, text) => {
            renderRow({
                field: userField({id: `field_${type}`, name, type: type as FieldType, attrs: {display_name: name}}),
                value: makeValue({field_id: `field_${type}`, value: stored}),
                canEdit: false,
            });

            expect(screen.queryByTestId(`post-attribute-user-${name}`)).not.toBeInTheDocument();
            expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
            expect(screen.queryByTestId(`post-attribute-clear-${name}`)).not.toBeInTheDocument();

            expect(screen.getByRole('img', {name: "You don't have permission to modify this attribute."})).toBeInTheDocument();
            expect(screen.getByTestId(`post-attribute-row-${name}`)).toHaveTextContent(text as string);
        });
    });
});
