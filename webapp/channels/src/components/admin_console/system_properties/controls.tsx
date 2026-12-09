// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ComponentProps, ReactNode} from 'react';
import React from 'react';
import styled, {css} from 'styled-components';

import {Button} from '@mattermost/compass-ui/components/button';

export const AdminWrapper = (props: {children: ReactNode}) => {
    return (
        <div className='admin-console__wrapper'>
            <div className='admin-console__content'>{props.children}</div>
        </div>
    );
};

export const BorderlessInput = styled.input.attrs({className: 'Input form-control'})<{$deleted?: boolean; $strong?: boolean}>`
    && {
        height: 40px;
        border-color: transparent;
        border-top: 0;
        background: none;
        box-shadow: none;
        &:hover,
        &:focus {
            border-color: transparent;
            box-shadow: none;
        }

        &:hover {
            background: rgba(var(--center-channel-color-rgb), 0.04);
        }
        &:focus {
            background: rgba(var(--button-bg-rgb), 0.08);
        }
    }

    ${({$deleted}) =>
        $deleted &&
        css`
            && {
                color: #d24b4e;
                text-decoration: line-through;
            }
        `};

    ${({$strong}) =>
        $strong &&
        css`
            && {
                font-size: 14px;
                font-style: normal;
                font-weight: 600;
            }
        `};
`;

export const DangerText = styled.span`
    color: #d24b4e;
`;

type CompassButtonProps = ComponentProps<typeof Button>;

export const FieldDeleteButton = ({className, style, ...props}: CompassButtonProps) => (
    <Button
        size='small'
        emphasis='tertiary'
        className={className ? `btn-transparent ${className}` : 'btn-transparent'}
        style={{fontWeight: 'normal', ...style}}
        {...props}
    />
);

export const LinkButton = ({style, ...props}: CompassButtonProps) => (
    <Button
        emphasis='link'
        style={{
            fontWeight: 600,
            padding: '8px 16px',
            fontSize: 12,
            fontStyle: 'normal',
            lineHeight: '16px',
            gap: 6,
            ...style,
        }}
        {...props}
    />
);
