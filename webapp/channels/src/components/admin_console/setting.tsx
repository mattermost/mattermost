// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import SetByEnv from './set_by_env';

export type Props = {
    inputId?: string;
    label: React.ReactNode;
    children?: React.ReactNode;
    helpText?: React.ReactNode;
    footer?: React.ReactNode;
    setByEnv?: boolean;
};

const Settings = ({children, setByEnv, helpText, footer, inputId, label}: Props) => {
    return (
        <div
            data-testid={inputId}
            className='form-group'
        >
            <label
                className='control-label col-sm-4'
                htmlFor={inputId}
            >
                {label}
            </label>
            <div
                className='col-sm-8'
            >
                {children}
                <div
                    data-testid={inputId + 'help-text'}
                    className='help-text'
                >
                    {helpText}
                </div>
                {footer}
                {setByEnv ? <SetByEnv/> : null}
            </div>
        </div>
    );
};

export default React.memo(Settings);
