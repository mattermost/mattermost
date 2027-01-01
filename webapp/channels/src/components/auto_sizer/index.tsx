// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ReactNode} from 'react';
import React from 'react';
import {AutoSizer as BaseAutoSizer} from 'react-virtualized-auto-sizer';

type Props = {
    children: (size: {height: number; width: number}) => ReactNode;
};

// Renders children only once the available size is known, as react-virtualized-auto-sizer 1.x did.
const AutoSizer = ({children}: Props) => (
    <BaseAutoSizer
        renderProp={({height, width}) => {
            if (height === undefined || width === undefined) {
                return null;
            }

            return children({height, width});
        }}
    />
);

export default AutoSizer;
