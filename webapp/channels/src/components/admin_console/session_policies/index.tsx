// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {Redirect} from 'react-router-dom';
import type {RouteComponentProps} from 'react-router-dom';

import type {SessionPolicy} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {isAuthPolicyLicensed} from 'components/admin_console/authentication_policies';
import {ConfigDriftBanner} from 'components/admin_console/sign_in_log/auth_status_banners';

import SessionPoliciesList from './session_policies_list';
import SessionPolicyEditor from './session_policy_editor';

type PageProps = {
    license?: ClientLicense;
    disabled?: boolean;
};

type ViewState =
    {mode: 'list'} |
    {mode: 'create'} |
    {mode: 'edit'; policy: SessionPolicy};

export default function SessionPoliciesPage({license, disabled}: PageProps) {
    const [view, setView] = useState<ViewState>({mode: 'list'});
    const licensed = isAuthPolicyLicensed(license);

    const handleCreate = () => {
        setView({mode: 'create'});
    };

    const handleEdit = (policy: SessionPolicy) => {
        setView({mode: 'edit', policy});
    };

    const backToList = () => {
        setView({mode: 'list'});
    };

    const banner = <ConfigDriftBanner/>;

    return (
        <div className='wrapper--fixed'>
            {view.mode === 'list' ? (
                <SessionPoliciesList
                    licensed={licensed}
                    disabled={disabled}
                    banner={banner}
                    onCreatePolicy={handleCreate}
                    onEditPolicy={handleEdit}
                />
            ) : (
                <SessionPolicyEditor
                    policy={view.mode === 'edit' ? view.policy : undefined}
                    licensed={licensed}
                    disabled={disabled}
                    banner={banner}
                    onSaved={backToList}
                    onCancel={backToList}
                />
            )}
        </div>
    );
}

export const SessionLengthsRedirect: React.FC<RouteComponentProps> = ({match}) => (
    <Redirect to={match.url.replace(/environment\/session_lengths\/?$/, 'authentication/session_policies')}/>
);
