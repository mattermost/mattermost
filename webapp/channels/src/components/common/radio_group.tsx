// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {ReactNode} from 'react';

import {Radio} from '@mattermost/compass-ui/components/radio';
import {Tag} from '@mattermost/compass-ui/components/tag';

type RadioGroupProps = {
    id: string;
    values: Array<{key: React.ReactNode | readonly React.ReactNode[]; value: string; testId?: string}>;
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
    for (const {value: val, key, testId: optionTestId} of values) {
        const disabled = isDisabled ? isDisabled(val) : false;

        // Put data-testid on the visible option wrapper. Compass Radio applies
        // extra DOM props to the native input, which is opacity:0 and skipped by
        // Testing Library / Cypress visibility queries.
        options.push(
            <div
                className='radio-list__option'
                key={val}
                data-testid={optionTestId}
            >
                <Radio
                    className={val === value ? 'selected' : ''}
                    value={val}
                    name={id}
                    checked={val === value}
                    onChange={handleChange}
                    disabled={disabled}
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
                        className={`Tag radio-badge ${badge.extraClass ?? ''}`}
                        label={badge.badgeContent}
                    />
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
