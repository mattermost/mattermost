// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {Fragment, useCallback, useMemo, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {GenericModal} from '@mattermost/components';
import type {ServerError} from '@mattermost/types/errors';
import type {Post} from '@mattermost/types/posts';
import type {PropertyField} from '@mattermost/types/properties';
import {
    POST_ATTRIBUTES_PROPERTY_GROUP_NAME,
    POST_ATTRIBUTES_PROPERTY_OBJECT_TYPE,
} from '@mattermost/types/properties_post';
import type {UserProfile} from '@mattermost/types/users';

import {patchPropertyValues} from 'mattermost-redux/actions/properties';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getLicense} from 'mattermost-redux/selectors/entities/general';
import {getTeammateNameDisplaySetting} from 'mattermost-redux/selectors/entities/preferences';
import {getCurrentUserId, isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';
import {allowedOptions, getPropertyFieldLabel, getPropertyFieldOptions} from 'mattermost-redux/utils/property_utils';
import {displayUsername} from 'mattermost-redux/utils/user_utils';

import {RaiseConfirmModal, needsRaiseConfirm, optionName} from 'components/channel_attributes/value_change';
import useChannelBoundsParents from 'components/common/hooks/useChannelBoundsParents';
import {usePostAttributeFields, usePostAttributeValues} from 'components/common/hooks/usePostAttributes';
import {useUser} from 'components/common/hooks/useUser';
import PostMarkdown from 'components/post_markdown';
import Timestamp from 'components/timestamp';
import Avatar from 'components/widgets/users/avatar/avatar';

import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';
import {imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {canEditPostAttributeValue, getCurrentUserSystemRoles, isChannelPropertyAdmin} from './permissions';
import PostAttributesFieldPicker from './post_attributes_field_picker';
import PostAttributesModalRow from './post_attributes_modal_row';
import {hasPostAttributeContent, useAddableAttributes, useModalAttributes} from './utils';

import './post_attributes_modal.scss';

type Props = {
    post: Post;
    onExited: () => void;
};

/**
 * The edit modal: every attribute the post's channel declares that is visible
 * here, one row each, written one at a time.
 *
 * No footer, no Save, no Cancel — picking a value writes it.
 */
export default function PostAttributesModal({post, onExited}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    const channel = useSelector((state: GlobalState) => getChannel(state, post.channel_id));
    const currentUserId = useSelector(getCurrentUserId);
    const currentUserRoles = useSelector(getCurrentUserSystemRoles);
    const isSystemAdmin = useSelector(isCurrentUserSystemAdmin);

    const author = useUser(post.user_id);
    const teammateNameDisplay = useSelector(getTeammateNameDisplaySetting);
    const authorName = displayUsername(author, teammateNameDisplay);

    const isChannelAdmin = useSelector((state: GlobalState) => (channel ? isChannelPropertyAdmin(state, channel) : false));

    const fields = usePostAttributeFields(channel);
    const values = usePostAttributeValues(post.id);

    /*
     * Field ids only. Not a second copy of anything the store holds: it decides
     * which rows exist, never what they display, so there is nothing in it a
     * `property_values_updated` event could contradict. It dies with the modal,
     * so a field added and left empty leaves nothing behind — nothing was
     * written.
     */
    const [added, setAdded] = useState<ReadonlySet<string>>(() => new Set());

    // Adding a field writes nothing. An empty value would be treated as unset
    // on the next render and the row would vanish again, so the row exists
    // because the user asked for it and the first real value is the first write.
    const handleAdd = useCallback((fieldId: string) => {
        setAdded((current) => new Set(current).add(fieldId));
    }, []);

    const attributes = useModalAttributes(fields, values, added);

    /*
     * One permission answer, shared. The picker has to reach the same verdict
     * for the same field as the row does, and the only way to guarantee that is
     * to call the same function — a second call site is a second chance to drift
     * on an argument, and the drift would be silent: the picker would offer a
     * field whose row arrives locked.
     *
     * `useCallback` rather than an inline arrow because `canAdd`, and through it
     * `useAddableAttributes`, take this as a dependency, and a fresh function per
     * render would make its `useMemo` recompute every time.
     */
    const canEdit = useCallback(
        (field: PropertyField) =>
            canEditPostAttributeValue(field, post, currentUserId, currentUserRoles, isSystemAdmin, isChannelAdmin),
        [post, currentUserId, currentUserRoles, isSystemAdmin, isChannelAdmin],
    );

    const valuesByFieldId = useMemo(() => new Map(values.map((value) => [value.field_id, value])), [values]);
    const enforced = isMinimumEnterpriseAdvancedLicense(useSelector(getLicense));
    const parents = useChannelBoundsParents(fields, post.channel_id);

    const allowedFor = useCallback((field: PropertyField) => allowedOptions(field, getPropertyFieldOptions(field), {
        stored: valuesByFieldId.get(field.id)?.value,
        writeKind: 'standard',
        enforced,
        parents,
    }), [valuesByFieldId, enforced, parents]);

    // A field its rules lock (set_on_create with no value yet) would arrive as a
    // locked row, so it isn't offered.
    const canAdd = useCallback((field: PropertyField) => canEdit(field) && !allowedFor(field).locked, [canEdit, allowedFor]);

    const addable = useAddableAttributes(fields, values, added, canAdd);

    // The dot menu's gate, asked again while the modal is open: values cleared
    // by someone else can leave nothing to show. A field the user added stays
    // addable under this check, so a row they just asked for never trips it.
    const isEmpty = useMemo(() => {
        return !hasPostAttributeContent(fields, (fieldId) => valuesByFieldId.get(fieldId), canAdd);
    }, [fields, valuesByFieldId, canAdd]);

    /*
     * Field ids and error strings, never values. No copy of any value lives
     * here, so there is nothing to reconcile against the PATCH response, against
     * this write's own `property_values_updated` broadcast, or against somebody
     * else's. Every row reads the store.
     *
     * Keyed per field rather than held in a single slot. Only the row being
     * written is disabled, so picking on a second row while the first is still
     * in flight is reachable — and a single slot would clear the first row's
     * pending state, wipe its error, and then re-enable the second row when the
     * first resolves. Writes to different fields are independent PATCHes and are
     * allowed to overlap.
     */
    const [writing, setWriting] = useState<ReadonlySet<string>>(() => new Set());
    const [errors, setErrors] = useState<Record<string, string>>({});

    const handleChange = useCallback(async (fieldId: string, next: unknown) => {
        setWriting((current) => new Set(current).add(fieldId));
        setErrors((current) => {
            if (!(fieldId in current)) {
                return current;
            }

            const remaining = {...current};
            delete remaining[fieldId];
            return remaining;
        });

        const {error: writeError} = await dispatch(patchPropertyValues(
            POST_ATTRIBUTES_PROPERTY_GROUP_NAME,
            POST_ATTRIBUTES_PROPERTY_OBJECT_TYPE,
            post.id,
            [{field_id: fieldId, value: next}],
        ));

        setWriting((current) => {
            const remaining = new Set(current);
            remaining.delete(fieldId);
            return remaining;
        });

        if (writeError) {
            setErrors((current) => ({...current, [fieldId]: messageFor(writeError as ServerError, formatMessage)}));
        }
    }, [dispatch, post.id, formatMessage]);

    const [raising, setRaising] = useState<{field: PropertyField; from: string; to: string; value: string}>();

    const requestChange = useCallback((fieldId: string, next: unknown) => {
        const field = fields.find((candidate) => candidate.id === fieldId);
        const stored = valuesByFieldId.get(fieldId)?.value;
        if (field && needsRaiseConfirm(allowedFor(field), stored, next)) {
            setRaising({field, from: optionName(field, stored), to: optionName(field, next), value: next as string});
            return;
        }
        handleChange(fieldId, next);
    }, [fields, valuesByFieldId, allowedFor, handleChange]);

    const confirmRaise = useCallback(() => {
        if (raising) {
            handleChange(raising.field.id, raising.value);
        }
        setRaising(undefined);
    }, [raising, handleChange]);

    return (
        <GenericModal
            id='postAttributesModal'
            className='PostAttributesModal'
            dataTestId='post-attributes-modal'
            compassDesign={true}
            bodyPadding={false}
            modalHeaderText={
                <FormattedMessage
                    id='post_attributes.modal.title'
                    defaultMessage='Post attributes'
                    description='Title of the modal where users view and edit the attributes (structured metadata fields) attached to a post.'
                />
            }
            modalSubheaderText={
                <Subtitle
                    authorName={authorName}
                    channelName={channel?.display_name ?? ''}
                />
            }
            onExited={onExited}
        >
            <div className='PostAttributesModal__body'>
                <PostReprise
                    post={post}
                    author={author}
                    authorName={authorName}
                />
                <div className='PostAttributesModal__rows'>
                    {attributes.map(({field, value}) => (
                        <Fragment key={field.id}>
                            <PostAttributesModalRow
                                field={field}
                                value={value}
                                canEdit={canEdit(field)}
                                allowed={allowedFor(field)}
                                writing={writing.has(field.id)}
                                onChange={requestChange}
                            />
                            {errors[field.id] && (
                                <div
                                    className='PostAttributesModal__error'
                                    data-testid={`post-attribute-error-${field.name}`}
                                    role='alert'
                                >
                                    {errors[field.id]}
                                </div>
                            )}
                        </Fragment>
                    ))}
                </div>

                {isEmpty && (
                    <div
                        className='PostAttributesModal__empty'
                        data-testid='post-attributes-empty'
                    >
                        <FormattedMessage
                            id='post_attributes.modal.empty'
                            defaultMessage='There are no attributes on this post that you can view or add.'
                            description='Shown in the post attributes modal when the post has no attributes this user can see and there is none they are allowed to add.'
                        />
                    </div>
                )}

                {/*
                  * Omitted rather than disabled when there is nothing left to
                  * offer, the same rule the row's trash button follows.
                  */}
                {addable.length > 0 && (
                    <PostAttributesFieldPicker
                        fields={addable}
                        onSelect={handleAdd}
                    />
                )}
            </div>

            <RaiseConfirmModal
                show={Boolean(raising)}
                title={formatMessage({
                    id: 'post_attributes.modal.raise.title',
                    defaultMessage: 'Raise this post to {level}?',
                    description: 'Title of the confirmation shown before raising a post attribute that can only be raised, never lowered. {level} is the name of the new value, e.g. "Secret".',
                }, {level: raising?.to ?? ''})}
                label={raising ? getPropertyFieldLabel(raising.field) : ''}
                from={raising?.from ?? ''}
                to={raising?.to ?? ''}
                onConfirm={confirmRaise}
                onCancel={() => setRaising(undefined)}
                isStacked={true}
            />
        </GenericModal>
    );
}

/**
 * A `403` is the expected answer when the client resolved a permission level
 * optimistically and the server disagreed, so it gets its own message rather
 * than the generic one.
 */
function messageFor(error: ServerError, formatMessage: ReturnType<typeof useIntl>['formatMessage']): string {
    if (error.status_code === 403) {
        return formatMessage({
            id: 'post_attributes.modal.error.forbidden',
            defaultMessage: 'You do not have permission to change this attribute',
            description: 'Error shown in the post attributes modal when the server refuses to save a change to an attribute because the user lacks permission.',
        });
    }

    return formatMessage({
        id: 'post_attributes.modal.error.generic',
        defaultMessage: 'Could not update this attribute. Please try again.',
        description: 'Error shown in the post attributes modal when saving a change to an attribute fails for any reason other than missing permission.',
    });
}

function Subtitle({authorName, channelName}: {authorName: string; channelName: string}) {
    return (
        <FormattedMessage
            id='post_attributes.modal.subtitle'
            defaultMessage='{author} · {channel}'
            description='Subtitle under the title of the post attributes modal, identifying the post. {author} is the name of the post author and {channel} is the name of the channel it was posted in; the dot between them is a separator.'
            values={{author: authorName, channel: channelName}}
        />
    );
}

/**
 * A read-only reprise of the post being marked.
 *
 * `PostMessageView` is deliberately not mounted — it drags reactions, the action
 * toolbar and the whole hot-path subtree into a modal that needs none of it. The
 * avatar and the timestamp are reused directly instead, and the message goes
 * through `PostMarkdown` so it is formatted the way the channel shows it.
 */
function PostReprise({post, author, authorName}: {post: Post; author?: UserProfile; authorName: string}) {
    return (
        <div
            className='PostAttributesModal__reprise'
            data-testid='post-attributes-reprise'
        >
            <Avatar
                size='sm'
                username={author?.username}
                url={imageURLForUser(post.user_id, author?.last_picture_update)}
                alt=''
            />
            <div className='PostAttributesModal__repriseBody'>
                <div className='PostAttributesModal__repriseHeader'>
                    <span className='PostAttributesModal__repriseAuthor'>{authorName}</span>
                    <Timestamp
                        value={post.create_at}
                        className='PostAttributesModal__repriseTime'
                        useDate={false}
                    />
                </div>
                <div className='PostAttributesModal__repriseMessage'>
                    <PostMarkdown
                        message={post.message}
                        post={post}
                        channelId={post.channel_id}
                        showPostEditedIndicator={false}
                        disableInteractions={true}
                    />
                </div>
            </div>
        </div>
    );
}
