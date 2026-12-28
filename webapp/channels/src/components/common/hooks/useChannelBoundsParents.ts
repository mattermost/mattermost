// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useMemo, useRef} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import type {PropertyField} from '@mattermost/types/properties';
import {PROPERTY_BOUNDS_REFERENCE_PARENT} from '@mattermost/types/properties';
import type {GlobalState} from '@mattermost/types/store';

import {fetchPropertyFields, fetchPropertyValues, fetchSystemPropertyValues} from 'mattermost-redux/actions/properties';
import {ACCESS_CONTROL_PROPERTY_GROUP, CHANNEL_OBJECT_TYPE, POST_OBJECT_TYPE, SYSTEM_TARGET_ID, SYSTEM_TARGET_TYPE, SYSTEM_VALUE_TARGET_ID} from 'mattermost-redux/constants/properties';
import {arePropertyValuesLoadedForTarget, getPropertyGroupByName, makeGetPropertyFieldsForObjectTypeAndGroup} from 'mattermost-redux/selectors/entities/properties';
import type {BoundsParents} from 'mattermost-redux/utils/property_utils';

import useChannelAttributes from './useChannelAttributes';

const SYSTEM_OBJECT_TYPE = 'system';

const NO_FIELDS: PropertyField[] = [];

function hasParentRule(field: PropertyField): boolean {
    return Boolean(field.bounds?.some((rule) => rule.reference === PROPERTY_BOUNDS_REFERENCE_PARENT));
}

/**
 * The values a parent rule on one of fields compares with, for allowedOptions:
 * the server's for a channel field, and for a post field its channel's
 * (channelId), then the server's when the channel has none. Only Classification
 * Markings' banner loads system fields and values, and only its own, and a
 * channel's values aren't always in the store either, so whatever a limited
 * field needs and the store lacks is fetched, but not once the store marks
 * that target loaded, since every message editor mounts this hook. A value
 * that stays missing (none set, or one the reader may not see) sets no limit.
 */
export default function useChannelBoundsParents(fields: PropertyField[], channelId = ''): BoundsParents {
    const dispatch = useDispatch();
    const getSystemFields = useMemo(() => makeGetPropertyFieldsForObjectTypeAndGroup(), []);
    const systemFields = useSelector((state: GlobalState) => {
        const groupId = getPropertyGroupByName(state, ACCESS_CONTROL_PROPERTY_GROUP)?.id;
        return groupId ? getSystemFields(state, SYSTEM_OBJECT_TYPE, groupId) : NO_FIELDS;
    });
    const systemValues = useSelector((state: GlobalState) => state.entities.properties.values.byTargetId[SYSTEM_VALUE_TARGET_ID]);
    const systemValuesLoaded = useSelector((state: GlobalState) => arePropertyValuesLoadedForTarget(state, SYSTEM_VALUE_TARGET_ID));

    const limited = fields.filter(hasParentRule);
    const limitedPosts = limited.filter((field) => field.object_type === POST_OBJECT_TYPE);
    const channelState = useChannelAttributes({reuseLoadedFields: true, skip: limitedPosts.length === 0});

    // The hook hands back a fresh empty list while skipped, which would remake parents every render.
    const channelFields = channelState.fields.length === 0 ? NO_FIELDS : channelState.fields;
    const channelValues = useSelector((state: GlobalState) => (channelId ? state.entities.properties.values.byTargetId[channelId] : undefined));
    const channelValuesLoaded = useSelector((state: GlobalState) => arePropertyValuesLoadedForTarget(state, channelId));
    const lastConnectAt = useSelector((state: GlobalState) => state.websocket?.lastConnectAt ?? 0);

    const postParents = channelFields.filter((channelField) => limitedPosts.some((field) => field.linked_field_id === channelField.linked_field_id));

    // A post reaches the server's value only through a channel field carrying the limit too.
    const systemLimited = [...limited.filter((field) => field.object_type !== POST_OBJECT_TYPE), ...postParents.filter(hasParentRule)];
    const missingField = systemLimited.some((field) => !systemFields.some((candidate) => candidate.linked_field_id === field.linked_field_id));
    const missingValue = !systemValuesLoaded && systemLimited.some((field) => {
        const parent = systemFields.find((candidate) => candidate.linked_field_id === field.linked_field_id);
        return parent !== undefined && systemValues?.[parent.id] === undefined;
    });

    // By the marker, not by absent values: a reconnect clears the marker but keeps
    // values that may have changed while the socket was down.
    const missingChannelValue = Boolean(channelId) && !channelValuesLoaded && postParents.length > 0;

    // One attempt per channel per connection, so a failed load isn't retried in a loop.
    const channelFetchKey = `${channelId}:${lastConnectAt}`;

    const fetched = useRef({fields: false, values: false, channelFetchKey: ''});
    useEffect(() => {
        if (missingField && !fetched.current.fields) {
            fetched.current.fields = true;
            Promise.resolve(dispatch(fetchPropertyFields(ACCESS_CONTROL_PROPERTY_GROUP, SYSTEM_OBJECT_TYPE, {targetType: SYSTEM_TARGET_TYPE, targetId: SYSTEM_TARGET_ID}))).catch(() => {});
        }
        if (missingValue && !fetched.current.values) {
            fetched.current.values = true;
            Promise.resolve(dispatch(fetchSystemPropertyValues(ACCESS_CONTROL_PROPERTY_GROUP))).catch(() => {});
        }
        if (missingChannelValue && fetched.current.channelFetchKey !== channelFetchKey) {
            fetched.current.channelFetchKey = channelFetchKey;
            Promise.resolve(dispatch(fetchPropertyValues(ACCESS_CONTROL_PROPERTY_GROUP, CHANNEL_OBJECT_TYPE, channelId))).catch(() => {});
        }
    }, [missingField, missingValue, missingChannelValue, channelId, channelFetchKey, dispatch]);

    return useMemo(() => ({
        fields: channelFields.length === 0 ? systemFields : [...channelFields, ...systemFields],
        valueOf: (field: PropertyField) => (field.object_type === SYSTEM_OBJECT_TYPE ? systemValues : channelValues)?.[field.id]?.value,
    }), [channelFields, systemFields, systemValues, channelValues]);
}
