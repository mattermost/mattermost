// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyField, PropertyValue} from '@mattermost/types/properties';
import type {GlobalState} from '@mattermost/types/store';
import type {DeepPartial} from '@mattermost/types/utilities';

import deepFreeze from 'mattermost-redux/utils/deep_freeze';

import {
    getPropertyFieldsForObjectTypeAndGroup,
    makeGetPropertyFieldsForObjectTypeAndGroup,
    getPropertyFieldById,
    getPropertyFieldsByIds,
    getPropertyGroupById,
    getPropertyGroupByName,
    makeGetPropertyValuesForTarget,
    getPropertyValueForTargetField,
    getPropertyValuesForTargetByFieldIds,
    getPropertyValuesForField,
    getChannelAttributeFields,
    getChannelLabelFields,
    getUnlinkedSystemFieldsForGroup,
    makeGetResolvedChannelAttributes,
    makeGetPostAttributeFields,
    arePropertyValuesLoadedForTarget,
} from './properties';

function makeField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'field-1',
        group_id: 'group-1',
        name: 'test',
        type: 'text',
        target_id: '',
        target_type: '',
        object_type: 'post',
        create_at: 1000,
        update_at: 1000,
        delete_at: 0,
        created_by: 'user-1',
        updated_by: 'user-1',
        ...overrides,
    };
}

function makeValue(overrides: Partial<PropertyValue<unknown>> = {}): PropertyValue<unknown> {
    return {
        id: 'value-1',
        target_id: 'target-1',
        target_type: 'post',
        group_id: 'group-1',
        field_id: 'field-1',
        value: 'test',
        create_at: 1000,
        update_at: 1000,
        delete_at: 0,
        created_by: 'user-1',
        updated_by: 'user-1',
        ...overrides,
    };
}

