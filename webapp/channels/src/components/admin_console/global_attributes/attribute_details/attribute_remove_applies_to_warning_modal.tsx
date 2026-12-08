// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {GenericModal} from '@mattermost/components';

import {openModal} from 'actions/views/modals';

import {getAttributeFieldValueCount} from 'components/admin_console/global_attributes/utils';

import {ModalIdentifiers} from 'utils/constants';

import {resourceTypeLabels} from './attribute_applies_to_constants';
import type {ResourceObjectType} from './attribute_applies_to_constants';

export type RemoveAppliesToTarget = {
    resourceType: ResourceObjectType;
    fieldId: string;
};

type CountResult = number | 'error';

type Props = {
    targets: RemoveAppliesToTarget[];
    onConfirm: () => void;
    onCancel: () => void;
    onExited: () => void;
};

/**
 * Confirms removing Applies-to resources from an existing attribute before
 * Save runs. Removing a resource deletes its linked field, and with it every
 * non-empty value stored under it. Counts are loaded while the dialog is open;
 * Confirm stays disabled until each count succeeds or falls back to a generic
 * warning.
 *
 * Resolves the returned promise with false on both explicit Cancel and any
 * other dismissal (backdrop click, Esc) -- handleSave treats "not confirmed"
 * as "don't delete anything" either way, so there is no third outcome to
 * distinguish.
 */
export const useConfirmRemoveAppliesTo = () => {
    const dispatch = useDispatch();

    return (targets: RemoveAppliesToTarget[]): Promise<boolean> => {
        return new Promise<boolean>((resolve) => {
            let resolved = false;
            const resolveOnce = (value: boolean) => {
                if (!resolved) {
                    resolved = true;
                    resolve(value);
                }
            };

            dispatch(openModal({
                modalId: ModalIdentifiers.GLOBAL_ATTRIBUTE_REMOVE_APPLIES_TO,
                dialogType: ConfirmRemoveAppliesToModal,
                dialogProps: {
                    targets,
                    onConfirm: () => resolveOnce(true),
                    onCancel: () => resolveOnce(false),
                    onExited: () => resolveOnce(false),
                },
            }));
        });
    };
};

function ConfirmRemoveAppliesToModal({targets, onConfirm, onCancel, onExited}: Props) {
    const {formatMessage} = useIntl();
    const [settled, setSettled] = useState(false);
    const [counts, setCounts] = useState<Partial<Record<ResourceObjectType, CountResult>>>({});

    const resources = targets.map((target) => formatMessage(resourceTypeLabels[target.resourceType])).join(', ');

    useEffect(() => {
        let cancelled = false;
        const load = async () => {
            const entries = await Promise.all(targets.map(async (target) => {
                try {
                    const result = await getAttributeFieldValueCount(target.resourceType, target.fieldId);
                    return [target.resourceType, result.count] as const;
                } catch {
                    return [target.resourceType, 'error'] as const;
                }
            }));
            if (!cancelled) {
                setCounts(Object.fromEntries(entries));
                setSettled(true);
            }
        };
        load();
        return () => {
            cancelled = true;
        };
    }, [targets]);

    const title = formatMessage({
        id: 'admin.global_attributes.confirm.remove_applies_to.title',
        defaultMessage: 'Remove {resources}?',
    }, {resources});

    const confirmButtonText = formatMessage({
        id: 'admin.global_attributes.confirm.remove_applies_to.button',
        defaultMessage: 'Remove and save',
    });

    return (
        <GenericModal
            confirmButtonText={confirmButtonText}
            destructive={true}
            handleCancel={onCancel}
            handleConfirm={onConfirm}
            isConfirmDisabled={!settled}
            modalHeaderText={title}
            onExited={onExited}
            compassDesign={true}
        >
            {!settled && (
                <p>
                    <FormattedMessage
                        id='admin.global_attributes.confirm.remove_applies_to.checking'
                        defaultMessage='Checking stored values…'
                    />
                </p>
            )}
            {settled && targets.map((target) => {
                const resource = formatMessage(resourceTypeLabels[target.resourceType]);
                const count = counts[target.resourceType];
                if (count === 'error' || count === undefined) {
                    return (
                        <p key={target.resourceType}>
                            <FormattedMessage
                                id='admin.global_attributes.confirm.remove_applies_to.value_unknown'
                                defaultMessage='This will permanently delete every value stored for this attribute on {resource}. This action cannot be undone.'
                                values={{resource}}
                            />
                        </p>
                    );
                }
                if (count === 0) {
                    return (
                        <p key={target.resourceType}>
                            <FormattedMessage
                                id='admin.global_attributes.confirm.remove_applies_to.value_count_zero'
                                defaultMessage='No stored values were found on {resource} when this dialog opened. Removing it still deletes that Applies-to link and any values present when you confirm.'
                                values={{resource}}
                            />
                        </p>
                    );
                }
                return (
                    <p key={target.resourceType}>
                        <FormattedMessage
                            id='admin.global_attributes.confirm.remove_applies_to.value_count'
                            defaultMessage='This will permanently delete {count, plural, one {# stored value} other {# stored values}} on {resource}. This action cannot be undone.'
                            values={{count, resource}}
                        />
                    </p>
                );
            })}
        </GenericModal>
    );
}

export default ConfirmRemoveAppliesToModal;
