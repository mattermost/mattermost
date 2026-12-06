// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {
    ReactNode,
} from 'react';
import React from 'react';
import styled from 'styled-components';

export interface Props {
    children: ReactNode;
    role?: string;
}

export function MenuTitle(props: Props) {
    const {
        children,
        role,
    } = props;

    return (
        <Title role={role}>
            {children}
        </Title>
    );
}

// MUI focuses the first menu child on open. This sends that focus to the first real item.
Object.assign(MenuTitle, {muiSkipListHighlight: true});

const Title = styled.h4`
    font-size: 12px;
    font-weight: 600;
    line-height: 16px;
    color: rgba(var(--center-channel-color-rgb), 0.56);
    text-transform: uppercase;
    padding: 6px 20px;
    margin: 0;
`;
