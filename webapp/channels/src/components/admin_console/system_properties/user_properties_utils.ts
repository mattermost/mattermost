// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import groupBy from 'lodash/groupBy';
import isEmpty from 'lodash/isEmpty';
import {useMemo} from 'react';

import type {ClientError} from '@mattermost/client';
import {supportsOptions, type FieldValueType, type FieldVisibility} from '@mattermost/types/properties';
import type {UserPropertyField, UserPropertyFieldGroupID, UserPropertyFieldPatch} from '@mattermost/types/properties_user';
import {collectionAddItem, collectionFromArray, collectionRemoveItem, collectionReplaceItem, collectionToArray} from '@mattermost/types/utilities';
import type {IDMappedCollection, IDMappedObjects} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';
import {insertWithoutDuplicates} from 'mattermost-redux/utils/array_utils';

import {validateCPAFieldName} from 'utils/properties';
import {generateId} from 'utils/utils';

import type {CollectionIO, PendingOps} from './section_utils';
import {useThing, usePendingThing, BatchProcessingError} from './section_utils';

export type UserPropertyFields = IDMappedCollection<UserPropertyField>;

export const useUserPropertyFields = () => {
    // current fields
    const [fieldCollection, readIO] = useThing<UserPropertyFields>(
        useMemo(
            () => ({
                get: async () => {
                    const data = await Client4.getCustomProfileAttributeFields();
                    const sorted = data.sort((a, b) => (a.attrs?.sort_order ?? 0) - (b.attrs?.sort_order ?? 0));
                    return collectionFromArray(sorted);
                },
                // eslint-disable-next-line @typescript-eslint/no-unused-vars
                select: (state) => {
                    return undefined;
                },
                opts: {forceInitialGet: true},
            }),
            [],
        ),
        collectionFromArray([]),
    );

    // pending fields to be saved
    const [pendingCollection, pendingIO] = usePendingThing<UserPropertyFields, BatchProcessingError<ClientError>>(
        fieldCollection,
        useMemo(
            () => ({
                commit: async (collection: UserPropertyFields, prevCollection: UserPropertyFields) => {
                    // prepare ops
                    const process = collectionToArray(collection).reduce<PendingOps<UserPropertyField>>(
                        (ops, item) => {
                            // don't process unchanged items
                            if (item === prevCollection.data[item.id]) {
                                return ops;
                            }

                            switch (true) {
                                case isCreatePending(item):
                                    ops.create.push(item);
                                    break;
                                case isDeletePending(item):
                                    ops.delete.push(item);
                                    break;
                                case item !== prevCollection.data[item.id]:
                                    ops.edit.push(item);
                                    break;
                            }

                            return ops;
                        },
                        {delete: [], edit: [], create: []},
                    );

                    const next: UserPropertyFields = {
                        data: {...collection.data},
                        order: [...collection.order],
                        errors: {}, // start with errors cleared; don't keep stale errors
                    };

                    // delete
                    await Promise.all(
                        process.delete.map(async ({id}) => {
                            return Client4.deleteCustomProfileAttributeField(id)
                                .then(() => {
                                    // data:deleted
                                    Reflect.deleteProperty(next.data, id);

                                    // order:deleted
                                    next.order = next.order.filter((orderId) => orderId !== id);
                                })
                                .catch((reason: ClientError) => {
                                    next.errors = {...next.errors, [id]: reason};
                                });
                        }),
                    );

                    // update
                    await Promise.all(
                        process.edit.map(async (pendingItem) => {
                            const {id, name, type, attrs} = pendingItem;
                            const patch = {name, type, attrs};

                            return Client4.patchCustomProfileAttributeField(id, patch)
                                .then((nextItem) => {
                                    // data:updated
                                    next.data[id] = nextItem;
                                })
                                .catch((reason: ClientError) => {
                                    next.errors = {...next.errors, [id]: reason};
                                });
                        }),
                    );

                    // create
                    await Promise.all(
                        process.create.map(async (pendingItem) => {
                            const {id, name, type, attrs} = pendingItem;

                            return Client4.createCustomProfileAttributeField({name, type, attrs})
                                .then((newItem) => {
                                    // data:created (delete pending data)
                                    Reflect.deleteProperty(next.data, id);
                                    next.data[newItem?.id] = newItem;

                                    // order:created (replace pending id with created id)
                                    next.order = next.order.map((orderId) => (orderId === pendingItem?.id ? newItem.id : orderId));
                                })
                                .catch((reason: ClientError) => {
                                    next.errors = {...next.errors, [id]: reason};
                                });
                        }),
                    );

                    if (isEmpty(next.errors)) {
                        Reflect.deleteProperty(next, 'errors');
                    } else {
                        // set pendingIO master error
                        throw new BatchProcessingError<ClientError>('error processing operations', {cause: next.errors});
                    }

                    return next;
                },
                beforeUpdate: (pending, current) => {
                    const byNamesLower = (data: IDMappedObjects<UserPropertyField>) => {
                        return groupBy(data, ({name}) => name.toLowerCase());
                    };

                    // Name
                    const pendingByName = byNamesLower(pending.data);
                    const currentByName = byNamesLower(current.data);

                    const warnings = Object.values(pending.data).reduce<NonNullable<UserPropertyFields['warnings']>>((acc, field) => {
                        // Skip validation for protected fields - they can't be edited
                        if (field.attrs?.protected) {
                            return acc;
                        }

                        if (!field.name) {
                            // name not provided — suppress for brand-new fields that
                            // haven't been interacted with yet (user just clicked "Add attribute")
                            const hasDisplayName = Boolean(field.attrs?.display_name?.trim());
                            if (field.create_at !== 0 || hasDisplayName) {
                                acc[field.id] = {name: ValidationWarningNameRequired};
                            }
                            return acc;
                        }

                        // Lenient grandfather: only validate CEL names after a rename.
                        // Newly created fields always validate because they have no
                        // server-persisted identifier to grandfather from.
                        const originalName = current.data[field.id]?.name;
                        const nameChanged = field.create_at === 0 || field.name !== originalName;

                        if (nameChanged && validateCPAFieldName(field.name)) {
                            acc[field.id] = {name: ValidationWarningNameInvalidCEL};
                            return acc;
                        }

                        if (pendingByName[field.name.toLowerCase()]?.filter((x) => x.delete_at === 0)?.length > 1) {
                            // duplicate pending name
                            acc[field.id] = {name: ValidationWarningNameUnique};
                        } else if (currentByName?.[field.name.toLowerCase()]?.length >= 1 && field.id !== currentByName?.[field.name.toLowerCase()]?.[0]?.id) {
                            // name already in use
                            const correspondingPending = pending.data[currentByName?.[field.name.toLowerCase()]?.[0]?.id];

                            // except when corresponding field is going to be deleted, then it is no longer in conflict
                            if (correspondingPending.delete_at === 0) {
                                // not going to be deleted, so in conflict
                                acc[field.id] = {name: ValidationWarningNameTaken};
                            }
                        }

                        if (supportsOptions(field)) {
                            const options = field.attrs?.options;
                            if (!options?.length && !field.attrs?.options_omitted) {
                                acc[field.id] = {attrs: ValidationWarningOptionsRequired};
                            }
                        }

                        return acc;
                    }, {});

                    const next = {...pending, warnings};

                    if (isEmpty(warnings)) {
                        Reflect.deleteProperty(next, 'warnings');
                    }

                    return next;
                },
                isEqual: (a, b) => {
                    if (a.order.length !== b.order.length) {
                        return false;
                    }
                    if (!a.order.every((id, i) => id === b.order[i])) {
                        return false;
                    }
                    const aKeys = Object.keys(a.data);
                    const bKeys = Object.keys(b.data);
                    if (aKeys.length !== bKeys.length) {
                        return false;
                    }
                    return aKeys.every((key) => a.data[key] === b.data[key]);
                },
            }),
            [],
        ),
    );

    // edit pending fields before saving
    const itemOps = useMemo(
        () =>
            ({
                update: (field) => {
                    pendingIO.apply((pending) => {
                        return collectionReplaceItem(pending, field);
                    });
                },
                create: (patch?) => {
                    pendingIO.apply((pending) => {
                        const nextOrder = Object.values(pending.data).filter((x) => !isDeletePending(x)).length;

                        const name = patch?.name ? getIncrementedCELName(patch.name, pending) : '';

                        const field = newPendingField({
                            type: 'text',
                            ...patch,
                            name,
                            attrs: {
                                visibility: 'when_set',
                                value_type: '',
                                ...patch?.attrs,
                                sort_order: nextOrder,
                            },
                        });

                        return collectionAddItem(pending, field);
                    });
                },
                reorder: ({id}, nextItemOrder) => {
                    pendingIO.apply((pending) => {
                        const nextOrder = insertWithoutDuplicates(pending.order, id, nextItemOrder);

                        if (nextOrder === pending.order) {
                            return pending;
                        }

                        const nextItems = Object.values(pending.data).reduce<UserPropertyField[]>((changedItems, item) => {
                            const itemCurrentOrder = item.attrs?.sort_order;
                            const itemNextOrder = nextOrder.indexOf(item.id);

                            if (itemNextOrder !== itemCurrentOrder) {
                                changedItems.push({...item, attrs: {...item.attrs, sort_order: itemNextOrder}});
                            }

                            return changedItems;
                        }, []);

                        return collectionReplaceItem({...pending, order: nextOrder}, ...nextItems);
                    });
                },
                delete: (id: string) => {
                    pendingIO.apply((pending) => {
                        const field = pending.data[id];

                        if (isCreatePending(field)) {
                            // immediately remove if deleting a field that is pending creation
                            return collectionRemoveItem(pending, field);
                        }

                        return collectionReplaceItem(pending, {...field, delete_at: Date.now()});
                    });
                },
            }) satisfies CollectionIO<UserPropertyField>,
        [pendingIO.apply],
    );

    return [pendingCollection, readIO, pendingIO, itemOps] as const;
};

