// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act} from '@testing-library/react';

import type {UserPropertyField, UserPropertyFieldPatch} from '@mattermost/types/properties_user';
import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';
import {generateId} from 'mattermost-redux/utils/helpers';

import {renderHookWithContext, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import {
    isLinkedField,
    newPendingField,
    useUserPropertyFields,
    ValidationWarningNameInvalidCEL,
    ValidationWarningNameRequired,
    ValidationWarningNameTaken,
    ValidationWarningNameUnique,
    ValidationWarningOptionsRequired,
} from './user_properties_utils';

function getBaseState(): DeepPartial<GlobalState> {
    const currentUser = TestHelper.getUserMock();
    const otherUser = TestHelper.getUserMock();

    return {
        entities: {
            users: {
                currentUserId: currentUser.id,
                profiles: {
                    [currentUser.id]: currentUser,
                    [otherUser.id]: otherUser,
                },
            },
            general: {},
        },
    };
}

describe('useUserPropertyFields', () => {
    jest.useFakeTimers();
    const getFields = jest.spyOn(Client4, 'getCustomProfileAttributeFields');
    const patchField = jest.spyOn(Client4, 'patchCustomProfileAttributeField');
    const deleteField = jest.spyOn(Client4, 'deleteCustomProfileAttributeField');
    const createField = jest.spyOn(Client4, 'createCustomProfileAttributeField');

    const baseField: UserPropertyField = {
        id: 'test-id',
        name: 'test_field',
        type: 'text' as const,
        group_id: 'custom_profile_attributes',
        create_at: 1736541716295,
        delete_at: 0,
        update_at: 0,
        created_by: '',
        updated_by: '',
        target_id: '',
        target_type: '',
        object_type: '',
        attrs: {
            sort_order: 0,
            visibility: 'when_set' as const,
            value_type: '',
        },
    };

    const field0: UserPropertyField = {...baseField, id: 'test-id-0', name: 'test_attribute_0', attrs: {...baseField.attrs, sort_order: 0}};
    const field1: UserPropertyField = {...baseField, id: 'test-id-1', name: 'test_attribute_1', attrs: {...baseField.attrs, sort_order: 1}};
    const field2: UserPropertyField = {...baseField, id: 'test-id-2', name: 'test_attribute_2', attrs: {...baseField.attrs, sort_order: 2}};
    const field3: UserPropertyField = {...baseField, id: 'test-id-3', name: 'test_attribute_3', attrs: {...baseField.attrs, sort_order: 3}};

    getFields.mockResolvedValue([field0, field1, field2, field3]);

    it('should return a collection', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        const [fields1, read1] = result.current;
        expect(read1.loading).toBe(true);
        expect(read1.error).toBe(undefined);
        expect(getFields).toHaveBeenCalledTimes(1);
        expect(fields1.data).toEqual({});
        expect(fields1.order).toEqual([]);

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        const [fields2, read2] = result.current;
        expect(read2.loading).toBe(false);
        expect(read2.error).toBe(undefined);
        expect(fields2.data).toEqual({[field0.id]: field0, [field1.id]: field1, [field2.id]: field2, [field3.id]: field3});
        expect(fields2.order).toEqual([field0.id, field1.id, field2.id, field3.id]);
    });

    it('should successfully handle edits', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });
        const [fields2, , , ops2] = result.current;

        act(() => {
            ops2.update({...fields2.data[field1.id], name: 'changed_attribute_value'});
        });
        rerender();

        const [fields3, readIO3, pendingIO3] = result.current;
        expect(fields3.data[field1.id].name).toBe('changed_attribute_value');
        expect(pendingIO3.hasChanges).toBe(true);

        patchField.mockResolvedValue({...fields3.data[field1.id]});

        await act(async () => {
            const data = await pendingIO3.commit();
            if (data) {
                readIO3.setData(data);
            }
            jest.runAllTimers();
            rerender();
        });

        await waitFor(() => {
            const [, , pending] = result.current;
            expect(pending.saving).toBe(false);
        });

        expect(patchField).toHaveBeenCalledWith(field1.id, {
            type: 'text',
            name: 'changed_attribute_value',
            attrs: {sort_order: 1, value_type: '', visibility: 'when_set'},
        });

        const [fields4, , pendingIO4] = result.current;
        expect(pendingIO4.hasChanges).toBe(false);
        expect(pendingIO4.error).toBe(undefined);
        expect(fields4.data[field1.id].name).toBe('changed_attribute_value');
    });

    it('should successfully handle reordering', async () => {
        patchField.mockImplementation((id: string, patch: UserPropertyFieldPatch) =>
            Promise.resolve({...baseField, ...patch, id, update_at: Date.now()} as UserPropertyField),
        );

        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });
        const [fields2, , , ops2] = result.current;

        act(() => {
            ops2.reorder(fields2.data[field1.id], 0);
        });
        rerender();

        const [fields3, readIO3, pendingIO3] = result.current;

        // expect 2 changed fields to be in the correct order
        expect(fields3.data[field1.id]?.attrs?.sort_order).toBe(0);
        expect(fields3.data[field0.id]?.attrs?.sort_order).toBe(1);
        expect(pendingIO3.hasChanges).toBe(true);

        await act(async () => {
            const data = await pendingIO3.commit();
            if (data) {
                readIO3.setData(data);
            }
            jest.runAllTimers();
            rerender();
        });

        await waitFor(() => {
            const [, , pending] = result.current;
            expect(pending.saving).toBe(false);
        });

        expect(patchField).toHaveBeenCalledWith(field1.id, {
            type: 'text',
            name: 'test_attribute_1',
            attrs: {sort_order: 0, value_type: '', visibility: 'when_set'},
        });
        expect(patchField).toHaveBeenCalledWith(field0.id, {
            type: 'text',
            name: 'test_attribute_0',
            attrs: {sort_order: 1, value_type: '', visibility: 'when_set'},
        });

        const [fields4, , pendingIO4] = result.current;
        expect(pendingIO4.hasChanges).toBe(false);
        expect(pendingIO4.error).toBe(undefined);
        expect(fields4.order).toEqual([field1.id, field0.id, field2.id, field3.id]);
    });

    it('should successfully handle deletes', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });
        const [, , , ops2] = result.current;

        act(() => {
            ops2.delete(field1.id);
        });
        rerender();

        const [fields3, readIO3, pendingIO3] = result.current;
        expect(fields3.data[field1.id].delete_at).not.toBe(0);

        deleteField.mockResolvedValue({status: 'OK'});

        await act(async () => {
            const data = await pendingIO3.commit();
            if (data) {
                readIO3.setData(data);
            }
            jest.runAllTimers();
            rerender();
        });

        await waitFor(() => {
            const [, , pendingIO4] = result.current;
            expect(pendingIO4.saving).toBe(false);
        });

        expect(deleteField).toHaveBeenCalledWith(field1.id);

        const [fields4, , ,] = result.current;
        expect(fields4.data).not.toHaveProperty(field1.id);
        expect(fields4.order).not.toEqual(expect.arrayContaining([field1.id]));
    });

    it('should successfully handle creates', async () => {
        createField.mockImplementation((patch) => Promise.resolve({...baseField, ...patch, id: generateId()} as UserPropertyField));

        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });
        const [, , , ops2] = result.current;

        act(() => {
            ops2.create();
        });
        rerender();

        const [fields3, readIO3, pendingIO3] = result.current;
        const [createdId0] = [...fields3.order].splice(-1, 1);
        expect(fields3.data[createdId0].create_at).toBe(0);

        await act(async () => {
            const data = await pendingIO3.commit();
            if (data) {
                readIO3.setData(data);
            }
            jest.runAllTimers();
            rerender();
        });

        await waitFor(() => {
            const [, , pendingIO4] = result.current;
            expect(pendingIO4.saving).toBe(false);
        });

        expect(createField).toHaveBeenCalledWith({type: 'text', name: '', attrs: {sort_order: 4, value_type: '', visibility: 'when_set'}});

        const [fields4, , ,] = result.current;
        expect(Object.values(fields4.data)).toEqual(expect.arrayContaining([expect.objectContaining({name: ''})]));

        expect(fields4.order).toEqual(expect.arrayContaining(Object.keys(fields4.data)));
    });

    it('should validate name uniqueness', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[field0.id], name: 'test_attribute_1'});
        });
        rerender();

        const [fields, , pendingIO3] = result.current;
        expect(fields.data[field0.id].name).toBe('test_attribute_1');
        expect(pendingIO3.hasChanges).toBe(true);
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [field0.id]: {name: ValidationWarningNameUnique},
                [field1.id]: {name: ValidationWarningNameUnique},
            }),
        );
    });

    it('should validate names already taken', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;

            ops.update({...fields.data[field0.id], name: 'test_attribute_1'});
            ops.update({...fields.data[field1.id], name: 'Test_something_else'});
        });
        rerender();

        const [fields, , pendingIO] = result.current;
        expect(pendingIO.hasChanges).toBe(true);
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [field0.id]: {name: ValidationWarningNameTaken},
            }),
        );

        // no warning when conflict field is to be deleted
        act(() => {
            const [, , , ops] = result.current;
            ops.delete(field1.id);
        });
        rerender();

        const [fields2] = result.current;
        expect(fields2.warnings).toBeUndefined();
    });

    it('should validate name required', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;

            ops.update({...fields.data[field0.id], name: ''});
        });
        rerender();

        const [fields, , pendingIO] = result.current;
        expect(pendingIO.hasChanges).toBe(true);
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [field0.id]: {name: ValidationWarningNameRequired},
            }),
        );
    });

    it('should not warn options required for a select field whose option list was withheld', async () => {
        const withheldOptionsField: UserPropertyField = {
            ...baseField,
            id: 'test-id-withheld',
            name: 'test_attribute_withheld',
            type: 'select' as const,
            attrs: {...baseField.attrs, options: [], options_omitted: true},
        };
        getFields.mockResolvedValueOnce([withheldOptionsField]);

        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[withheldOptionsField.id], name: 'renamed_attribute_withheld'});
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings?.[withheldOptionsField.id]).toBeUndefined();
    });

    it('should warn options required for a select field with a genuinely empty option list', async () => {
        const emptyOptionsField: UserPropertyField = {
            ...baseField,
            id: 'test-id-empty-options',
            name: 'test_attribute_empty_options',
            type: 'select' as const,
        };
        getFields.mockResolvedValueOnce([emptyOptionsField]);

        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[emptyOptionsField.id], name: 'renamed_attribute_empty_options'});
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [emptyOptionsField.id]: {attrs: ValidationWarningOptionsRequired},
            }),
        );
    });

    it('should NOT trigger Required warning for a freshly-created untouched field', async () => {
        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [, , , ops] = result.current;
            ops.create();
        });
        rerender();

        const [fields] = result.current;
        const createdId = fields.order[fields.order.length - 1];

        expect(fields.data[createdId].create_at).toBe(0);
        expect(fields.data[createdId].name).toBe('');
        expect(fields.data[createdId].attrs?.display_name).toBeUndefined();
        expect(fields.warnings?.[createdId]).toBeUndefined();
    });

    it('should preserve required warning precedence when multiple names are empty', async () => {
        const {result, rerender} = renderHookWithContext(() => {
            return useUserPropertyFields();
        }, getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[field0.id], name: ''});
            ops.update({...fields.data[field1.id], name: ''});
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [field0.id]: {name: ValidationWarningNameRequired},
                [field1.id]: {name: ValidationWarningNameRequired},
            }),
        );
    });

    it('should flag CEL invalid name on new field', async () => {
        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [, , , ops] = result.current;
            ops.create({name: 'My Field'});
        });
        rerender();

        const [fields] = result.current;
        const createdId = fields.order[fields.order.length - 1];
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [createdId]: {name: ValidationWarningNameInvalidCEL},
            }),
        );
    });

    it('should flag reserved word name', async () => {
        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[field0.id], name: 'in'});
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [field0.id]: {name: ValidationWarningNameInvalidCEL},
            }),
        );
    });

    it('should NOT flag CEL error when name is unchanged (grandfather)', async () => {
        const legacyField = {...field0, name: 'My Legacy Field'};
        getFields.mockResolvedValueOnce([legacyField, field1, field2, field3]);

        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({
                ...fields.data[legacyField.id],
                attrs: {
                    ...fields.data[legacyField.id].attrs,
                    display_name: 'My Legacy Label',
                },
            });
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings?.[legacyField.id]?.name).not.toBe(ValidationWarningNameInvalidCEL);
    });

    it('should flag CEL error when renaming a legacy invalid-named field to another invalid name', async () => {
        const legacyField = {...field0, name: 'My Legacy Field'};
        getFields.mockResolvedValueOnce([legacyField, field1, field2, field3]);

        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[legacyField.id], name: '7invalid'});
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings).toEqual(
            expect.objectContaining({
                [legacyField.id]: {name: ValidationWarningNameInvalidCEL},
            }),
        );
    });

    it('should accept a valid rename of a legacy invalid-named field', async () => {
        const legacyField = {...field0, name: 'My Legacy Field'};
        getFields.mockResolvedValueOnce([legacyField, field1, field2, field3]);

        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [fields, , , ops] = result.current;
            ops.update({...fields.data[legacyField.id], name: 'my_legacy_field'});
        });
        rerender();

        const [fields] = result.current;
        expect(fields.warnings?.[legacyField.id]?.name).not.toBe(ValidationWarningNameInvalidCEL);
    });

    it('should use CEL-safe collision suffixes for created field names', async () => {
        const {result, rerender} = renderHookWithContext(() => useUserPropertyFields(), getBaseState());

        act(() => {
            jest.runAllTimers();
        });
        rerender();

        await waitFor(() => {
            const [, read] = result.current;
            expect(read.loading).toBe(false);
        });

        act(() => {
            const [, , , ops] = result.current;
            ops.create({name: 'Text'});
            ops.create({name: 'Text'});
        });
        rerender();

        const [fields] = result.current;
        const pendingNames = fields.order.slice(-2).map((id) => fields.data[id].name);
        expect(pendingNames).toEqual(['Text', 'Text_2']);
    });
});

describe('isLinkedField', () => {
    it('is true only when the field links to a template field', () => {
        expect(isLinkedField({})).toBe(false);
        expect(isLinkedField({linked_field_id: ''})).toBe(false);
        expect(isLinkedField({linked_field_id: 'template-field-id'})).toBe(true);
    });
});

describe('newPendingField', () => {
    // newPendingField doesn't strip the link, so a pending field keeps whatever
    // it was handed. That only reaches the collection, not the server: the
    // commit path sends name/type/attrs, and every linked field is created
    // directly via Client4.createPropertyField (classification_markings/utils).
    // Dropping the link is specific to duplication and lives in the dot menu's
    // handleDuplicate — see user_properties_dot_menu.test.tsx.
    it('keeps an explicitly requested template link', () => {
        const pending = newPendingField({
            name: 'clearance',
            type: 'rank',
            linked_field_id: 'template-field-id',
        } as UserPropertyFieldPatch & Pick<UserPropertyField, 'name'>);

        expect(pending.linked_field_id).toBe('template-field-id');
        expect(isLinkedField(pending)).toBe(true);
    });
});
