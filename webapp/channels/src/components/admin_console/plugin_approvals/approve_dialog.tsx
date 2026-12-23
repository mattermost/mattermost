// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useId, useRef, useState} from 'react';
import {FormattedList, FormattedMessage, useIntl} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {Scrollbar} from '@mattermost/compass-ui/components/scrollbar';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import {GenericModal} from '@mattermost/components';
import type {PluginV2ApprovalStatus} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';

import PermissionList, {permissionName} from './permission_list';
import {PRIVILEGED_TIER, givesFullControl, isV1Plugin} from './permission_messages';

type Props = {
    plugin: PluginV2ApprovalStatus;

    // Loads the list again and returns the version as it is now, if it still waits for approval.
    onReload: (plugin: PluginV2ApprovalStatus) => Promise<PluginV2ApprovalStatus | undefined>;
    onDone: (plugin: PluginV2ApprovalStatus) => void;
    onExited: () => void;
};

// Compass takes the scroll area out of the tab order, and SimpleBar names it in English.
function makeKeyboardScrollable(node: HTMLElement | null) {
    if (node) {
        node.tabIndex = 0;
        node.setAttribute('aria-labelledby', 'genericModalLabel');
    }
}

export default function ApproveDialog({plugin: initialPlugin, onReload, onDone, onExited}: Props) {
    const intl = useIntl();
    const formId = useId();
    const [plugin, setPlugin] = useState(initialPlugin);
    const [show, setShow] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState('');
    const [gone, setGone] = useState(false);
    const [typedId, setTypedId] = useState('');
    const [leftField, setLeftField] = useState(false);

    // The admin may have scrolled past the top of a long list.
    const top = useRef<HTMLFormElement>(null);
    useEffect(() => {
        if (error) {
            top.current?.scrollIntoView?.({block: 'start'});
        }
    }, [error]);

    const isPrivileged = plugin.risk_tier === PRIVILEGED_TIER;
    const matches = typedId === plugin.plugin_id;
    const showMismatch = leftField && typedId !== '' && !matches;
    const canSubmit = !gone && (!isPrivileged || matches);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        if (submitting || !canSubmit) {
            return;
        }
        setSubmitting(true);
        setError('');
        try {
            await Client4.approvePluginV2Permissions(plugin.plugin_id, {
                permissions_sha256: plugin.permissions_sha256,
                review_digest: plugin.review_digest,
                ...(isPrivileged && {confirm_plugin_id: typedId}),
            });
            onDone(plugin);
            setShow(false);
        } catch (err) {
            const {message, status_code: status} = err as {message: string; status_code?: number};
            if (status === 409 || status === 404) {
                const current = await onReload(plugin);
                if (current) {
                    setPlugin(current);
                } else {
                    setGone(true);
                }
                setTypedId('');
                setLeftField(false);
            }
            setError(message);
        } finally {
            setSubmitting(false);
        }
    };

    const handleHide = () => {
        if (!submitting) {
            setShow(false);
        }
    };

    const privilegedNames = plugin.permissions.
        filter((p) => p.tier === PRIVILEGED_TIER && p.change !== 'removed').
        map((p) => permissionName(p, intl));

    let outcome = (
        <FormattedMessage
            id='admin.plugin_approvals.approve_dialog.stays_off'
            defaultMessage='The plugin stays off until you enable it in Plugin Management.'
        />
    );
    if (!plugin.installed) {
        outcome = (
            <FormattedMessage
                id='admin.plugin_approvals.approve_dialog.not_installed'
                defaultMessage='This doesn&apos;t install the upgrade. Install version {version} again after you approve.'
                values={{version: plugin.version}}
            />
        );
    } else if (plugin.enabled) {
        outcome = (
            <FormattedMessage
                id='admin.plugin_approvals.approve_dialog.restarts'
                defaultMessage='The plugin restarts on all servers after you approve.'
            />
        );
    }

    return (
        <GenericModal
            className='PluginApprovals__dialog'
            show={show}
            onExited={onExited}
            onHide={handleHide}
            preventClose={submitting}
            compassDesign={true}
            bodyPadding={false}
            footerDivider={true}
            dataTestId='plugin-approve-dialog'
            modalHeaderText={
                <FormattedMessage
                    id='admin.plugin_approvals.approve_dialog.title'
                    defaultMessage='Approve {name} {version}?'
                    values={{name: plugin.name, version: plugin.version}}
                />
            }
            footerContent={
                <div className='PluginApprovals__dialogFooter'>
                    <Button
                        type='button'
                        emphasis='tertiary'
                        disabled={submitting}
                        onClick={handleHide}
                    >
                        <FormattedMessage
                            id='admin.plugin_approvals.dialog.cancel'
                            defaultMessage='Cancel'
                        />
                    </Button>
                    <Button
                        type='submit'
                        form={formId}
                        emphasis='primary'
                        loading={submitting}
                        disabled={!canSubmit}
                    >
                        <FormattedMessage
                            id='admin.plugin_approvals.approve_dialog.confirm'
                            defaultMessage='Approve plugin'
                        />
                    </Button>
                </div>
            }
        >
            <Scrollbar
                ref={makeKeyboardScrollable}
                className='PluginApprovals__dialogScroll'
                alwaysVisible={true}
                size='wide'
            >
                <form
                    ref={top}
                    id={formId}
                    className='PluginApprovals__dialogBody'
                    onSubmit={handleSubmit}
                >
                    {error && (
                        <SectionNotice
                            role='alert'
                            type='danger'
                            title={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.error'
                                    defaultMessage='{name} isn&apos;t approved'
                                    values={{name: plugin.name}}
                                />
                            }
                            description={error}
                        />
                    )}
                    {isPrivileged && isV1Plugin(plugin.permissions) && (
                        <SectionNotice
                            type='danger'
                            title={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.full_config.title'
                                    defaultMessage='This plugin gets all secrets and full control of the server'
                                />
                            }
                            description={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.full_config.description'
                                    defaultMessage='It gets the whole Mattermost configuration, including the database address and password, the S3 keys and all other secrets. It can read, change and delete everything in the database, including private messages and user accounts. Approve it only if you trust it completely.'
                                />
                            }
                        />
                    )}
                    {isPrivileged && !isV1Plugin(plugin.permissions) && (givesFullControl(plugin.permissions) ? (
                        <SectionNotice
                            type='danger'
                            title={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.full_control.title'
                                    defaultMessage='This plugin gets full control of the server'
                                />
                            }
                            description={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.full_control.description'
                                    defaultMessage='It can read and change everything in the Mattermost database, including making someone a system admin.'
                                />
                            }
                        />
                    ) : (
                        <SectionNotice
                            type='danger'
                            title={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.privileged.title'
                                    defaultMessage='This plugin asks for Privileged permissions'
                                />
                            }
                            description={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.privileged.description'
                                    defaultMessage='Approve it only if you trust its author with: {permissions}.'
                                    values={{permissions: <FormattedList value={privilegedNames}/>}}
                                />
                            }
                        />
                    ))}
                    <p>
                        <FormattedMessage
                            id='admin.plugin_approvals.approve_dialog.permissions'
                            defaultMessage='{name} will be able to:'
                            values={{name: plugin.name}}
                        />
                    </p>
                    <PermissionList permissions={plugin.permissions}/>
                    <p>{outcome}</p>
                    {isPrivileged && !gone && (
                        <TextInput
                            required={true}
                            autoComplete='off'
                            spellCheck={false}
                            value={typedId}
                            disabled={submitting}
                            label={
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.plugin_id'
                                    defaultMessage='Plugin ID *'
                                />
                            }
                            messageTone={showMismatch ? 'error' : 'info'}
                            message={showMismatch ? (
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.plugin_id_mismatch'
                                    defaultMessage='The plugin ID doesn&apos;t match. Type {id}.'
                                    values={{id: plugin.plugin_id}}
                                />
                            ) : (
                                <FormattedMessage
                                    id='admin.plugin_approvals.approve_dialog.plugin_id_help'
                                    defaultMessage='Type {id} to approve.'
                                    values={{id: <strong>{plugin.plugin_id}</strong>}}
                                />
                            )}
                            onChange={(e) => {
                                setTypedId(e.target.value);
                                setLeftField(false);
                            }}
                            onBlur={() => setLeftField(true)}
                        />
                    )}
                </form>
            </Scrollbar>
        </GenericModal>
    );
}