describe('Field selectors', () => {
    describe('getPropertyFieldsForObjectTypeAndGroup', () => {
        test('returns fields for exact match', () => {
            const field1 = makeField({id: 'f1'});
            const field2 = makeField({id: 'f2'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {
                            byObjectType: {
                                post: {
                                    'group-1': {f1: field1, f2: field2},
                                },
                            },
                            byId: {f1: field1, f2: field2},
                        },
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = getPropertyFieldsForObjectTypeAndGroup(state as GlobalState, 'post', 'group-1');
            expect(result).toHaveLength(2);
            expect(result).toContain(field1);
            expect(result).toContain(field2);
        });

        test('returns empty array for unknown object type', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyFieldsForObjectTypeAndGroup(state as GlobalState, 'unknown', 'g1')).toEqual([]);
        });

        test('returns empty array for unknown group', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {
                            byObjectType: {post: {}},
                            byId: {},
                        },
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyFieldsForObjectTypeAndGroup(state as GlobalState, 'post', 'unknown')).toEqual([]);
        });
    });

    describe('makeGetPropertyFieldsForObjectTypeAndGroup', () => {
        test('keeps a stable array when two instances read different object types', () => {
            const postField = makeField({id: 'f1', object_type: 'post'});
            const userField = makeField({id: 'f2', object_type: 'user'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {
                            byObjectType: {
                                post: {'group-1': {f1: postField}},
                                user: {'group-1': {f2: userField}},
                            },
                            byId: {f1: postField, f2: userField},
                        },
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const getPostFields = makeGetPropertyFieldsForObjectTypeAndGroup();
            const getUserFields = makeGetPropertyFieldsForObjectTypeAndGroup();

            const firstPost = getPostFields(state as GlobalState, 'post', 'group-1');
            const firstUser = getUserFields(state as GlobalState, 'user', 'group-1');
            expect(getPostFields(state as GlobalState, 'post', 'group-1')).toBe(firstPost);
            expect(getUserFields(state as GlobalState, 'user', 'group-1')).toBe(firstUser);
        });
    });

    describe('getPropertyFieldById', () => {
        test('returns the field for a known ID', () => {
            const field = makeField({id: 'f1'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {f1: field}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyFieldById(state as GlobalState, 'f1')).toBe(field);
        });

        test('returns undefined for an unknown ID', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyFieldById(state as GlobalState, 'unknown')).toBeUndefined();
        });
    });

    describe('getPropertyFieldsByIds', () => {
        test('returns all matching fields, preserving order', () => {
            const field1 = makeField({id: 'f1'});
            const field2 = makeField({id: 'f2'});
            const field3 = makeField({id: 'f3'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {f1: field1, f2: field2, f3: field3}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = getPropertyFieldsByIds(state as GlobalState, ['f3', 'f1', 'f2']);
            expect(result).toEqual([field3, field1, field2]);
        });

        test('skips unknown IDs without error', () => {
            const field1 = makeField({id: 'f1'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {f1: field1}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = getPropertyFieldsByIds(state as GlobalState, ['f1', 'unknown']);
            expect(result).toEqual([field1]);
        });

        test('returns empty array when no IDs match', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyFieldsByIds(state as GlobalState, ['a', 'b'])).toEqual([]);
        });
    });
});

describe('Value selectors', () => {
    describe('getPropertyValuesForTarget', () => {
        test('returns all values as an array for a known target', () => {
            const val1 = makeValue({id: 'v1', field_id: 'f1'});
            const val2 = makeValue({id: 'v2', field_id: 'f2'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {
                            byTargetId: {'target-1': {f1: val1, f2: val2}},
                            byFieldId: {},
                        },
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = makeGetPropertyValuesForTarget()(state as GlobalState, 'target-1');
            expect(result).toHaveLength(2);
            expect(result).toContain(val1);
            expect(result).toContain(val2);
        });

        test('returns empty array for unknown target', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(makeGetPropertyValuesForTarget()(state as GlobalState, 'unknown')).toEqual([]);
        });
    });

    describe('getPropertyValueForTargetField', () => {
        test('returns value for known target+field', () => {
            const val = makeValue({id: 'v1', target_id: 't1', field_id: 'f1'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {
                            byTargetId: {t1: {f1: val}},
                            byFieldId: {},
                        },
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyValueForTargetField(state as GlobalState, 't1', 'f1')).toBe(val);
        });

        test('returns undefined for unknown target or field', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyValueForTargetField(state as GlobalState, 'unknown', 'f1')).toBeUndefined();
            expect(getPropertyValueForTargetField(state as GlobalState, 't1', 'unknown')).toBeUndefined();
        });
    });

    describe('getPropertyValuesForTargetByFieldIds', () => {
        test('returns matching values preserving fieldIds order', () => {
            const val1 = makeValue({id: 'v1', field_id: 'f1'});
            const val2 = makeValue({id: 'v2', field_id: 'f2'});
            const val3 = makeValue({id: 'v3', field_id: 'f3'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {
                            byTargetId: {t1: {f1: val1, f2: val2, f3: val3}},
                            byFieldId: {},
                        },
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = getPropertyValuesForTargetByFieldIds(state as GlobalState, 't1', ['f3', 'f1']);
            expect(result).toEqual([val3, val1]);
        });

        test('skips unknown fieldIds', () => {
            const val1 = makeValue({id: 'v1', field_id: 'f1'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {
                            byTargetId: {t1: {f1: val1}},
                            byFieldId: {},
                        },
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = getPropertyValuesForTargetByFieldIds(state as GlobalState, 't1', ['f1', 'unknown']);
            expect(result).toEqual([val1]);
        });

        test('returns empty array for unknown target', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyValuesForTargetByFieldIds(state as GlobalState, 'unknown', ['f1'])).toEqual([]);
        });
    });

    describe('getPropertyValuesForField', () => {
        test('returns all values as an array for a known field across all targets', () => {
            const val1 = makeValue({id: 'v1', target_id: 't1'});
            const val2 = makeValue({id: 'v2', target_id: 't2'});
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {
                            byTargetId: {},
                            byFieldId: {'field-1': {t1: val1, t2: val2}},
                        },
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            const result = getPropertyValuesForField(state as GlobalState, 'field-1');
            expect(result).toHaveLength(2);
            expect(result).toContain(val1);
            expect(result).toContain(val2);
        });

        test('returns empty array for unknown field', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyValuesForField(state as GlobalState, 'unknown')).toEqual([]);
        });
    });
});

describe('Group selectors', () => {
    describe('getPropertyGroupById', () => {
        test('returns group for known ID', () => {
            const group = {id: 'g1', name: 'test'};
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {g1: group}, byName: {test: group}},
                    },
                },
            };

            expect(getPropertyGroupById(state as GlobalState, 'g1')).toBe(group);
        });

        test('returns undefined for unknown ID', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyGroupById(state as GlobalState, 'unknown')).toBeUndefined();
        });
    });

    describe('getPropertyGroupByName', () => {
        test('returns group for known name', () => {
            const group = {id: 'g1', name: 'test'};
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {g1: group}, byName: {test: group}},
                    },
                },
            };

            expect(getPropertyGroupByName(state as GlobalState, 'test')).toBe(group);
        });

        test('returns undefined for unknown name', () => {
            const state: DeepPartial<GlobalState> = {
                entities: {
                    properties: {
                        fields: {byObjectType: {}, byId: {}},
                        values: {byTargetId: {}, byFieldId: {}},
                        groups: {byId: {}, byName: {}},
                    },
                },
            };

            expect(getPropertyGroupByName(state as GlobalState, 'unknown')).toBeUndefined();
        });
    });
});

