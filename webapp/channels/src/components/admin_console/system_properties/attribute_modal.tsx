// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, type JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {GenericModal} from '@mattermost/components';
import type {FieldType} from '@mattermost/types/properties';
import {supportsExternalSync} from '@mattermost/types/properties';

import QuickInput, {MaxLengthInput} from 'components/quick_input';

const MAX_LDAP_LENGTH = 64;

type Props = {
    initialValue: string;

    // The server field type, so phone, URL and email arrive as text.
    fieldType: FieldType;
    onExited: () => void;
    onSave: (value: string) => Promise<void>;
    error: string | null;
    helpText: React.ReactNode;
    modalHeaderText: JSX.Element;
};

const AttributeModal = ({
    initialValue,
    fieldType,
    onExited,
    onSave,
    error,
    helpText,
    modalHeaderText,
}: Props) => {
    const [value, setValue] = useState(initialValue);
    const handleClear = () => setValue('');
    const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => setValue(e.target.value);
    const handleCancel = () => onExited();
    const handleConfirm = () => onSave(value);
    const isConfirmDisabled = () => value.length > MAX_LDAP_LENGTH;

    // Only a type an identity source cannot populate is converted on link.
    const showTypeWarning = !supportsExternalSync({type: fieldType});

    return (
        <GenericModal
            id='attributeModal'
            modalHeaderText={modalHeaderText}
            confirmButtonText={
                <FormattedMessage
                    id='save'
                    defaultMessage='Save'
                />
            }
            compassDesign={true}
            onExited={onExited}
            handleEnterKeyPress={handleConfirm}
            handleConfirm={handleConfirm}
            handleCancel={handleCancel}
            isConfirmDisabled={isConfirmDisabled()}
        >
            <QuickInput
                size='lg'
                inputComponent={MaxLengthInput}
                autoFocus={true}
                className='form-control filter-textbox'
                placeholder={'department'}
                type='text'
                value={value}
                clearable={true}
                onClear={handleClear}
                onChange={handleChange}
            />
            <span className='help-text'>
                {helpText}
            </span>
            {showTypeWarning && (
                <div style={{marginTop: '12px'}}>
                    <SectionNotice
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.customProfileAttribWarning'
                                defaultMessage='(Warning) This attribute will be converted to a TEXT attribute, if the field is set to synchronize.'
                            />
                        }
                    />
                </div>
            )}
            {error && <div className='error-text'>{error}</div>}
        </GenericModal>
    );
};

export default AttributeModal;
