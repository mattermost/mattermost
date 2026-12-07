// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useMemo, useRef} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import type {PropertyField} from '@mattermost/types/properties';
import {PROPERTY_BOUNDS_REFERENCE_PARENT} from '@mattermost/types/properties';
import type {GlobalState} from '@mattermost/types/store';

import {fetchPropertyFields, fetchSystemPropertyValues} from 'mattermost-redux/actions/properties';
import {ACCESS_CONTROL_PROPERTY_GROUP, SYSTEM_TARGET_ID, SYSTEM_TARGET_TYPE} from 'mattermost-redux/constants/properties';
import {getPropertyGroupByName, makeGetPropertyFieldsForObjectTypeAndGroup} from 'mattermost-redux/selectors/entities/properties';
import type {BoundsParents} from 'mattermost-redux/utils/property_utils';

const SYSTEM_OBJECT_TYPE = 'system';
const SYSTEM_VALUE_TARGET_ID = 'system';

const NO_FIELDS: PropertyField[] = [];

function hasParentRule(field: PropertyField): boolean {
    return Boolean(field.bounds?.some((rule) => rule.reference === PROPERTY_BOUNDS_REFERENCE_PARENT));
}

/**
 * The server values a channel field's parent rule compares with, for
 * allowedOptions. Only Classification Markings' banner loads system fields and
 * values, and only its own, so when one of fields has a parent rule whose system
 * field or value isn't in the store, they are fetched once per mount. A value
 * that stays missing (none set, or one the reader may not see) sets no limit.
 */
export default function useChannelBoundsParents(fields: PropertyField[]): BoundsParents {
    const dispatch = useDispatch();
    const getSystemFields = useMemo(() => makeGetPropertyFieldsForObjectTypeAndGroup(), []);
    const systemFields = useSelector((state: GlobalState) => {
        const groupId = getPropertyGroupByName(state, ACCESS_CONTROL_PROPERTY_GROUP)?.id;
        return groupId ? getSystemFields(state, SYSTEM_OBJECT_TYPE, groupId) : NO_FIELDS;
    });
    const systemValues = useSelector((state: GlobalState) => state.entities.properties.values.byTargetId[SYSTEM_VALUE_TARGET_ID]);

    const limited = fields.filter(hasParentRule);
    const missingField = limited.some((field) => !systemFields.some((candidate) => candidate.linked_field_id === field.linked_field_id));
    const missingValue = limited.some((field) => {
        const parent = systemFields.find((candidate) => candidate.linked_field_id === field.linked_field_id);
        return parent !== undefined && systemValues?.[parent.id] === undefined;
    });

    const fetched = useRef({fields: false, values: false});
    useEffect(() => {
        if (missingField && !fetched.current.fields) {
            fetched.current.fields = true;
            Promise.resolve(dispatch(fetchPropertyFields(ACCESS_CONTROL_PROPERTY_GROUP, SYSTEM_OBJECT_TYPE, {targetType: SYSTEM_TARGET_TYPE, targetId: SYSTEM_TARGET_ID}))).catch(() => {});
        }
        if (missingValue && !fetched.current.values) {
            fetched.current.values = true;
            Promise.resolve(dispatch(fetchSystemPropertyValues(ACCESS_CONTROL_PROPERTY_GROUP))).catch(() => {});
        }
    }, [missingField, missingValue, dispatch]);

    return useMemo(() => ({
        fields: systemFields,
        valueOf: (field: PropertyField) => systemValues?.[field.id]?.value,
    }), [systemFields, systemValues]);
}
