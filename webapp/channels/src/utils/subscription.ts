// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {LicenseSkus} from 'utils/constants';

export const getSkuDisplayName = (skuShortName: string, isGovSku: boolean): string => {
    let skuName = '';
    switch (skuShortName) {
    case LicenseSkus.Professional:
        skuName = 'Professional';
        break;
    case LicenseSkus.Starter:
        skuName = 'Starter';
        break;
    case LicenseSkus.Enterprise:
        skuName = 'Enterprise';
        break;
    case LicenseSkus.Entry:
        skuName = 'Entry';
        break;
    case LicenseSkus.EnterpriseAdvanced:
        skuName = 'Enterprise Advanced';
        break;
    default:
        skuName = skuShortName;
        break;
    }

    skuName += isGovSku ? ' Gov' : '';

    return skuName;
};
