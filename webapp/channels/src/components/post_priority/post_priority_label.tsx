// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';

import {AlertCircleOutlineIcon, AlertOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagSize} from '@mattermost/compass-ui/components/tag';
import {PostPriority} from '@mattermost/types/posts';

type Props = {
    priority?: PostPriority | '';
    size?: TagSize;
};

export default function PriorityLabel({
    priority,
    ...rest
}: Props) {
    const {formatMessage} = useIntl();

    if (priority === PostPriority.URGENT) {
        return (
            <Tag
                {...rest}
                className='Tag'
                type='danger'
                leadingIcon={<Icon glyph={<AlertOutlineIcon/>}/>}
                label={formatMessage({id: 'post_priority.priority.urgent', defaultMessage: 'Urgent'})}
                casing='all-caps'
                data-testid='post-priority-label'
            />
        );
    }

    if (priority === PostPriority.IMPORTANT) {
        return (
            <Tag
                {...rest}
                className='Tag'
                type='info'
                leadingIcon={<Icon glyph={<AlertCircleOutlineIcon/>}/>}
                label={formatMessage({id: 'post_priority.priority.important', defaultMessage: 'Important'})}
                casing='all-caps'
                data-testid='post-priority-label'
            />
        );
    }

    return null;
}
