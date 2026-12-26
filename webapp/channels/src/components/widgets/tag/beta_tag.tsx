// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {useIntl} from 'react-intl';

import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagSize, TagType} from '@mattermost/compass-ui/components/tag';

type Props = {
    className?: string;
    size?: TagSize;
    type?: TagType;
};

const BetaTag = ({className = '', size = 'small', type = 'info'}: Props) => {
    const {formatMessage} = useIntl();
    return (
        <Tag
            casing='all-caps'
            size={size}
            type={type}
            className={classNames('Tag', 'BetaTag', className)}
            data-testid='beta-tag'
            label={formatMessage({
                id: 'tag.default.beta',
                defaultMessage: 'BETA',
            })}
        />
    );
};

export default BetaTag;
