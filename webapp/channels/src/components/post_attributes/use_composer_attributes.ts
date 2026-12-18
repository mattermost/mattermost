// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useCallback, useMemo} from 'react';
import {useSelector} from 'react-redux';

import type {Post} from '@mattermost/types/posts';
import type {PropertyField, PropertyValue} from '@mattermost/types/properties';
import {supportsOptions} from '@mattermost/types/properties';

import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getLicense} from 'mattermost-redux/selectors/entities/general';
import {getCurrentUserId, isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';
import {allowedOptions, getPropertyFieldOptions, optionListWithheld} from 'mattermost-redux/utils/property_utils';

import useChannelBoundsParents from 'components/common/hooks/useChannelBoundsParents';
import {usePostAttributeFields} from 'components/common/hooks/usePostAttributes';

import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import type {GlobalState} from 'types/store';

import {canEditPostAttributeValue, getCurrentUserSystemRoles, isChannelPropertyAdmin} from './permissions';
import type {ComposerPropertyValue} from './use_staged_post_attributes';
import {hasValueControl, splitComposerAttributes} from './utils';
import type {PostAttribute} from './utils';

export type ComposerAttributes = {

    // The attributes taken into the post, one chip each, with their staged
    // values.
    chips: PostAttribute[];

    // The fields the add controls may offer right now: not already taken into
    // the post, and ones this user could fill in.
    addable: PropertyField[];

    // The staged values to send: only those whose field still has a chip. A
    // field deleted, or one the user lost permission to set, while the post is
    // being written loses its chip, and its value must not go out unseen for
    // the server to refuse the post over.
    values: ComposerPropertyValue[];

    // Per field, the options a new post's value may take: the field's rules
    // against its limit (the channel's value, else the server's).
    allowedOptionIds: Map<string, ReadonlySet<string>>;

    // The first staged option these no longer allow, say after the channel's
    // value is lowered mid-draft. It stays staged so the user sees what they
    // picked; the editor holds the send until it changes, since the server
    // would refuse the post.
    disallowed?: {field: PropertyField; value: string};
};

// The edit modal's hooks take store-shaped values, so each staged pair is
// padded out with placeholders. Nothing downstream reads the placeholder fields.
function toPropertyValue(value: ComposerPropertyValue): PropertyValue<unknown> {
    return {
        id: '',
        target_id: '',
        target_type: '',
        group_id: '',
        field_id: value.field_id,
        value: value.value,
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        created_by: '',
        updated_by: '',
    };
}

/**
 * The channel's post attribute fields as the composer sees them.
 *
 * Called once, by the editor, which hands the result to the chips and to both
 * add controls (the `+` in the action row and the inline control after the
 * chips), so they all work from the same fields and the same permission answer.
 *
 * There is no post yet, so `canEditPostAttributeValue` gets a stub authored by
 * the current user, as `CanSetPostPropertyValueOnCreate` assumes server-side.
 */
export function useComposerAttributes(
    channelId: string,
    values: ComposerPropertyValue[],
    added: ReadonlySet<string>,
): ComposerAttributes {
    const channel = useSelector((state: GlobalState) => getChannel(state, channelId));
    const currentUserId = useSelector(getCurrentUserId);
    const currentUserRoles = useSelector(getCurrentUserSystemRoles);
    const isSystemAdmin = useSelector(isCurrentUserSystemAdmin);
    const isChannelAdmin = useSelector((state: GlobalState) => (channel ? isChannelPropertyAdmin(state, channel) : false));

    const fields = usePostAttributeFields(channel);

    const authorStub = useMemo(() => ({user_id: currentUserId, channel_id: channelId} as Post), [currentUserId, channelId]);

    const canEdit = useCallback(
        (field: PropertyField) => canEditPostAttributeValue(field, authorStub, currentUserId, currentUserRoles, isSystemAdmin, isChannelAdmin),
        [authorStub, currentUserId, currentUserRoles, isSystemAdmin, isChannelAdmin],
    );

    // Only a field this user may write and the composer has a control for gets
    // a chip or a place in the picker.
    const settable = useMemo(
        () => fields.filter((field) => canEdit(field) && hasValueControl(field)),
        [fields, canEdit],
    );

    const propertyValues = useMemo(() => values.map(toPropertyValue), [values]);

    const enforced = isMinimumEnterpriseAdvancedLicense(useSelector(getLicense));
    const parents = useChannelBoundsParents(settable, channelId);
    const allowedOptionIds = useMemo(() => new Map(settable.map((field) => [
        field.id,
        allowedOptions(field, getPropertyFieldOptions(field), {writeKind: 'create', enforced, parents}).optionIds,
    ])), [settable, enforced, parents]);

    return useMemo(() => {
        const {chips, addable} = splitComposerAttributes(settable, propertyValues, added);
        const chipIds = new Set(chips.map(({field}) => field.id));

        return {chips, addable, values: values.filter((value) => chipIds.has(value.field_id)), allowedOptionIds, disallowed: firstDisallowed(chips, allowedOptionIds)};
    }, [settable, propertyValues, added, values, allowedOptionIds]);
}

// Only an option field can be checked here: a withheld option list leaves
// nothing to check against, and the server still decides every other type.
function firstDisallowed(chips: PostAttribute[], allowedOptionIds: Map<string, ReadonlySet<string>>): ComposerAttributes['disallowed'] {
    for (const {field, value} of chips) {
        const allowed = allowedOptionIds.get(field.id);
        if (!allowed || !supportsOptions(field) || optionListWithheld(field)) {
            continue;
        }
        const staged = Array.isArray(value?.value) ? value.value : [value?.value];
        const bad = staged.find((id): id is string => typeof id === 'string' && id !== '' && !allowed.has(id));
        if (bad) {
            return {field, value: bad};
        }
    }
    return undefined;
}
