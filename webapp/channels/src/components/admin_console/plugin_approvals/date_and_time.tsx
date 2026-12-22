// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import Timestamp from 'components/timestamp';

export default function DateAndTime({value}: {value: number}) {
    return (
        <Timestamp
            value={value}
            useRelative={false}
            useDate={{year: 'numeric', month: 'short', day: 'numeric'}}
        />
    );
}
