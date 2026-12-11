// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {forwardRef} from 'react';
import type {HTMLAttributes} from 'react';
import {FormattedMessage} from 'react-intl';

import {CodeBracketsIcon} from '@mattermost/compass-icons/components';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import {getUserPropertyFieldLabel} from 'utils/properties';

import type {TargetParty} from '../recipient';

import './selector_menus.scss';

// A "[] Channel: X", "[] Recipient: X" or "[] User: X" chip naming another
// attribute: the value of a row that compares against one (target mode), and
// the attribute of a row about the recipient. The bracket glyph marks it as an
// attribute reference rather than a literal value.
type Props = HTMLAttributes<HTMLSpanElement> & {
    party?: TargetParty;
    field?: UserPropertyField;
    fallbackName: string;
};

// Takes a ref and passes other props to the chip so WithTooltip can wrap it.
export const SelectedTargetLabel = forwardRef<HTMLSpanElement, Props>(({party = 'channel', field, fallbackName, ...rest}, ref) => {
    const name = field ? getUserPropertyFieldLabel(field) : fallbackName;
    let label;
    switch (party) {
    case 'recipient':
        label = (
            <FormattedMessage
                id='admin.access_control.table_editor.rhs.recipient_target_label'
                defaultMessage='Recipient: {name}'
                values={{name}}
            />
        );
        break;
    case 'user':
        label = (
            <FormattedMessage
                id='admin.access_control.table_editor.rhs.user_target_label'
                defaultMessage='User: {name}'
                values={{name}}
            />
        );
        break;
    default:
        label = (
            <FormattedMessage
                id='admin.access_control.table_editor.rhs.channel_target_label'
                defaultMessage='Channel: {name}'
                values={{name}}
            />
        );
    }

    return (
        <span
            {...rest}
            ref={ref}
            className='value-selector-menu-button__target-label'
        >
            {/* 14, not 12: the glyph fills 16 of the icon's 24-unit viewBox, so
                14 renders the brackets at the design's 9px. */}
            <CodeBracketsIcon size={14}/>

            {/* Own element so a long display name ellipsizes: text-overflow
                applies to the text's own box, not to the chip's flex items. */}
            <span className='value-selector-menu-button__target-label-text'>
                {label}
            </span>
        </span>
    );
});
SelectedTargetLabel.displayName = 'SelectedTargetLabel';
