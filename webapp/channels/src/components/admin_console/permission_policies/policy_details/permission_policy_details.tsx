// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useCallback, useRef, type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {AccessControlPolicy} from '@mattermost/types/access_control';
import type {AccessControlSettings} from '@mattermost/types/config';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BlockableLink from 'components/admin_console/blockable_link';
import PermissionPolicyEditor, {
    SYSTEM_PERMISSION_POLICIES_PATH,
    buildRulesWithActions,
    getPermissionActions,
    type PermissionPolicyRule,
} from 'components/permission_policy_editor/permission_policy_editor';
import AdminHeader from 'components/widgets/admin_console/admin_header';

import {getHistory} from 'utils/browser_history';

import {AVAILABLE_ROLES} from '../roles';

import './permission_policy_details.scss';

const SYSTEM_OWNER_SCOPE = {type: 'system'} as const;

interface PolicyActions {
    fetchPolicy: (id: string) => Promise<ActionResult>;
    createPolicy: (policy: AccessControlPolicy) => Promise<ActionResult>;
    deletePolicy: (id: string) => Promise<ActionResult>;
    setNavigationBlocked: (blocked: boolean) => void;
}

export interface PermissionPolicyDetailsProps {
    policy?: AccessControlPolicy;
    policyId?: string;
    accessControlSettings: AccessControlSettings;
    sessionAttributesEnabled: boolean;
    actions: PolicyActions;
}

function PermissionPolicyDetails({
    policy,
    policyId,
    actions,
    accessControlSettings,
    sessionAttributesEnabled,
}: PermissionPolicyDetailsProps): JSX.Element {
    // The expression is not seeded from `policy`: the list leaves the search
    // endpoint's copy in the store, and search returns rules in their stored
    // form — a rank comparison is stored desugared as `_rank_ge(...)`, which
    // /cel/visual_ast rejects, so the editor would fire a doomed parse on mount.
    // fetchPolicy below is the only source; it also sets the name, role and
    // permissions seeded here.
    const [initialRule, setInitialRule] = useState<PermissionPolicyRule>({
        name: policy?.name || '',
        role: policy?.roles?.[0] || 'system_user',
        expression: '',
        actions: getPermissionActions(policy?.rules || []),
    });
    const [pageLoaded, setPageLoaded] = useState(false);
    const [loadError, setLoadError] = useState<string | undefined>(undefined);

    const {formatMessage} = useIntl();

    // Counts loads so a response for an earlier policyId (browser history moved
    // on while it was pending) can't seed the editor of the current one.
    const latestLoad = useRef(0);

    useEffect(() => {
        // The editor reads its rule on mount, so it waits for the current load.
        const loadId = ++latestLoad.current;
        setPageLoaded(false);
        loadPolicy(loadId).finally(() => {
            if (loadId === latestLoad.current) {
                setPageLoaded(true);
            }
        });
    }, [policyId]);

    const loadPolicy = async (loadId: number): Promise<void> => {
        setLoadError(undefined);
        if (!policyId) {
            return;
        }
        const result = await actions.fetchPolicy(policyId);
        if (loadId !== latestLoad.current) {
            return;
        }
        if (result.error) {
            setLoadError(result.error.message || formatMessage({
                id: 'admin.permission_policies.edit.error.load',
                defaultMessage: 'Failed to load policy',
            }));
            return;
        }
        const loaded: AccessControlPolicy | undefined = result.data;
        const rules = loaded?.rules || [];
        setInitialRule({
            name: loaded?.name || '',
            role: loaded?.roles?.[0] || 'system_user',
            expression: rules[0]?.expression || '',
            actions: getPermissionActions(rules),
        });
    };

    const handleSave = useCallback((rule: PermissionPolicyRule) => actions.createPolicy({
        id: policyId || '',
        name: rule.name,
        rules: buildRulesWithActions(rule.expression, rule.actions),
        roles: [rule.role],
        type: 'permission',
    }), [actions, policyId]);

    const handleDelete = useCallback(() => actions.deletePolicy(policyId || ''), [actions, policyId]);

    const goToList = useCallback(() => getHistory().push(SYSTEM_PERMISSION_POLICIES_PATH), []);

    return (
        <div className='wrapper--fixed PermissionPolicySettings'>
            <AdminHeader withBackButton={true}>
                <div>
                    <BlockableLink
                        to={SYSTEM_PERMISSION_POLICIES_PATH}
                        className='fa fa-angle-left back'
                    />
                    <FormattedMessage
                        id='admin.permission_policies.edit.title'
                        defaultMessage='Attribute-Based Permission Policy'
                    />
                </div>
            </AdminHeader>
            {pageLoaded && loadError !== undefined && (
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'>
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='danger'
                                title={formatMessage({
                                    id: 'admin.permission_policies.edit.error.load',
                                    defaultMessage: 'Failed to load policy',
                                })}
                                description={loadError}
                            />
                        </div>
                    </div>
                </div>
            )}
            {pageLoaded && loadError === undefined && (
                <PermissionPolicyEditor
                    key={policyId}
                    ownerScope={SYSTEM_OWNER_SCOPE}
                    roles={AVAILABLE_ROLES}
                    policyId={policyId}
                    initialRule={initialRule}
                    accessControlSettings={accessControlSettings}
                    sessionAttributesEnabled={sessionAttributesEnabled}
                    onSave={handleSave}
                    onDelete={handleDelete}
                    onDeleted={goToList}
                    onBack={goToList}
                    onDirtyChange={actions.setNavigationBlocked}
                />
            )}
            {!pageLoaded && (
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'/>
                </div>
            )}
        </div>
    );
}

export default PermissionPolicyDetails;
