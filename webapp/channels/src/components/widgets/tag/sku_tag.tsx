// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useMemo} from 'react';

import {MattermostIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagSize} from '@mattermost/compass-ui/components/tag';

import {LicenseSkus} from 'utils/constants';

type Props = {
    className?: string;
    size?: TagSize;
    sku: LicenseSkus;
};

export function licenseSkuToLabel(sku: LicenseSkus): string {
    switch (sku) {
    case LicenseSkus.Starter:
        return 'STARTER';
    case LicenseSkus.Professional:
        return 'PROFESSIONAL';
    case LicenseSkus.Enterprise:
        return 'ENTERPRISE';
    case LicenseSkus.E10:
        return 'ENTERPRISE E10';
    case LicenseSkus.E20:
        return 'ENTERPRISE E20';
    case LicenseSkus.EnterpriseAdvanced:
        return 'ENTERPRISE ADVANCED';
    case LicenseSkus.Entry:
        return 'ENTRY';
    default:
        return 'UNKNOWN';
    }
}

const SkuTag = ({className = '', size = 'small', sku}: Props) => {
    const namedSku = useMemo(() => licenseSkuToLabel(sku), [sku]);

    return (
        <Tag
            className={classNames('Tag', 'SkuTag', className)}
            data-testid='sku-tag'
            leadingIcon={<Icon glyph={<MattermostIcon/>}/>}
            size={size}
            label={namedSku}
        />
    );
};

export default SkuTag;
