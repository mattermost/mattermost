// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {useIntl} from 'react-intl';

import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagSize} from '@mattermost/compass-ui/components/tag';

type Props = {
    className?: string;
    size?: TagSize;
};

const BotTag = ({className = '', size = 'small'}: Props) => {
    const {formatMessage} = useIntl();
    return (
        <Tag
            casing='all-caps'
            size={size}
            className={classNames('Tag', 'BotTag', className)}
            data-testid='bot-tag'
            label={formatMessage({
                id: 'tag.default.bot',
                defaultMessage: 'BOT',
            })}
        />
    );
};

export default BotTag;
