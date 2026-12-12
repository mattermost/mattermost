// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import type {MessageValue} from 'react-intl';
import {useDispatch} from 'react-redux';

import {GenericModal} from '@mattermost/components';

import {openModal} from 'actions/views/modals';

import {
    peekAttributeFieldValueCount,
    refreshAttributeFieldValueCount,
} from 'components/admin_console/global_attributes/value_count_cache';

import {ModalIdentifiers} from 'utils/constants';

// How delete confirmation talks about stored values.
// definition: template with nothing applied — no values to count.
// linked: template that still applies to resources — delete is blocked (409); do not promise a value wipe.
// stored: a resource field whose own values would be deleted.
export type GlobalAttributeDeleteValueImpact =
    | {kind: 'definition'} |
    {kind: 'linked'} |
    {kind: 'stored'; objectType: string; fieldId: string};

type Props = {
    name: string;
    onConfirm: () => void;
    onExited: () => void;
    isOrphaned?: boolean;
    sourcePluginId?: string;
    ownerPluginIds?: string[];
    valueImpact?: GlobalAttributeDeleteValueImpact;
};

// GenericModal only renders a Cancel button when handleCancel is supplied, and
// cancelling needs no side effect here beyond closing — same shape as
// user_properties_delete_modal.
const noop = () => {};

/**
 * Opens the delete-confirmation modal for a Global Attribute. The modal is
 * display-only: `onConfirm` fires the caller's own delete logic, which owns the
 * API call and its error handling. Mirrors useUserPropertyFieldDelete /
 * useBoardAttributeFieldDelete, but passes the callback in rather than resolving
 * a Promise, since the caller's handler is async and reports its own failures.
 *
 * Pass `orphan` when the field's source plugin is no longer installed, so the
 * confirmation can explain where the leftover attribute came from. It is an
 * object rather than a bare flag so there is no way to declare a field orphaned
 * without supplying the plugin it came from. For an attribute whose owners are
 * all uninstalled, pass `{ownerPluginIds}` instead to name those owners.
 *
 * `onExited` runs once the modal has finished closing, whether it was confirmed
 * or cancelled. ModalController composes it with its own close handling, so the
 * caller's callback runs after the dialog is actually gone -- which is when it is
 * safe to move focus or scroll, since react-bootstrap restores focus to whatever
 * opened the modal on the way out.
 */
export const useGlobalAttributeFieldDelete = () => {
    const dispatch = useDispatch();

    return (name: string, onConfirm: () => void, orphan?: {sourcePluginId?: string} | {ownerPluginIds: string[]}, onExited?: () => void, valueImpact?: GlobalAttributeDeleteValueImpact) => {
        dispatch(openModal({
            modalId: ModalIdentifiers.GLOBAL_ATTRIBUTE_FIELD_DELETE,
            dialogType: GlobalAttributeDeleteModal,
            dialogProps: {
                name,
                onConfirm,
                isOrphaned: Boolean(orphan),
                sourcePluginId: orphan && 'sourcePluginId' in orphan ? orphan.sourcePluginId : undefined,
                ownerPluginIds: orphan && 'ownerPluginIds' in orphan ? orphan.ownerPluginIds : undefined,
                onExited,
                valueImpact,
            },
        }));
    };
};