const GROUP_ID = 'group_access_control';
const CHANNEL_ID = 'channel1';

function attrField(overrides: Partial<PropertyField> & {id: string}): PropertyField {
    return {
        group_id: GROUP_ID,
        name: overrides.id,
        type: 'select',
        target_id: '',
        target_type: 'system',
        object_type: 'channel',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        ...overrides,
    };
}

function attrValue(fieldId: string, raw: unknown, targetId = CHANNEL_ID): PropertyValue<unknown> {
    return {
        id: `value_${fieldId}`,
        target_id: targetId,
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

function makeAttrState(fields: PropertyField[], values: Array<PropertyValue<unknown>> = [], groupLoaded = true): GlobalState {
    const byTargetId: Record<string, Record<string, PropertyValue<unknown>>> = {};
    for (const v of values) {
        byTargetId[v.target_id] = {...byTargetId[v.target_id], [v.field_id]: v};
    }

    return deepFreeze({
        entities: {
            properties: {
                groups: groupLoaded
                    ? {
                          byId: {[GROUP_ID]: {id: GROUP_ID, name: 'access_control'}},
                          byName: {access_control: {id: GROUP_ID, name: 'access_control'}},
                      }
                    : {byId: {}, byName: {}},
                fields: {
                    byId: Object.fromEntries(fields.map((f) => [f.id, f])),
                    byObjectType: {
                        channel: {
                            [GROUP_ID]: Object.fromEntries(fields.map((f) => [f.id, f])),
                        },
                    },
                },
                values: {byTargetId, byFieldId: {}},
            },
        },
    }) as unknown as GlobalState;
}

describe('getChannelAttributeFields', () => {
    // Reachable in practice, not just in theory: a websocket field event populates
    // byObjectType on its own, and only fetchPropertyFields carries the group name,
    // so the fields can be in the store with nothing able to read them. That is why
    // useChannelAttributes tracks the fetch outcome instead of inferring it here.
    test('returns nothing while the group name has not resolved to an id', () => {
        const state = makeAttrState([attrField({id: 'a'})], [], false);
        expect(getChannelAttributeFields(state)).toEqual([]);
    });

    test('orders by sort_order, unranked fields last', () => {
        const state = makeAttrState([
            attrField({id: 'third', attrs: {sort_order: 30}}),
            attrField({id: 'first', attrs: {sort_order: 10}}),
            attrField({id: 'unranked_b', create_at: 5}),
            attrField({id: 'second', attrs: {sort_order: 20}}),
            attrField({id: 'unranked_a', create_at: 9}),
        ]);

        expect(getChannelAttributeFields(state).map((f) => f.id)).toEqual(['first', 'second', 'third', 'unranked_a', 'unranked_b']);
    });

    // Order is what a viewer is told to read, so it has to be a property of the
    // configuration alone. Breaking ties on create_at would let two servers
    // restored from one export disagree.
    test('breaks sort_order ties on field name, not creation time', () => {
        const state = makeAttrState([
            attrField({id: 'zulu', name: 'zulu', attrs: {sort_order: 10}, create_at: 1}),
            attrField({id: 'alpha', name: 'alpha', attrs: {sort_order: 10}, create_at: 9}),
        ]);

        expect(getChannelAttributeFields(state).map((f) => f.id)).toEqual(['alpha', 'zulu']);
    });

    test('omits a deleted field, which must not be offered for assignment', () => {
        const state = makeAttrState([attrField({id: 'live'}), attrField({id: 'gone', delete_at: 12345})]);

        expect(getChannelAttributeFields(state).map((f) => f.id)).toEqual(['live']);
    });
});

function makeUnlinkedFieldsState(fields: PropertyField[]): GlobalState {
    const byObjectType: Record<string, Record<string, Record<string, PropertyField>>> = {};
    for (const field of fields) {
        byObjectType[field.object_type] = {
            ...byObjectType[field.object_type],
            [GROUP_ID]: {
                ...byObjectType[field.object_type]?.[GROUP_ID],
                [field.id]: field,
            },
        };
    }

    return deepFreeze({
        entities: {
            properties: {
                groups: {byId: {}, byName: {}},
                fields: {
                    byId: Object.fromEntries(fields.map((f) => [f.id, f])),
                    byObjectType,
                },
                values: {byTargetId: {}, byFieldId: {}},
            },
        },
    }) as unknown as GlobalState;
}

describe('getUnlinkedSystemFieldsForGroup', () => {
    test('returns fields from all three object types in one list', () => {
        const state = makeUnlinkedFieldsState([
            attrField({id: 'u1', object_type: 'user'}),
            attrField({id: 'c1', object_type: 'channel'}),
            attrField({id: 'p1', object_type: 'post'}),
        ]);

        expect(
            getUnlinkedSystemFieldsForGroup(state, GROUP_ID)
                .map((f) => f.id)
                .sort(),
        ).toEqual(['c1', 'p1', 'u1']);
    });

    test('excludes a field with linked_field_id set', () => {
        const state = makeUnlinkedFieldsState([
            attrField({id: 'linked', object_type: 'user', linked_field_id: 'template1'}),
            attrField({id: 'standalone', object_type: 'user'}),
        ]);

        expect(getUnlinkedSystemFieldsForGroup(state, GROUP_ID).map((f) => f.id)).toEqual(['standalone']);
    });

    test('excludes a deleted field', () => {
        const state = makeUnlinkedFieldsState([attrField({id: 'live', object_type: 'user'}), attrField({id: 'gone', object_type: 'user', delete_at: 12345})]);

        expect(getUnlinkedSystemFieldsForGroup(state, GROUP_ID).map((f) => f.id)).toEqual(['live']);
    });

    test('excludes a field whose target_type is not system', () => {
        const state = makeUnlinkedFieldsState([
            attrField({id: 'system_field', object_type: 'user'}),
            attrField({id: 'other_target', object_type: 'user', target_type: 'other'}),
        ]);

        expect(getUnlinkedSystemFieldsForGroup(state, GROUP_ID).map((f) => f.id)).toEqual(['system_field']);
    });

    test('excludes a template-object-type field in the same group', () => {
        const state = makeUnlinkedFieldsState([attrField({id: 'template1', object_type: 'template'}), attrField({id: 'user1', object_type: 'user'})]);

        expect(getUnlinkedSystemFieldsForGroup(state, GROUP_ID).map((f) => f.id)).toEqual(['user1']);
    });

    test('returns the identical array reference across calls against an unchanged state', () => {
        const state = makeUnlinkedFieldsState([attrField({id: 'u1', object_type: 'user'})]);

        expect(getUnlinkedSystemFieldsForGroup(state, GROUP_ID)).toBe(getUnlinkedSystemFieldsForGroup(state, GROUP_ID));
    });
});

describe('getChannelLabelFields', () => {
    test('keeps only fields designated for a label surface', () => {
        const state = makeAttrState([
            attrField({id: 'header', attrs: {actions: ['display_label_header']}}),
            attrField({id: 'info', attrs: {actions: ['display_label_info']}}),
            attrField({id: 'banner_only', attrs: {actions: ['display_banner_top']}}),
            attrField({id: 'no_actions'}),
        ]);

        expect(getChannelLabelFields(state).map((f) => f.id)).toEqual(['header', 'info']);
    });
});

describe('makeGetResolvedChannelAttributes', () => {
    const options = [
        {id: 'opt_a', name: 'AURORA'},
        {id: 'opt_b', name: 'NOFORN'},
    ];

    let getResolvedChannelAttributes: ReturnType<typeof makeGetResolvedChannelAttributes>;

    beforeEach(() => {
        getResolvedChannelAttributes = makeGetResolvedChannelAttributes();
    });

    test('resolves a select value to its option name', () => {
        const state = makeAttrState([attrField({id: 'program', attrs: {options}})], [attrValue('program', 'opt_a')]);

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.option?.name).toBe('AURORA');
        expect(resolved.displayValue).toBe('AURORA');
    });

    test('treats null and empty string as unset', () => {
        const state = makeAttrState(
            [attrField({id: 'program', attrs: {options}}), attrField({id: 'note', type: 'text'})],
            [attrValue('program', null), attrValue('note', '')],
        );

        expect(getResolvedChannelAttributes(state, CHANNEL_ID).map((a) => a.displayValue)).toEqual(['', '']);
    });

    test('includes fields with no value at all, as unset', () => {
        const state = makeAttrState([attrField({id: 'program', attrs: {options}})]);

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.value).toBeUndefined();
        expect(resolved.displayValue).toBe('');
    });

    test('joins multiselect values in option order of the stored array', () => {
        const state = makeAttrState([attrField({id: 'caveats', type: 'multiselect', attrs: {options}})], [attrValue('caveats', ['opt_b', 'opt_a'])]);

        expect(getResolvedChannelAttributes(state, CHANNEL_ID)[0].displayValue).toBe('NOFORN, AURORA');
    });

    test('falls back to the raw value when the option no longer exists', () => {
        // A deleted option would otherwise silently drop the marking. Showing the
        // raw id is wrong but visible, which is the safer failure here.
        const state = makeAttrState([attrField({id: 'program', attrs: {options}})], [attrValue('program', 'opt_deleted')]);

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.option).toBeUndefined();
        expect(resolved.displayValue).toBe('opt_deleted');
        expect(resolved.unresolvedOptionIds).toEqual(['opt_deleted']);
    });

    test('multiselect falls back to the raw ID when an option no longer exists', () => {
        const state = makeAttrState([attrField({id: 'caveats', type: 'multiselect', attrs: {options}})], [attrValue('caveats', ['opt_a', 'opt_deleted'])]);

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.displayValue).toBe('AURORA, opt_deleted');
        expect(resolved.unresolvedOptionIds).toEqual(['opt_deleted']);
    });

    test('multiselect reports every stale id when none of the stored options resolve', () => {
        const state = makeAttrState(
            [attrField({id: 'caveats', type: 'multiselect', attrs: {options}})],
            [attrValue('caveats', ['opt_deleted_1', 'opt_deleted_2'])],
        );

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.unresolvedOptionIds).toEqual(['opt_deleted_1', 'opt_deleted_2']);
    });

    test('rank falls back to the raw ID and reports it unresolved when an option no longer exists', () => {
        const state = makeAttrState([attrField({id: 'priority', type: 'rank', attrs: {options}})], [attrValue('priority', 'opt_deleted')]);

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.displayValue).toBe('opt_deleted');
        expect(resolved.unresolvedOptionIds).toEqual(['opt_deleted']);
    });

    test('text fields display their stored string directly and never report unresolvedOptionIds', () => {
        const state = makeAttrState([attrField({id: 'note', type: 'text'})], [attrValue('note', 'handle with care')]);

        const [resolved] = getResolvedChannelAttributes(state, CHANNEL_ID);
        expect(resolved.displayValue).toBe('handle with care');
        expect(resolved.unresolvedOptionIds).toBeUndefined();
    });

    test('does not leak another channel value into this channel', () => {
        const state = makeAttrState([attrField({id: 'program', attrs: {options}})], [attrValue('program', 'opt_a', 'other_channel')]);

        expect(getResolvedChannelAttributes(state, CHANNEL_ID)[0].displayValue).toBe('');
    });

    test('each instance memoizes its own channel, so two channels do not evict each other', () => {
        const state = makeAttrState(
            [attrField({id: 'program', attrs: {options}})],
            [attrValue('program', 'opt_a'), attrValue('program', 'opt_b', 'other_channel')],
        );

        const forThis = makeGetResolvedChannelAttributes();
        const forOther = makeGetResolvedChannelAttributes();

        const first = forThis(state, CHANNEL_ID);
        forOther(state, 'other_channel');

        expect(forThis(state, CHANNEL_ID)).toBe(first);
        expect(forOther(state, 'other_channel')[0].displayValue).toBe('NOFORN');
    });
});

