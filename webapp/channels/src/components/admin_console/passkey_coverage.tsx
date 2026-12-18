// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {PasskeyCoverage as Coverage} from '@mattermost/types/passkeys';

import {Client4} from 'mattermost-redux/client';
import {isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';

import Setting from './setting';

const exportExistsErrorId = 'app.report.start_users_batch_export.job_exists';

type ExportState = 'idle' | 'busy' | 'started' | 'running' | {error: string};

type Props = {
    id: string;
    label: React.ReactNode;
    helpText: React.ReactNode;
};

// The server serves coverage to system admins only, so other console admins see nothing here.
// The label and help text are rendered here rather than through the definition's showTitle,
// which would show them to every console admin.
const PasskeyCoverage = ({id, label, helpText}: Props) => {
    const isSystemAdmin = useSelector(isCurrentUserSystemAdmin);
    const [coverage, setCoverage] = useState<Coverage | null>(null);
    const [loadError, setLoadError] = useState('');
    const [exportState, setExportState] = useState<ExportState>('idle');

    useEffect(() => {
        if (!isSystemAdmin) {
            return;
        }
        Client4.getPasskeyCoverage().then(setCoverage, (err) => setLoadError(err.message));
    }, [isSystemAdmin]);

    const startExport = useCallback(async () => {
        setExportState('busy');
        try {
            await Client4.startPasskeyCoverageExport();
            setExportState('started');
        } catch (err) {
            setExportState(err.server_error_id === exportExistsErrorId ? 'running' : {error: err.message});
        }
    }, []);

    if (!isSystemAdmin) {
        return null;
    }

    return (
        <Setting
            label={label}
            helpText={helpText}
            inputId={id}
        >
            <div style={{display: 'flex', flexDirection: 'column', alignItems: 'flex-start', gap: '8px'}}>
                {coverage && (
                    <p>
                        <FormattedMessage
                            id='admin.passkeys.coverage.count'
                            defaultMessage="{without, number} of {users, number} active users haven't added a passkey."
                            description='System Console > Passkeys: how many of the users who could add a passkey (active users, not bots) have none. {without} and {users} are numbers.'
                            values={{without: coverage.users_without_passkey, users: coverage.users}}
                        />
                    </p>
                )}
                {loadError && (
                    <SectionNotice
                        type='danger'
                        title={(
                            <FormattedMessage
                                id='admin.passkeys.coverage.loadError'
                                defaultMessage='Unable to load passkey coverage: {error}'
                                description="System Console > Passkeys: shown when the passkey coverage count could not be loaded; {error} is the server's error message."
                                values={{error: loadError}}
                            />
                        )}
                    />
                )}
                <Button
                    type='button'
                    emphasis='tertiary'
                    disabled={exportState === 'busy'}
                    onClick={startExport}
                >
                    <FormattedMessage
                        id='admin.passkeys.coverage.export'
                        defaultMessage='Export all users'
                        description='System Console > Passkeys: button that starts a CSV export of every active user with their passkey count.'
                    />
                </Button>
                {(exportState === 'started' || exportState === 'running') && (
                    <SectionNotice
                        type='info'
                        title={exportState === 'started' ? (
                            <FormattedMessage
                                id='admin.passkeys.coverage.exportStarted'
                                defaultMessage='Export started. When it is ready, the System bot sends you the CSV file in a direct message.'
                                description="System Console > Passkeys: shown after the export starts. 'System' is the name of Mattermost's system bot, which sends the file in a direct message."
                            />
                        ) : (
                            <FormattedMessage
                                id='admin.passkeys.coverage.exportRunning'
                                defaultMessage='An export is already in progress. When it is ready, the System bot sends you the CSV file in a direct message.'
                                description="System Console > Passkeys: shown when the admin starts an export while their previous one is still running. 'System' is the name of Mattermost's system bot."
                            />
                        )}
                    />
                )}
                {typeof exportState === 'object' && (
                    <SectionNotice
                        type='danger'
                        title={(
                            <FormattedMessage
                                id='admin.passkeys.coverage.exportError'
                                defaultMessage='Unable to start the export: {error}'
                                description="System Console > Passkeys: shown when the export could not be started; {error} is the server's error message."
                                values={{error: exportState.error}}
                            />
                        )}
                    />
                )}
            </div>
        </Setting>
    );
};

export default PasskeyCoverage;
