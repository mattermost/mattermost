// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useLocation} from 'react-router-dom';

import {RefreshIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {PluginV2ApprovalStatus} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';

import LoadingScreen from 'components/loading_screen';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import ApproveDialog from './approve_dialog';
import PluginCard, {groupByPlugin, type ApprovalAction} from './plugin_card';
import RevokeDialog from './revoke_dialog';

import type {SearchableStrings} from '../types';

import './plugin_approvals.scss';

const messages = defineMessages({
    pageTitle: {id: 'admin.plugin_approvals.page_title', defaultMessage: 'Plugin Approvals'},
    panelTitle: {id: 'admin.plugin_approvals.panel_title', defaultMessage: 'Plugin permissions'},
    panelSubtitle: {id: 'admin.plugin_approvals.panel_subtitle', defaultMessage: 'Review what each plugin can do before it runs.'},
    approved: {id: 'admin.plugin_approvals.announce.approved', defaultMessage: '{name} {version} approved.'},
    revoked: {id: 'admin.plugin_approvals.announce.revoked', defaultMessage: 'Approval for {name} {version} revoked.'},
});

export const searchableStrings: SearchableStrings = [
    messages.pageTitle,
    messages.panelTitle,
    messages.panelSubtitle,
];

type Props = {
    isDisabled?: boolean;
};

export default function PluginApprovals({isDisabled = false}: Props) {
    const intl = useIntl();
    const {search} = useLocation();
    const [approvals, setApprovals] = useState<PluginV2ApprovalStatus[]>();
    const [loading, setLoading] = useState(false);
    const [loadError, setLoadError] = useState('');
    const [pluginsDisabled, setPluginsDisabled] = useState(false);
    const [dialog, setDialog] = useState<{action: ApprovalAction; plugin: PluginV2ApprovalStatus}>();
    const [announcement, setAnnouncement] = useState('');
    const cards = useRef(new Map<string, HTMLElement>());
    const linkedPlugin = useRef(new URLSearchParams(search).get('plugin'));
    const finishedPlugin = useRef<string | undefined>(undefined);
    const latestRequest = useRef(0);

    const load = useCallback(async () => {
        const request = ++latestRequest.current;
        setLoading(true);
        try {
            const data = await Client4.getPluginV2Approvals();
            if (request === latestRequest.current) {
                setApprovals(data);
                setLoadError('');
                setPluginsDisabled(false);
            }
            return data;
        } catch (err) {
            if (request === latestRequest.current) {
                const {message, server_error_id: id} = err as {message: string; server_error_id?: string};
                setPluginsDisabled(id === 'app.plugin.disabled.app_error');
                setLoadError(message);
            }
            return undefined;
        } finally {
            if (request === latestRequest.current) {
                setLoading(false);
            }
        }
    }, []);

    useEffect(() => {
        load();
    }, [load]);

    useEffect(() => {
        const card = linkedPlugin.current && approvals && cards.current.get(linkedPlugin.current);
        if (card) {
            linkedPlugin.current = null;
            card.scrollIntoView?.({block: 'start'});
            card.focus({preventScroll: true});
        }
    }, [approvals]);

    const groups = useMemo(() => groupByPlugin(approvals ?? []), [approvals]);
    const waiting = groups.filter((group) => group.versions.some((v) => v.state === 'pending')).length;

    const handleReload = async (plugin: PluginV2ApprovalStatus) => {
        const current = await load();
        return current?.find((p) => (
            p.plugin_id === plugin.plugin_id &&
            p.permissions_sha256 === plugin.permissions_sha256 &&
            p.state !== 'approved'
        ));
    };

    const handleDone = (plugin: PluginV2ApprovalStatus) => {
        finishedPlugin.current = plugin.plugin_id;
        setAnnouncement(intl.formatMessage(
            dialog?.action === 'approve' ? messages.approved : messages.revoked,
            {name: plugin.name, version: plugin.version},
        ));
        load();
    };

    // The button that opened the dialog is gone after a change, so focus moves to the plugin.
    const handleExited = () => {
        setDialog(undefined);
        if (finishedPlugin.current) {
            cards.current.get(finishedPlugin.current)?.focus();
            finishedPlugin.current = undefined;
        }
    };

    const handleAction = (action: ApprovalAction, plugin: PluginV2ApprovalStatus) => {
        setAnnouncement('');
        setDialog({action, plugin});
    };

    const renderBody = () => {
        if (pluginsDisabled) {
            return (
                <SectionNotice
                    type='info'
                    title={
                        <FormattedMessage
                            id='admin.plugin_approvals.plugins_disabled.title'
                            defaultMessage='Plugins are turned off'
                        />
                    }
                    description={
                        <FormattedMessage
                            id='admin.plugin_approvals.plugins_disabled.description'
                            defaultMessage='Turn them on in Plugin Management to review permissions.'
                        />
                    }
                />
            );
        }

        return (
            <>
                {loadError && (
                    <SectionNotice
                        role='alert'
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.plugin_approvals.load_error.title'
                                defaultMessage='Couldn&apos;t load plugin approvals'
                            />
                        }
                        description={loadError}
                    />
                )}
                {!approvals && loading && <LoadingScreen/>}
                {approvals?.length === 0 && (
                    <EmptyState
                        titleLevel={3}
                        title={
                            <FormattedMessage
                                id='admin.plugin_approvals.empty.title'
                                defaultMessage='No plugins to review'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='admin.plugin_approvals.empty.description'
                                defaultMessage='Plugins that ask for permissions appear here after you install them.'
                            />
                        }
                    />
                )}
                {waiting > 0 && (
                    <SectionNotice
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.plugin_approvals.waiting'
                                defaultMessage='{count, plural, one {# plugin needs} other {# plugins need}} your approval'
                                values={{count: waiting}}
                            />
                        }
                    />
                )}
                {groups.map((group) => (
                    <PluginCard
                        key={group.id}
                        group={group}
                        canEdit={!isDisabled}
                        cardRef={(element) => {
                            if (element) {
                                cards.current.set(group.id, element);
                            } else {
                                cards.current.delete(group.id);
                            }
                        }}
                        onAction={handleAction}
                    />
                ))}
            </>
        );
    };

    return (
        <div
            className='wrapper--fixed PluginApprovals'
            data-testid='pluginApprovalsSection'
        >
            <AdminHeader>
                <FormattedMessage {...messages.pageTitle}/>
            </AdminHeader>
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    <div
                        className='sr-only'
                        role='status'
                    >
                        {announcement}
                    </div>
                    <AdminPanel
                        id='plugin_approvals'
                        title={messages.panelTitle}
                        subtitle={messages.panelSubtitle}
                        button={
                            <Button
                                type='button'
                                size='small'
                                emphasis='tertiary'
                                loading={loading}
                                leadingIcon={<Icon glyph={<RefreshIcon/>}/>}
                                onClick={load}
                            >
                                <FormattedMessage
                                    id='admin.plugin_approvals.refresh'
                                    defaultMessage='Refresh'
                                />
                            </Button>
                        }
                    >
                        <div className='PluginApprovals__body'>
                            {renderBody()}
                        </div>
                    </AdminPanel>
                </div>
            </div>
            {dialog?.action === 'approve' && (
                <ApproveDialog
                    plugin={dialog.plugin}
                    onReload={handleReload}
                    onDone={handleDone}
                    onExited={handleExited}
                />
            )}
            {dialog?.action === 'revoke' && (
                <RevokeDialog
                    plugin={dialog.plugin}
                    onDone={handleDone}
                    onExited={handleExited}
                />
            )}
        </div>
    );
}