function GlobalAttributeDeleteModal({name, onConfirm, onExited, isOrphaned = false, sourcePluginId, ownerPluginIds, valueImpact}: Props) {
    const {formatMessage, formatList} = useIntl();
    const counting = valueImpact?.kind === 'stored';
    const warmCount = counting ? peekAttributeFieldValueCount(valueImpact.objectType, valueImpact.fieldId) : undefined;
    let initialCountState: 'loading' | 'ready' | 'error' = 'ready';
    if (counting) {
        initialCountState = warmCount === undefined ? 'loading' : 'ready';
    }
    const [countState, setCountState] = useState<'loading' | 'ready' | 'error'>(initialCountState);
    const [count, setCount] = useState(warmCount ?? 0);

    useEffect(() => {
        if (valueImpact?.kind !== 'stored') {
            return undefined;
        }
        const {objectType, fieldId} = valueImpact;
        let cancelled = false;

        // Warm cache from Attribute Details prefetch: show immediately with
        // Confirm enabled, then always refresh. Ignore the response after
        // unmount / field change (cancelled) or if a newer fetch superseded it.
        const warm = peekAttributeFieldValueCount(objectType, fieldId);
        const hadWarm = warm !== undefined;
        if (hadWarm) {
            setCount(warm);
            setCountState('ready');
        } else {
            setCountState('loading');
        }

        const load = async () => {
            const result = await refreshAttributeFieldValueCount(objectType, fieldId);
            if (cancelled) {
                return;
            }
            if (result === 'error') {
                // Prefer the unavailable-count warning over a stale warm value
                // (e.g. cached 0 after values were added and the refresh failed).
                setCountState('error');
                return;
            }
            setCount(result);
            setCountState('ready');
        };
        load();
        return () => {
            cancelled = true;
        };
    }, [valueImpact]);

    const title = formatMessage<{readonly name: MessageValue}>({
        id: 'admin.global_attributes.confirm.delete.title',
        defaultMessage: 'Delete {name} attribute',
    }, {name});

    const confirmButtonText = formatMessage({
        id: 'admin.system_properties.confirm.delete.button',
        defaultMessage: 'Delete',
    });

    return (
        <GenericModal
            confirmButtonText={confirmButtonText}
            destructive={true}
            handleCancel={noop}
            handleConfirm={onConfirm}
            isConfirmDisabled={counting && countState === 'loading'}
            modalHeaderText={title}
            onExited={onExited}
            compassDesign={true}
        >
            {/* An uninstalled plugin leaves no manifest behind to resolve a display
                name from, so the raw plugin ID (source_plugin_id or an owner's ID) is the
                only identifier we can honestly show here. */}
            {isOrphaned && ownerPluginIds?.length ? (
                <p>
                    <FormattedMessage
                        id='admin.global_attributes.confirm.delete.orphaned_owners_body'
                        defaultMessage='This attribute was managed by {pluginIds}, which {count, plural, one {is} other {are}} no longer installed.'
                        values={{
                            pluginIds: formatList(ownerPluginIds, {type: 'conjunction'}),
                            count: ownerPluginIds.length,
                        }}
                    />
                </p>
            ) : isOrphaned && (
                <p>
                    <FormattedMessage
                        id='admin.global_attributes.confirm.delete.orphaned_body'
                        defaultMessage='This attribute was created by the plugin "{pluginId}", which is no longer installed.'
                        values={{pluginId: sourcePluginId || 'unknown'}}
                    />
                </p>
            )}
            {valueImpact?.kind === 'linked' && (
                <FormattedMessage
                    id='admin.global_attributes.confirm.delete.linked_body'
                    defaultMessage='This attribute still applies to other resources, so deleting it is blocked until those Applies-to resources are removed.'
                />
            )}
            {counting && countState === 'loading' && (
                <FormattedMessage
                    id='admin.global_attributes.confirm.delete.checking'
                    defaultMessage='Checking stored values…'
                />
            )}
            {counting && countState === 'ready' && count > 0 && (
                <FormattedMessage
                    id='admin.global_attributes.confirm.delete.value_count'
                    defaultMessage='Deleting this attribute will permanently delete {count, plural, one {# stored value} other {# stored values}}. This action cannot be undone.'
                    values={{count}}
                />
            )}
            {counting && countState === 'ready' && count === 0 && (
                <FormattedMessage
                    id='admin.global_attributes.confirm.delete.value_count_zero'
                    defaultMessage='No stored values were found when this dialog opened. Deleting still permanently removes the definition and any values present when you confirm.'
                />
            )}
            {counting && countState === 'error' && (
                <FormattedMessage
                    id='admin.global_attributes.confirm.delete.value_unknown'
                    defaultMessage='Deleting this attribute will permanently delete every value stored for it. This action cannot be undone.'
                />
            )}
            {(valueImpact == null || valueImpact.kind === 'definition') && (
                <FormattedMessage
                    id='admin.global_attributes.confirm.delete.body'
                    defaultMessage='Deleting this attribute will permanently remove its definition. This action cannot be undone.'
                />
            )}
        </GenericModal>
    );
}

export default GlobalAttributeDeleteModal;