const POST_GROUP_ID = 'group_access_control';
const POST_CHANNEL_ID = 'channel_with_attributes';
const POST_TEAM_ID = 'team_with_attributes';

function postField(overrides: Partial<PropertyField> & {id: string}): PropertyField {
    return {
        group_id: POST_GROUP_ID,
        name: overrides.id,
        type: 'select',
        target_id: '',
        target_type: 'system',
        object_type: 'post',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        ...overrides,
    };
}

function makePostAttrState(fields: PropertyField[], groupLoaded = true, otherFields: PropertyField[] = []): GlobalState {
    return deepFreeze({
        entities: {
            channels: {
                channels: {
                    [POST_CHANNEL_ID]: {id: POST_CHANNEL_ID, team_id: POST_TEAM_ID},
                    channel_without_team: {id: 'channel_without_team', team_id: ''},
                },
            },
            properties: {
                groups: groupLoaded
                    ? {
                          byId: {[POST_GROUP_ID]: {id: POST_GROUP_ID, name: 'access_control'}},
                          byName: {access_control: {id: POST_GROUP_ID, name: 'access_control'}},
                      }
                    : {byId: {}, byName: {}},
                fields: {
                    byId: Object.fromEntries([...fields, ...otherFields].map((f) => [f.id, f])),
                    byObjectType: {
                        post: {
                            [POST_GROUP_ID]: Object.fromEntries(fields.map((f) => [f.id, f])),
                        },

                        // The access_control group also holds user and channel fields.
                        ...Object.fromEntries(
                            ['user', 'channel'].map((objectType) => [
                                objectType,
                                {
                                    [POST_GROUP_ID]: Object.fromEntries(otherFields.filter((f) => f.object_type === objectType).map((f) => [f.id, f])),
                                },
                            ]),
                        ),
                    },
                },
                values: {byTargetId: {}, byFieldId: {}},
            },
        },
    }) as unknown as GlobalState;
}

