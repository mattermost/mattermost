// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {GenericModal} from '@mattermost/components';
import type {PluginV2ApprovalStatus} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';

type Props = {
    plugin: PluginV2ApprovalStatus;
    onDone: (plugin: PluginV2ApprovalStatus) => void;
    onExited: () => void;
};

export default function RevokeDialog({plugin, onDone, onExited}: Props) {
    const [show, setShow] = useState(true);
    const [submitting, setSubmitting] = useState(false);
    const [error, setError] = useState('');

    const handleRevoke = async () => {
        setSubmitting(true);
        setError('');
        try {
            await Client4.revokePluginV2Permissions(plugin.plugin_id, plugin.permissions_sha256);
            onDone(plugin);
            setShow(false);
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSubmitting(false);
        }
    };

    const handleHide = () => {
        if (!submitting) {
            setShow(false);
        }
    };

    return (
        <GenericModal
            className='PluginApprovals__dialog'
            show={show}
            onExited={onExited}
            onHide={handleHide}
            preventClose={submitting}
            compassDesign={true}
            dataTestId='plugin-revoke-dialog'
            modalHeaderText={
                <FormattedMessage
                    id='admin.plugin_approvals.revoke_dialog.title'
                    defaultMessage='Revoke approval for {name} {version}?'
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
                        type='button'
                        emphasis='primary'
                        destructive={true}
                        loading={submitting}
                        onClick={handleRevoke}
                    >
                        <FormattedMessage
                            id='admin.plugin_approvals.revoke_dialog.confirm'
                            defaultMessage='Revoke approval'
                        />
                    </Button>
                </div>
            }
        >
            <div className='PluginApprovals__dialogBody'>
                {error && (
                    <SectionNotice
                        role='alert'
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.plugin_approvals.revoke_dialog.error'
                                defaultMessage='The approval isn&apos;t revoked'
                            />
                        }
                        description={error}
                    />
                )}
                <p>
                    {plugin.installed ? (
                        <FormattedMessage
                            id='admin.plugin_approvals.revoke_dialog.installed'
                            defaultMessage='{name} stops on all servers and can&apos;t run until you approve it again.'
                            values={{name: plugin.name}}
                        />
                    ) : (
                        <FormattedMessage
                            id='admin.plugin_approvals.revoke_dialog.not_installed'
                            defaultMessage='Version {version} can&apos;t run until you approve it again. The installed version isn&apos;t affected.'
                            values={{version: plugin.version}}
                        />
                    )}
                </p>
            </div>
        </GenericModal>
    );
}
