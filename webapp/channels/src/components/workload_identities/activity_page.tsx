// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';

import {AdminPanelFooter} from '@mattermost/compass-ui/components/admin-panel-footer';
import {Button} from '@mattermost/compass-ui/components/button';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Select} from '@mattermost/compass-ui/components/select';
import {Switch} from '@mattermost/compass-ui/components/switch';
import {Tag} from '@mattermost/compass-ui/components/tag';

import {get} from './api';
import {Page, Panel, Table} from './common';
import type {ActivityEvent, Identity} from './types';
import {ErrorText, Stack, TimeCell, useLoader, useT} from './util';

const PAGE_SIZE = 50;
const ALL = 'all';

export const ActivityPage: React.FC = () => {
    const t = useT();
    const [identityId, setIdentityId] = useState(ALL);
    const [result, setResult] = useState(ALL);
    const [reportOnly, setReportOnly] = useState(false);
    const [offset, setOffset] = useState(0);

    const query = new URLSearchParams({limit: String(PAGE_SIZE), offset: String(offset)});
    if (identityId !== ALL) {
        query.set('identity_id', identityId);
    }
    if (result !== ALL) {
        query.set('result', result);
    }
    if (reportOnly) {
        query.set('report_only', 'true');
    }

    const queryStr = query.toString();
    const events = useLoader(() => get<ActivityEvent[]>(`/activity?${queryStr}`), [queryStr]);
    const identities = useLoader(() => get<Identity[]>('/identities'));

    const list = events.data || [];
    const showFooter = offset > 0 || list.length >= PAGE_SIZE;

    return (
        <Page
            title={t('wi.nav.activity')}
            subtitle={t('wi.activity.intro')}
        >
            <Stack>
                <ErrorText message={events.error}/>
                <Panel
                    loading={events.loading && !events.data}
                    footer={showFooter ? (
                        <AdminPanelFooter
                            leftActions={
                                <div className='wi-form-footer'>
                                    <Button
                                        emphasis='tertiary'
                                        size='small'
                                        disabled={offset === 0}
                                        onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                                    >
                                        {t('wi.activity.previous')}
                                    </Button>
                                    <Button
                                        emphasis='tertiary'
                                        size='small'
                                        disabled={list.length < PAGE_SIZE}
                                        onClick={() => setOffset(offset + PAGE_SIZE)}
                                    >
                                        {t('wi.activity.next')}
                                    </Button>
                                </div>
                            }
                        />
                    ) : undefined}
                >
                    <div className='wi-filters'>
                        <div className='wi-filter-item'>
                            <Select
                                label={t('wi.activity.filter_identity')}
                                value={identityId}
                                options={[{value: ALL, label: t('wi.activity.all')}, ...(identities.data || []).map((i) => ({value: i.id, label: i.name}))]}
                                onChange={(value) => {
                                    setOffset(0);
                                    setIdentityId(value);
                                }}
                            />
                        </div>
                        <div className='wi-filter-item'>
                            <Select
                                label={t('wi.activity.filter_result')}
                                value={result}
                                options={[
                                    {value: ALL, label: t('wi.activity.all')},
                                    {value: 'allowed', label: t('wi.activity.result_allowed')},
                                    {value: 'refused', label: t('wi.activity.result_refused')},
                                ]}
                                onChange={(value) => {
                                    setOffset(0);
                                    setResult(value);
                                }}
                            />
                        </div>
                        <div className='wi-filters-switch'>
                            <Switch
                                checked={reportOnly}
                                onChange={(e) => {
                                    setOffset(0);
                                    setReportOnly(e.target.checked);
                                }}
                            >
                                {t('wi.activity.report_only_filter')}
                            </Switch>
                        </div>
                    </div>
                    {list.length === 0 && !events.loading ? (
                        <EmptyState
                            title={t('wi.activity.empty_title')}
                            description={t('wi.activity.empty_description')}
                        />
                    ) : (
                        <Table
                            className='wi-table--log'
                            cols={['124px', '20%', '20%', '130px', 'auto']}
                            headers={[t('wi.activity.col_time'), t('wi.activity.col_identity'), t('wi.activity.col_request'), t('wi.activity.col_result'), t('wi.activity.col_detail')]}
                            testId='wi-activity-table'
                        >
                            {list.map((e) => {
                                const via = [e.method_name, e.issuer_name].filter(Boolean).join(' · ');
                                const detail = e.reason || e.report_only_reason;
                                return (
                                    <tr key={e.id}>
                                        <td><TimeCell millis={e.timestamp}/></td>
                                        <td>
                                            <div className='wi-primary'>{e.identity_name || '—'}</div>
                                            {via && (
                                                <div
                                                    className='wi-sub'
                                                    title={via}
                                                >
                                                    {via}
                                                </div>
                                            )}
                                        </td>
                                        <td>
                                            <code
                                                className='wi-subject'
                                                title={e.subject_truncated}
                                            >
                                                {e.subject_truncated || '—'}
                                            </code>
                                            {e.target_ref && <div className='wi-sub'>{`→ ${e.target_ref}`}{e.count > 1 ? ` ×${e.count}` : ''}</div>}
                                        </td>
                                        <td>
                                            <div className='wi-tags'>
                                                <Tag
                                                    label={e.result === 'allowed' ? t('wi.activity.result_allowed') : t('wi.activity.result_refused')}
                                                    type={e.result === 'allowed' ? 'success' : 'danger'}
                                                    size='small'
                                                />
                                                {e.report_only_result && (
                                                    <Tag
                                                        label={t('wi.activity.would_refuse')}
                                                        type='warning'
                                                        size='small'
                                                    />
                                                )}
                                            </div>
                                        </td>
                                        <td>
                                            {detail ? (
                                                <div
                                                    className='wi-clamp'
                                                    title={detail}
                                                >
                                                    {detail}
                                                </div>
                                            ) : '—'}
                                            {e.policy_name && <div className='wi-sub'>{t('wi.activity.policy', {name: e.policy_name})}</div>}
                                        </td>
                                    </tr>
                                );
                            })}
                        </Table>
                    )}
                </Panel>
            </Stack>
        </Page>
    );
};
