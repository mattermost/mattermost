// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {AuthenticationPolicy, SessionPolicy} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';

import {ConfigDriftBanner} from 'components/admin_console/sign_in_log/auth_status_banners';

import {getLicenseTier, LicenseSkus} from 'utils/constants';
import {getSiteURL} from 'utils/url';

import AuthenticationPoliciesList from './authentication_policies_list';
import AuthenticationPolicyEditor from './authentication_policy_editor';
import EmergencyAccessEditor from './emergency_access_editor';
import {errorText} from './labels';

import './auth_console.scss';

type PageProps = {
    license?: ClientLicense;
    isCurrentUserSystemAdmin?: boolean;
    disabled?: boolean;
};

type ViewState =
    {mode: 'list'} |
    {mode: 'create'} |
    {mode: 'edit'; policy: AuthenticationPolicy} |
    {mode: 'emergency'; policy: AuthenticationPolicy};

export function isAuthPolicyLicensed(license?: ClientLicense): boolean {
    return license?.IsLicensed === 'true' && getLicenseTier(license.SkuShortName) >= getLicenseTier(LicenseSkus.Enterprise);
}

export function isEnterpriseAdvancedOnly(license?: ClientLicense): boolean {
    return license?.IsLicensed === 'true' && license.SkuShortName === LicenseSkus.EnterpriseAdvanced;
}

export default function AuthenticationPoliciesPage({license, isCurrentUserSystemAdmin, disabled}: PageProps) {
    const [view, setView] = useState<ViewState>({mode: 'list'});
    const [sessionPolicies, setSessionPolicies] = useState<SessionPolicy[]>([]);
    const licensed = isAuthPolicyLicensed(license);
    const enterpriseAdvanced = isEnterpriseAdvancedOnly(license);

    const loadSessionPolicies = useCallback(async () => {
        try {
            const list = await Client4.getSessionPolicies();
            setSessionPolicies(list);
        } catch {
            setSessionPolicies([]);
        }
    }, []);

    const handleCreate = useCallback(async () => {
        await loadSessionPolicies();
        setView({mode: 'create'});
    }, [loadSessionPolicies]);

    const handleEdit = useCallback(async (policy: AuthenticationPolicy) => {
        if (policy.built_in === 'emergency_access') {
            setView({mode: 'emergency', policy});
            return;
        }
        await loadSessionPolicies();
        setView({mode: 'edit', policy});
    }, [loadSessionPolicies]);

    const backToList = useCallback(() => {
        setView({mode: 'list'});
    }, []);

    const banner = <ConfigDriftBanner/>;

    return (
        <div className='wrapper--fixed'>
            {view.mode === 'list' && (
                <AuthenticationPoliciesList
                    licensed={licensed}
                    disabled={disabled}
                    banner={banner}
                    onCreatePolicy={handleCreate}
                    onEditPolicy={handleEdit}
                />
            )}
            {(view.mode === 'create' || view.mode === 'edit') && (
                <AuthenticationPolicyEditor
                    policy={view.mode === 'edit' ? view.policy : undefined}
                    sessionPolicies={sessionPolicies}
                    licensed={licensed}
                    disabled={disabled}
                    enterpriseAdvanced={enterpriseAdvanced}
                    banner={banner}
                    onSaved={backToList}
                    onCancel={backToList}
                />
            )}
            {view.mode === 'emergency' && (
                <EmergencyAccessEditor
                    policy={view.policy}
                    isSystemAdmin={Boolean(isCurrentUserSystemAdmin)}
                    siteUrl={getSiteURL()}
                    banner={banner}
                    onBack={backToList}
                    onSaved={backToList}
                />
            )}
        </div>
    );
}

export function EmergencyAccessPage({isCurrentUserSystemAdmin}: {isCurrentUserSystemAdmin?: boolean}) {
    const {formatMessage} = useIntl();
    const [policy, setPolicy] = useState<AuthenticationPolicy | null>(null);
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        Client4.getAuthenticationPolicies().
            then((list) => {
                const found = list.find((p) => p.built_in === 'emergency_access') ?? null;
                if (!found) {
                    setError(formatMessage({id: 'admin.emergency_access.not_found', defaultMessage: 'The Emergency access policy was not found.'}));
                    return;
                }
                setPolicy(found);
            }).
            catch((err: unknown) => {
                setError(errorText(err, formatMessage({id: 'admin.emergency_access.load_failed', defaultMessage: 'The Emergency access policy could not be loaded.'})));
            });
    }, [formatMessage]);

    if (policy) {
        return (
            <div className='wrapper--fixed'>
                <EmergencyAccessEditor
                    policy={policy}
                    isSystemAdmin={Boolean(isCurrentUserSystemAdmin)}
                    siteUrl={getSiteURL()}
                    banner={<ConfigDriftBanner/>}
                    onSaved={setPolicy}
                />
            </div>
        );
    }

    return (
        <div className='wrapper--fixed'>
            <div className='AuthConsolePage'>
                <AdminConsoleHeader
                    title={
                        <FormattedMessage
                            id='admin.emergency_access.title'
                            defaultMessage='Emergency access'
                        />
                    }
                />
                <div className='AuthConsolePage__content'>
                    <ConfigDriftBanner/>
                    {error && (
                        <SectionNotice
                            role='alert'
                            type='danger'
                            title={
                                <FormattedMessage
                                    id='admin.emergency_access.error_title'
                                    defaultMessage='Error'
                                />
                            }
                            description={error}
                        />
                    )}
                </div>
            </div>
        </div>
    );
}
