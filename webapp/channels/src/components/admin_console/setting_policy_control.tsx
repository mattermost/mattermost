// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {searchSystemSettingPolicies} from 'mattermost-redux/actions/access_control';
import {getAccessControlSettings} from 'mattermost-redux/selectors/entities/access_control';
import {getLicense, isSystemSettingPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';
import {isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';

import BlockableLink from 'components/admin_console/blockable_link';
import * as Menu from 'components/menu';

import {getHistory} from 'utils/browser_history';
import {LicenseSkus} from 'utils/constants';
import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import type {DispatchFunc} from 'types/store';

import {
    SCOPED_CONFIGURATION_EDIT_ROUTE,
    SCOPED_CONFIGURATION_LIST_ROUTE,
} from './scoped_configuration/settings';

import './setting_policy_control.scss';

type Props = {
    settingKey: string;
};

type LinkedPolicy = {
    id: string;
    name: string;
};

const POLICY_SEARCH_PAGE_SIZE = 100;

export default function SettingPolicyControl({settingKey}: Props) {
    const dispatch = useDispatch<DispatchFunc>();
    const intl = useIntl();

    const isSystemAdmin = useSelector(isCurrentUserSystemAdmin);
    const featureEnabled = useSelector(isSystemSettingPoliciesEnabled);
    const accessControlSettings = useSelector(getAccessControlSettings);
    const license = useSelector(getLicense);

    const hasLicense = license?.IsLicensed === 'true' && (
        isMinimumEnterpriseAdvancedLicense(license) ||
        license.SkuShortName === LicenseSkus.Entry
    );
    const abacEnabled = accessControlSettings?.EnableAttributeBasedAccessControl === true;
    const canManagePolicies = isSystemAdmin && featureEnabled && hasLicense && abacEnabled;

    const [matchingPolicies, setMatchingPolicies] = useState<LinkedPolicy[] | null>(null);

    useEffect(() => {
        if (!canManagePolicies) {
            setMatchingPolicies(null);
            return undefined;
        }

        let cancelled = false;
        const matches: LinkedPolicy[] = [];

        const fetchPage = async (after: string): Promise<void> => {
            const result = await dispatch(searchSystemSettingPolicies('', after, POLICY_SEARCH_PAGE_SIZE));
            if (cancelled) {
                return;
            }
            if (!result?.data) {
                setMatchingPolicies([]);
                return;
            }
            const pagePolicies = result.data.policies || [];
            for (const policy of pagePolicies) {
                if (policy.rules?.some((rule) => rule.actions?.includes(settingKey))) {
                    matches.push({id: policy.id, name: policy.name});
                }
            }
            if (pagePolicies.length < POLICY_SEARCH_PAGE_SIZE) {
                setMatchingPolicies(matches);
                return;
            }
            await fetchPage(pagePolicies[pagePolicies.length - 1].id);
        };

        fetchPage('');

        return () => {
            cancelled = true;
        };
    }, [canManagePolicies, dispatch, settingKey]);

    if (!canManagePolicies || matchingPolicies === null) {
        return null;
    }

    const prefillRoute = `${SCOPED_CONFIGURATION_EDIT_ROUTE}/setting/${encodeURIComponent(settingKey)}`;

    if (matchingPolicies.length === 0) {
        return (
            <div
                className='SettingPolicyControl'
                data-testid={`setting-policy-control-${settingKey}`}
            >
                <BlockableLink
                    to={prefillRoute}
                    className='SettingPolicyControl__link'
                >
                    <i className='icon icon-shield-outline'/>
                    <FormattedMessage
                        id='admin.setting_policy_control.scope_by_policy'
                        defaultMessage='Scope by policy'
                        description='Link shown under a System Console setting when no scoped configuration policy overrides it yet'
                    />
                </BlockableLink>
            </div>
        );
    }

    if (matchingPolicies.length === 1) {
        const single = matchingPolicies[0];
        return (
            <div
                className='SettingPolicyControl'
                data-testid={`setting-policy-control-${settingKey}`}
            >
                <i className='icon icon-shield-outline SettingPolicyControl__icon'/>
                <FormattedMessage
                    id='admin.setting_policy_control.scoped_by_single'
                    defaultMessage='Scoped by policy: {policyLink}'
                    description='Indicator shown under a System Console setting when a single scoped configuration policy overrides it'
                    values={{
                        policyLink: (
                            <BlockableLink
                                to={`${SCOPED_CONFIGURATION_EDIT_ROUTE}/${single.id}`}
                                className='SettingPolicyControl__link'
                            >
                                {single.name}
                            </BlockableLink>
                        ),
                    }}
                />
            </div>
        );
    }

    return (
        <div
            className='SettingPolicyControl'
            data-testid={`setting-policy-control-${settingKey}`}
        >
            <Menu.Container
                menuButton={{
                    id: `setting-policy-menu-btn-${settingKey}`,
                    class: 'SettingPolicyControl__menu-button',
                    children: (
                        <>
                            <i className='icon icon-shield-outline'/>
                            <FormattedMessage
                                id='admin.setting_policy_control.scoped_by_multiple'
                                defaultMessage='Scoped by {count} policies'
                                description='Dropdown button label shown under a System Console setting when multiple scoped configuration policies override it'
                                values={{count: matchingPolicies.length}}
                            />
                            <i className='icon icon-chevron-down'/>
                        </>
                    ),
                }}
                menu={{
                    id: `setting-policy-menu-${settingKey}`,
                    'aria-label': intl.formatMessage({
                        id: 'admin.setting_policy_control.menu_aria',
                        defaultMessage: 'Policies scoping this setting',
                        description: 'Accessible label for the dropdown menu listing policies that override a System Console setting',
                    }),
                }}
            >
                {matchingPolicies.map((policy) => (
                    <Menu.Item
                        key={policy.id}
                        id={`setting-policy-item-${policy.id}`}
                        onClick={() => getHistory().push(`${SCOPED_CONFIGURATION_EDIT_ROUTE}/${policy.id}`)}
                        labels={<span>{policy.name}</span>}
                    />
                ))}
                <Menu.Separator/>
                <Menu.Item
                    id={`setting-policy-view-all-${settingKey}`}
                    onClick={() => getHistory().push(SCOPED_CONFIGURATION_LIST_ROUTE)}
                    labels={
                        <span>
                            <FormattedMessage
                                id='admin.setting_policy_control.view_all'
                                defaultMessage='View all scoped configuration policies'
                                description='Menu item navigating to the full Scoped Configuration policy list'
                            />
                        </span>
                    }
                />
                <Menu.Item
                    id={`setting-policy-create-${settingKey}`}
                    onClick={() => getHistory().push(prefillRoute)}
                    labels={
                        <span>
                            <FormattedMessage
                                id='admin.setting_policy_control.add_another'
                                defaultMessage='Create another policy for this setting'
                                description='Menu item opening the Scoped Configuration editor prefilled with the current setting'
                            />
                        </span>
                    }
                />
            </Menu.Container>
        </div>
    );
}