describe('makeGetPostAttributeFields', () => {
    let getPostAttributeFields: ReturnType<typeof makeGetPostAttributeFields>;

    beforeEach(() => {
        getPostAttributeFields = makeGetPostAttributeFields();
    });

    test('returns nothing while the group name has not resolved to an id', () => {
        const state = makePostAttrState([postField({id: 'a'})], false);
        expect(getPostAttributeFields(state, POST_CHANNEL_ID)).toEqual([]);
    });

    // The bucket this reads accumulates every channel visited this session, so the
    // scope filter is the only thing keeping one channel's fields off another's posts.
    test('excludes a channel-scoped field belonging to another channel', () => {
        const state = makePostAttrState([
            postField({id: 'mine', target_type: 'channel', target_id: POST_CHANNEL_ID}),
            postField({id: 'theirs', target_type: 'channel', target_id: 'some_other_channel'}),
        ]);

        expect(getPostAttributeFields(state, POST_CHANNEL_ID).map((f) => f.id)).toEqual(['mine']);
    });

    // access_control is shared with user and channel attributes, so the group
    // alone does not identify a post field.
    test('ignores user and channel fields in the same group', () => {
        const state = makePostAttrState([postField({id: 'post_field'})], true, [
            postField({id: 'user_field', object_type: 'user'}),
            postField({id: 'channel_field', object_type: 'channel'}),
        ]);

        expect(getPostAttributeFields(state, POST_CHANNEL_ID).map((f) => f.id)).toEqual(['post_field']);
    });

    test('includes a system-scoped field for every channel', () => {
        const state = makePostAttrState([postField({id: 'everywhere'})]);

        expect(getPostAttributeFields(state, POST_CHANNEL_ID).map((f) => f.id)).toEqual(['everywhere']);
        expect(getPostAttributeFields(state, 'channel_without_team').map((f) => f.id)).toEqual(['everywhere']);
    });

    test('includes a team-scoped field only for a channel in that team', () => {
        const state = makePostAttrState([
            postField({id: 'this_team', target_type: 'team', target_id: POST_TEAM_ID}),
            postField({id: 'other_team', target_type: 'team', target_id: 'some_other_team'}),
        ]);

        expect(getPostAttributeFields(state, POST_CHANNEL_ID).map((f) => f.id)).toEqual(['this_team']);
    });

    test('returns nothing without a channel, since there is no scope chain to resolve', () => {
        const state = makePostAttrState([postField({id: 'everywhere'})]);

        expect(getPostAttributeFields(state, '')).toEqual([]);
    });

    test('orders by sort_order, then by name', () => {
        const state = makePostAttrState([
            postField({id: 'd', name: 'bravo'}),
            postField({id: 'b', name: 'zulu', attrs: {sort_order: 20}}),
            postField({id: 'c', name: 'alpha'}),
            postField({id: 'a', name: 'yankee', attrs: {sort_order: 10}}),
        ]);

        // Ranked fields lead in sort_order; the unranked ones follow, sorted by name
        // rather than by whatever order the store happened to hold them in.
        expect(getPostAttributeFields(state, POST_CHANNEL_ID).map((f) => f.id)).toEqual(['a', 'b', 'c', 'd']);
    });

    test('breaks a sort_order tie by name', () => {
        const state = makePostAttrState([
            postField({id: 'second', name: 'bravo', attrs: {sort_order: 10}}),
            postField({id: 'first', name: 'alpha', attrs: {sort_order: 10}}),
        ]);

        expect(getPostAttributeFields(state, POST_CHANNEL_ID).map((f) => f.id)).toEqual(['first', 'second']);
    });
});

describe('arePropertyValuesLoadedForTarget', () => {
    const state = {
        entities: {
            properties: {
                loadedValueTargets: {c1: true},
            },
        },
    } as unknown as GlobalState;

    test('is true for a target marked as loaded', () => {
        expect(arePropertyValuesLoadedForTarget(state, 'c1')).toBe(true);
    });

    test('is false for a target that was never loaded', () => {
        expect(arePropertyValuesLoadedForTarget(state, 'c2')).toBe(false);
    });
});