export const ValidationWarningNameRequired = 'user_properties.validation.name_required';
export const ValidationWarningNameUnique = 'user_properties.validation.name_unique';
export const ValidationWarningNameTaken = 'user_properties.validation.name_taken';
export const ValidationWarningNameInvalidCEL = 'user_properties.validation.name_invalid_cel';
export const ValidationWarningOptionsRequired = 'user_properties.validation.options_required';

const getIncrementedCELName = (desiredName: string, collection: UserPropertyFields) => {
    const names = new Set(
        Object.values(collection.data)
            .filter(({delete_at: deleteAt}) => deleteAt === 0)
            .map(({name}) => name.toLowerCase()),
    );
    let newName = desiredName;
    let n = 1;
    while (names.has(newName.toLowerCase())) {
        n++;
        newName = `${desiredName}_${n}`;
    }
    return newName;
};

const PENDING = 'pending_';
export const isCreatePending = <T extends {id: string; delete_at: number; create_at: number}>(item: T) => {
    // has not been created and is not deleted
    return item.create_at === 0 && item.delete_at === 0;
};

export const isDeletePending = <T extends {delete_at: number; create_at: number}>(item: T) => {
    // has been created and needs to be deleted
    return item.create_at !== 0 && item.delete_at !== 0;
};

/**
 * A field created as a link to a template field (e.g. the Clearance attribute
 * minted by Classification Markings) inherits its type and option values from
 * that template. The server rejects any change to either, so the UI locks the
 * type selector and the values cell. Everything else — name, display name,
 * visibility, sort order, delete — stays editable.
 */
export const isLinkedField = (field: Pick<UserPropertyField, 'linked_field_id'>) => Boolean(field.linked_field_id);

export const newPendingId = () => `${PENDING}${generateId()}`;

export const newPendingField = (patch: UserPropertyFieldPatch & Pick<UserPropertyField, 'name'>): UserPropertyField => {
    const attrs = {...patch.attrs};

    if (attrs.options) {
        // clear option ids
        attrs.options = patch.attrs?.options?.map((option) => ({...option, id: ''}));
    }

    // clear ldap/saml links
    Reflect.deleteProperty(attrs, 'ldap');
    Reflect.deleteProperty(attrs, 'saml');

    return {
        type: 'text',
        ...patch,
        group_id: 'custom_profile_attributes' satisfies UserPropertyFieldGroupID,
        id: newPendingId(),
        create_at: 0,
        delete_at: 0,
        update_at: 0,
        created_by: '',
        updated_by: '',
        target_id: '',
        target_type: '',
        object_type: '',
        attrs: {
            visibility: 'when_set' satisfies FieldVisibility,
            sort_order: 0,
            value_type: '' satisfies FieldValueType,
            ...attrs,
        },
    };
};
