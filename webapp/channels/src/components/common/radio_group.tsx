// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {ReactNode} from 'react';

import {Radio} from '@mattermost/compass-ui/components/radio';

import Tag from 'components/widgets/tag/tag';

type RadioValue = {
    key: React.ReactNode | readonly React.ReactNode[];
    value: string;
    testId?: string;
    help?: React.ReactNode;
    helpId?: string;
};

type RadioGroupProps = {
    id: string;
    values: RadioValue[];
    value: string;
    badge?: {matchVal: string; badgeContent: ReactNode; extraClass?: string} | undefined | null;
    sideLegend?: {matchVal: string; text: ReactNode};
    isDisabled?: null | ((id: string) => boolean);
    onChange(e: React.ChangeEvent<HTMLInputElement>): void;
    testId?: string;
};
const RadioButtonGroup = ({
    id,
    onChange,
    isDisabled,
    values,
    value,
    badge,
    sideLegend,
    testId,
}: RadioGroupProps) => {
    const handleChange = (e: React.ChangeEvent<HTMLInputElement>) => {
        onChange(e);
    };

    const options = [];
    for (const {value: val, key, testId: optionTestId, help, helpId} of values) {
        const disabled = isDisabled ? isDisabled(val) : false;
        const describedBy = help ? (helpId || `${id}-${val}-help`) : undefined;

        // Put data-testid on the visible option wrapper. Compass Radio applies
        // extra DOM props to the native input, which is opacity:0 and skipped by
        // Testing Library / Cypress visibility queries.
        options.push(
            <div
                className='radio-list__option'
                key={val}
                data-testid={optionTestId}
            >
                <div className='radio-list__control'>
                    <Radio
                        className={val === value ? 'selected' : ''}
                        value={val}
                        name={id}
                        checked={val === value}
                        onChange={handleChange}
                        disabled={disabled}
                        aria-describedby={describedBy}
                    >
                        {key}
                        {(sideLegend && val === sideLegend?.matchVal) &&
                            <span className='side-legend'>
                                {sideLegend.text}
                            </span>
                        }
                    </Radio>
                    {(badge && val === badge?.matchVal) &&
                        <Tag
                            className={`radio-badge ${badge.extraClass ?? ''}`}
                            text={badge.badgeContent}
                        />
                    }
                </div>
                {help &&
                    <span
                        className='radio-list__help'
                        id={describedBy}
                    >
                        {help}
                    </span>
                }
            </div>,
        );
    }

    return (
        <div
            className='radio-list'
            data-testid={testId || ''}
        >
            {options}
        </div>
    );
};

export default RadioButtonGroup;
