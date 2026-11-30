// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {PropertyFieldOption} from '@mattermost/types/properties';
import type {BoardsPropertyField, BoardsPropertyFieldOption} from '@mattermost/types/properties_board';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {resolveOptionChipColors} from 'utils/property_option_colors';

import {
    isPendingId,
    ValidationWarningOptionsUnique,
    ValidationWarningPrefixInvalid,
    ValidationWarningPrefixRequired,
    ValidationWarningPrefixTaken,
} from './board_attributes_utils';
import BoardAttributesValues from './board_attributes_values';

function makeField(overrides: Partial<BoardsPropertyField> = {}): BoardsPropertyField {
    return {
        id: 'field-1',
        name: 'Status',
        type: 'select',
        group_id: 'boards',
        object_type: 'post',
        create_at: 1700000000000,
        delete_at: 0,
        update_at: 1700000000000,
        created_by: '',
        updated_by: '',
        target_id: '',
        target_type: 'system',
        attrs: {
            sort_order: 0,
            options: [],
        },
        ...overrides,
    } as BoardsPropertyField;
}

describe('BoardAttributesValues', () => {
    // The chips read 1.07-1.56:1 in Onyx before this: the background is an opaque
    // pastel from the palette while the label inherited `var(--center-channel-color)`,
    // which is near-white in a dark theme. The foreground now comes from the same
    // resolver as the post chip, derived from the background, so it holds in every
    // theme.
    describe('option chip colours', () => {
        const chipShell = (optionId: string) => screen.getByTestId(`property-option-chip-${optionId}`).closest('span[style]');

        it('sets a derived foreground alongside the background, not a theme variable', () => {
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [{id: 'opt-1', name: 'Secret', color: 'red'}],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            expect(chipShell('opt-1')).toHaveStyle(resolveOptionChipColors('red'));
            expect(chipShell('opt-1')).toHaveStyle({backgroundColor: '#f3a4a0', color: '#000000'});
        });

        it('colours the readonly chips of a protected field the same way', () => {
            const field = makeField({
                protected: true,
                attrs: {
                    sort_order: 0,
                    options: [{id: 'opt-1', name: 'Secret', color: 'blue'}],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            expect(chipShell('opt-1')).toHaveStyle(resolveOptionChipColors('blue'));
        });

        // An option created in the console carries no colour until one is picked.
        // `normalizeColor` is the boards-side policy for that, and it must still
        // run so the chip, the drag preview and the menu's selected state agree.
        it('falls back to the palette default for an option with no colour', () => {
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [{id: 'opt-1', name: 'Untitled'}],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            expect(chipShell('opt-1')).toHaveStyle(resolveOptionChipColors('default'));
        });
    });

    it('renders an em-dash placeholder for user-typed fields (no options to manage)', () => {
        const field = makeField({type: 'user', attrs: {sort_order: 0}});
        renderWithContext(
            <BoardAttributesValues
                field={field}
                updateField={jest.fn()}
            />,
        );

        // Em-dash is rendered when field type doesn't support options
        expect(screen.getByText('—')).toBeInTheDocument();
    });

    it('renders an em-dash placeholder for text-typed fields', () => {
        const field = makeField({type: 'text', attrs: {sort_order: 0}});
        renderWithContext(
            <BoardAttributesValues
                field={field}
                updateField={jest.fn()}
            />,
        );

        expect(screen.getByText('—')).toBeInTheDocument();
    });

    describe('protected (system) select fields', () => {
        const protectedField = makeField({
            protected: true,
            attrs: {
                sort_order: 0,
                options: [
                    {id: 'opt-1', name: 'Todo'},
                    {id: 'opt-2', name: 'In Progress'},
                    {id: 'opt-3', name: 'Complete'},
                ],
            },
        });

        it('renders a read-only chip per option', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={protectedField}
                    updateField={jest.fn()}
                />,
            );

            const readonly = screen.getByTestId('property-values-readonly');
            expect(readonly).toBeInTheDocument();
            expect(readonly).toHaveTextContent('Todo');
            expect(readonly).toHaveTextContent('In Progress');
            expect(readonly).toHaveTextContent('Complete');
        });

        it('does NOT render the editable container or Add button', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={protectedField}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.queryByTestId('property-values-input')).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: /add value/i})).not.toBeInTheDocument();
        });
    });

    describe('editable select fields', () => {
        it('renders an editable container with one chip per option', () => {
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [
                        {id: 'opt-a', name: 'Low'},
                        {id: 'opt-b', name: 'High'},
                    ],
                },
            });
            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            const container = screen.getByTestId('property-values-input');
            expect(container).toBeInTheDocument();
            expect(container).toHaveTextContent('Low');
            expect(container).toHaveTextContent('High');
        });

        it('renders an Add button when editable', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={makeField()}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.getByRole('button', {name: /add value/i})).toBeInTheDocument();
        });

        it('appends a new option with a pending id when Add is clicked', async () => {
            const updateField = jest.fn();
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [{id: 'existing', name: 'Existing'}],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.click(screen.getByRole('button', {name: /add value/i}));

            expect(updateField).toHaveBeenCalledTimes(1);
            const next = updateField.mock.calls[0][0] as BoardsPropertyField;
            const options = next.attrs.options ?? [];
            expect(options).toHaveLength(2);

            // Existing option is preserved
            expect(options[0]).toEqual({id: 'existing', name: 'Existing'});

            // New option got a pending id (not '', not a duplicate of the existing id)
            const added = options[1];
            expect(isPendingId(added.id)).toBe(true);
            expect(added.id).not.toBe('');
            expect(added.id).not.toBe('existing');
        });

        it('generates a unique default name for new options that does not collide with siblings', async () => {
            const updateField = jest.fn();
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [
                        {id: '1', name: 'Option 1'},
                        {id: '2', name: 'Option 2'},
                    ],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.click(screen.getByRole('button', {name: /add value/i}));

            const next = updateField.mock.calls[0][0] as BoardsPropertyField;
            const added = (next.attrs.options ?? []).at(-1) as PropertyFieldOption;

            // First "Option 1" / "Option 2" are taken; the next one available is "Option 3"
            expect(added.name).toBe('Option 3');
        });

        it('renders chips with stable data-flip-key attributes (used by FLIP animation)', () => {
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [
                        {id: 'opt-a', name: 'A'},
                        {id: 'opt-b', name: 'B'},
                    ],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            const container = screen.getByTestId('property-values-input');

            // Two chips, each with a data-flip-key matching its option id
            expect(container.querySelector('[data-flip-key="opt-a"]')).toBeInTheDocument();
            expect(container.querySelector('[data-flip-key="opt-b"]')).toBeInTheDocument();
        });

        it('renders the unique-options validation warning when passed via the warning prop', () => {
            const field = makeField({
                attrs: {
                    sort_order: 0,
                    options: [
                        {id: '1', name: 'Same'},
                        {id: '2', name: 'Same'},
                    ],
                },
            });

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                    warning={ValidationWarningOptionsUnique}
                />,
            );

            // The exact copy comes from i18n; just confirm the warning surface renders
            // by checking that container holds something beyond the chips.
            expect(screen.getByTestId('property-values-input')).toBeInTheDocument();

            // Look for the warning text via its i18n default (matches the component)
            expect(screen.getByText(/values must be unique/i)).toBeInTheDocument();
        });
    });

    describe('EditableChip interactions', () => {
        const makeFieldWithOptions = (options: BoardsPropertyFieldOption[]) =>
            makeField({attrs: {sort_order: 0, options}});

        it('removes the option when the chip X button is clicked', async () => {
            const updateField = jest.fn();
            const field = makeFieldWithOptions([
                {id: 'opt-1', name: 'Low'},
                {id: 'opt-2', name: 'High'},
            ]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.click(screen.getByTestId('property-option-delete-opt-1'));

            expect(updateField).toHaveBeenCalledTimes(1);
            const next = updateField.mock.calls[0][0] as BoardsPropertyField;
            expect(next.attrs.options).toEqual([{id: 'opt-2', name: 'High'}]);
        });

        it('does NOT render the X button when only one option remains (cannot delete the last value)', () => {
            const field = makeFieldWithOptions([{id: 'only', name: 'Only'}]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.queryByTestId('property-option-delete-only')).not.toBeInTheDocument();
        });

        it('commits a renamed option when the rename input is blurred', async () => {
            const updateField = jest.fn();
            const field = makeFieldWithOptions([
                {id: 'opt-1', name: 'Old name'},
                {id: 'opt-2', name: 'Other'},
            ]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            // Open the chip's edit menu
            await userEvent.click(screen.getByTestId('property-option-chip-opt-1'));

            // The rename input is autofocused; clear and type a new name
            const input = screen.getByPlaceholderText(/option name/i) as HTMLInputElement;
            await userEvent.clear(input);
            await userEvent.type(input, 'New name');

            // `await userEvent.tab()` blurs through the userEvent queue so React's
            // onBlur-driven commit flushes deterministically; an imperative .blur()
            // bypasses the queue and would only pass by microtask-timing luck.
            await userEvent.tab();

            await waitFor(() => expect(updateField).toHaveBeenCalledTimes(1));
            const next = updateField.mock.calls[0][0] as BoardsPropertyField;
            expect(next.attrs.options).toEqual([
                {id: 'opt-1', name: 'New name'},
                {id: 'opt-2', name: 'Other'},
            ]);
        });

        it('does NOT commit when the rename leaves the name empty', async () => {
            const updateField = jest.fn();
            const field = makeFieldWithOptions([
                {id: 'opt-1', name: 'Keep me'},
                {id: 'opt-2', name: 'Other'},
            ]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.click(screen.getByTestId('property-option-chip-opt-1'));

            const input = screen.getByPlaceholderText(/option name/i) as HTMLInputElement;
            await userEvent.clear(input);
            await userEvent.tab();

            // Empty rename is a no-op — the collection isn't updated. Wait a
            // microtask to be sure no late-flush commit slips through.
            await new Promise((resolve) => setTimeout(resolve, 0));
            expect(updateField).not.toHaveBeenCalled();
        });

        it('does NOT commit when the new name equals the original (after trimming)', async () => {
            const updateField = jest.fn();
            const field = makeFieldWithOptions([
                {id: 'opt-1', name: 'Same'},
                {id: 'opt-2', name: 'Other'},
            ]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.click(screen.getByTestId('property-option-chip-opt-1'));

            const input = screen.getByPlaceholderText(/option name/i) as HTMLInputElement;

            // Replace value with padded original — commitRename trims and compares.
            await userEvent.clear(input);
            await userEvent.type(input, '  Same  ');
            await userEvent.tab();

            await new Promise((resolve) => setTimeout(resolve, 0));
            expect(updateField).not.toHaveBeenCalled();
        });

        it('surfaces the live in-menu duplicate-name warning when typing a name already taken by a sibling', async () => {
            const field = makeFieldWithOptions([
                {id: 'opt-1', name: 'Alpha'},
                {id: 'opt-2', name: 'Beta'},
            ]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={jest.fn()}
                />,
            );

            await userEvent.click(screen.getByTestId('property-option-chip-opt-1'));

            const input = screen.getByPlaceholderText(/option name/i) as HTMLInputElement;
            await userEvent.clear(input);
            await userEvent.type(input, 'Beta');

            // Live warning surfaces in the menu (RenameError role=alert)
            expect(screen.getByText(/a value with this name already exists/i)).toBeInTheDocument();
            expect(input).toHaveAttribute('aria-invalid', 'true');
        });

        it('updates the option color when a color picker item is selected', async () => {
            const updateField = jest.fn();
            const field = makeFieldWithOptions([
                {id: 'opt-1', name: 'Tagged'},
                {id: 'opt-2', name: 'Other'},
            ]);

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.click(screen.getByTestId('property-option-chip-opt-1'));

            // Color picker items are role=menuitemradio (so onClick fires immediately).
            // Pick a non-default color and verify the new attrs.options carries it.
            await userEvent.click(screen.getByRole('menuitemradio', {name: /blue/i}));

            // Exactly one updateField call — guards against false positives
            // where an unrelated earlier flush would satisfy `toHaveBeenCalled()`.
            expect(updateField).toHaveBeenCalledTimes(1);
            const lastCall = updateField.mock.calls[0][0] as BoardsPropertyField;
            const updatedOption = (lastCall.attrs.options ?? []).find((o) => o.id === 'opt-1');
            expect(updatedOption?.color).toBe('blue');
        });
    });

    describe('key fields', () => {
        const keyField = (overrides: Partial<BoardsPropertyField> = {}) => makeField({
            type: 'key',
            attrs: {sort_order: 0, prefix: ''},
            ...overrides,
        });

        it('renders a prefix input instead of the placeholder dash', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={keyField()}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.getByRole('textbox', {name: 'Prefix'})).toHaveValue('');
            expect(screen.queryByText('—')).not.toBeInTheDocument();
            expect(screen.queryByTestId('board-attribute-key-preview')).not.toBeInTheDocument();
        });

        it('uppercases and strips characters outside A-Z and 0-9 as the user types', async () => {
            const updateField = jest.fn();
            const field = keyField();

            renderWithContext(
                <BoardAttributesValues
                    field={field}
                    updateField={updateField}
                />,
            );

            await userEvent.type(screen.getByRole('textbox', {name: 'Prefix'}), 'm-m 1');

            expect(updateField).toHaveBeenLastCalledWith({...field, attrs: {...field.attrs, prefix: '1'}});
            expect(updateField.mock.calls.map(([f]) => f.attrs.prefix)).toEqual(['M', '', 'M', '', '1']);
        });

        it('uppercases pasted text and enforces the maximum length', async () => {
            const updateField = jest.fn();

            renderWithContext(
                <BoardAttributesValues
                    field={keyField()}
                    updateField={updateField}
                />,
            );

            const input = screen.getByRole('textbox', {name: 'Prefix'});
            expect(input).toHaveAttribute('maxlength', '10');

            await userEvent.click(input);
            await userEvent.paste('ab-cd');

            expect(updateField).toHaveBeenLastCalledWith(expect.objectContaining({
                attrs: expect.objectContaining({prefix: 'ABCD'}),
            }));
        });

        it('shows a preview of the first key once a prefix is set', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={keyField({attrs: {sort_order: 0, prefix: 'MM'}})}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.getByRole('textbox', {name: 'Prefix'})).toHaveValue('MM');
            expect(screen.getByTestId('board-attribute-key-preview')).toHaveTextContent('MM-1');
        });

        it('is read-only for a field flagged for delete', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={keyField({attrs: {sort_order: 0, prefix: 'MM'}, delete_at: 1700000099999})}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.getByRole('textbox', {name: 'Prefix'})).toBeDisabled();
        });

        it('is read-only for a protected field', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={keyField({attrs: {sort_order: 0, prefix: 'MM'}, protected: true})}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.getByRole('textbox', {name: 'Prefix'})).toBeDisabled();
        });

        it.each([
            [ValidationWarningPrefixRequired, /please enter a prefix/i],
            [ValidationWarningPrefixInvalid, /must start with a letter/i],
            [ValidationWarningPrefixTaken, /already used by another key attribute/i],
        ])('shows the %s warning', (warning, text) => {
            renderWithContext(
                <BoardAttributesValues
                    field={keyField()}
                    updateField={jest.fn()}
                    warning={warning}
                />,
            );

            expect(screen.getByText(text)).toBeInTheDocument();
            const input = screen.getByRole('textbox', {name: 'Prefix'});
            expect(input).toBeInvalid();
            expect(input).toHaveAccessibleDescription(expect.stringMatching(text));
            expect(input).toHaveAttribute('aria-describedby', `board-attribute-prefix-warning-${keyField().id}`);
        });

        it('does not set aria-describedby on the prefix input without a warning', () => {
            renderWithContext(
                <BoardAttributesValues
                    field={keyField()}
                    updateField={jest.fn()}
                />,
            );

            expect(screen.getByRole('textbox', {name: 'Prefix'})).not.toHaveAttribute('aria-describedby');
        });
    });
});
