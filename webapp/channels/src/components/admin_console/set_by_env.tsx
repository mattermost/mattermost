// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';

export default function SetByEnv(): JSX.Element {
    return (
        <SectionNotice
            type='warning'
            title={
                <FormattedMessage
                    id='admin.set_by_env'
                    defaultMessage='This setting has been set through an environment variable. It cannot be changed through the System Console.'
                />
            }
        />
    );
}
