// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Tag} from '@mattermost/compass-ui/components/tag';

import {del, get} from './api';
import {ConfirmDialog, Notice, Page, Panel, Table} from './common';
import type {WIMessageKey} from './messages';
import {PolicyEditor} from './policy_editor';
import type {Policy, PolicyMode, PolicyView} from './types';
import {ErrorText, Stack, useLoader, useT} from './util';

type View = {name: 'list'} | {name: 'editor'; policy?: Policy};

const modeTagType: Record<PolicyMode, 'success' | 'warning' | 'default'> = {
    enforce: 'success',
    report_only: 'warning',
    off: 'default',
};

export const PoliciesPage: React.FC = () => {
    const t = useT();
    const [view, setView] = useState<View>({name: 'list'});
    const policies = useLoader(() => get<PolicyView[]>('/policies'));
    const [notice, setNotice] = useState('');
    const [confirmDelete, setConfirmDelete] = useState<Policy | null>(null);

    const appliesSummary = (p: Policy): string => {
        if (p.applies_to.all) {
            return t('wi.policies.applies_all');
        }
        const parts: string[] = [];
        if (p.applies_to.labels?.length) {
            parts.push(t('wi.policies.applies_labels', {values: p.applies_to.labels.join(', ')}));
        }
        if (p.applies_to.owner_groups?.length) {
            parts.push(t('wi.policies.applies_groups', {values: p.applies_to.owner_groups.join(', ')}));
        }
        if (p.applies_to.target_kinds?.length) {
            parts.push(p.applies_to.target_kinds.join(', '));
        }
        return parts.length > 0 ? parts.join(' · ') : '—';
    };

    if (view.name === 'editor') {
        return (
            <PolicyEditor
                policy={view.policy}
                onBack={() => setView({name: 'list'})}
                onDone={() => {
                    setView({name: 'list'});
                    policies.reload();
                }}
            />
        );
    }

    const remove = async (p: Policy) => {
        try {
            await del(`/policies/${p.id}`);
            setConfirmDelete(null);
            policies.reload();
        } catch (err) {
            setConfirmDelete(null);
            setNotice((err as Error).message);
        }
    };

    const list = policies.data || [];
    return (
        <Page
            title={t('wi.nav.policies')}
            subtitle={t('wi.policies.intro')}
            trailing={
                <Button
                    emphasis='primary'
                    size='small'
                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                    onClick={() => setView({name: 'editor'})}
                    data-testid='wi-add-policy'
                >
                    {t('wi.policies.add')}
                </Button>
            }
        >
            <Stack>
                {notice && (
                    <Notice
                        type='danger'
                        title={notice}
                    />
                )}
                <ErrorText message={policies.error}/>
                <Panel loading={policies.loading && !policies.data}>
                    {list.length === 0 && !policies.loading ? (
                        <EmptyState
                            title={t('wi.policies.empty_title')}
                            description={t('wi.policies.empty_description')}
                        />
                    ) : (
                        <Table
                            cols={['80px', '24%', '130px', 'auto', '150px', '140px']}
                            headers={[t('wi.policies.col_order'), t('wi.policies.col_name'), t('wi.policies.col_mode'), t('wi.policies.col_applies'), t('wi.policies.col_would_refuse'), '']}
                            testId='wi-policies-table'
                        >
                            {list.map((p, index) => (
                                <tr key={p.id}>
                                    <td>{p.built_in ? t('wi.policies.last') : index + 1}</td>
                                    <td>
                                        <div className='wi-primary'>{p.name}</div>
                                        {p.built_in && <div className='wi-sub'>{t('wi.policies.built_in')}</div>}
                                    </td>
                                    <td>
                                        <Tag
                                            label={t(`wi.policies.mode_${p.mode}` as WIMessageKey)}
                                            type={modeTagType[p.mode]}
                                            size='small'
                                        />
                                    </td>
                                    <td>{appliesSummary(p)}</td>
                                    <td>
                                        {p.mode === 'report_only' ? t('wi.policies.would_refuse_count', {count: p.report_only_refusals}) : '—'}
                                    </td>
                                    <td>
                                        <div className='wi-actions'>
                                            <Button
                                                emphasis='quaternary'
                                                size='small'
                                                compact={true}
                                                onClick={() => setView({name: 'editor', policy: p})}
                                            >
                                                {t('wi.common.edit')}
                                            </Button>
                                            {!p.built_in && (
                                                <Button
                                                    emphasis='quaternary'
                                                    size='small'
                                                    compact={true}
                                                    destructive={true}
                                                    onClick={() => setConfirmDelete(p)}
                                                >
                                                    {t('wi.common.delete')}
                                                </Button>
                                            )}
                                        </div>
                                    </td>
                                </tr>
                            ))}
                        </Table>
                    )}
                </Panel>
            </Stack>
            <ConfirmDialog
                show={Boolean(confirmDelete)}
                title={t('wi.common.delete')}
                message={confirmDelete ? t('wi.policies.delete_confirm', {name: confirmDelete.name}) : ''}
                confirmLabel={t('wi.common.delete')}
                onConfirm={() => {
                    if (confirmDelete) {
                        remove(confirmDelete);
                    }
                }}
                onCancel={() => setConfirmDelete(null)}
            />
        </Page>
    );
};
