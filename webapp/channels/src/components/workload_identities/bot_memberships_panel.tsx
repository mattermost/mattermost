// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';

import {Button} from '@mattermost/compass-ui/components/button';
import {Select} from '@mattermost/compass-ui/components/select';
import {Tag} from '@mattermost/compass-ui/components/tag';

import {
    addBotToChannel,
    addBotToTeam,
    listBotChannelsInTeam,
    listBotTeams,
    listMyTeams,
    listTeamChannels,
    removeBotFromChannel,
} from './api';
import type {TeamOption} from './api';
import {Panel} from './common';
import type {ChannelOption} from './types';
import {ErrorText, Muted, Stack, useLoader, useT} from './util';

interface Props {
    botUserId: string;
    defaultTeamId?: string;
}

export const BotMembershipsPanel: React.FC<Props> = ({botUserId, defaultTeamId}) => {
    const t = useT();
    const myTeams = useLoader<TeamOption[]>(listMyTeams, []);
    const botTeams = useLoader<TeamOption[]>(() => listBotTeams(botUserId), [botUserId]);

    const [selectedTeamId, setSelectedTeamId] = useState(defaultTeamId || '');
    const [selectedChannelId, setSelectedChannelId] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');

    useEffect(() => {
        if (!selectedTeamId && (myTeams.data?.length || 0) > 0) {
            setSelectedTeamId(defaultTeamId || myTeams.data![0].id);
        }
    }, [selectedTeamId, defaultTeamId, myTeams.data]);

    const teamChannels = useLoader<ChannelOption[]>(
        () => (selectedTeamId ? listTeamChannels(selectedTeamId) : Promise.resolve([])),
        [selectedTeamId],
    );
    const botChannels = useLoader<ChannelOption[]>(
        () => (selectedTeamId ? listBotChannelsInTeam(botUserId, selectedTeamId) : Promise.resolve([])),
        [botUserId, selectedTeamId],
    );

    const botTeamIds = new Set((botTeams.data || []).map((tm) => tm.id));
    const botChannelIds = new Set((botChannels.data || []).map((ch) => ch.id));
    const addableChannels = (teamChannels.data || []).filter((ch) => !botChannelIds.has(ch.id));

    useEffect(() => {
        if (addableChannels.length > 0 && !addableChannels.some((ch) => ch.id === selectedChannelId)) {
            setSelectedChannelId(addableChannels[0].id);
        } else if (addableChannels.length === 0) {
            setSelectedChannelId('');
        }
    }, [addableChannels, selectedChannelId]);

    const handleAddTeam = async () => {
        if (!selectedTeamId) {
            return;
        }
        setSaving(true);
        setError('');
        try {
            await addBotToTeam(selectedTeamId, botUserId);
            botTeams.reload();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const handleAddChannel = async () => {
        if (!selectedTeamId || !selectedChannelId) {
            return;
        }
        setSaving(true);
        setError('');
        try {
            if (!botTeamIds.has(selectedTeamId)) {
                await addBotToTeam(selectedTeamId, botUserId);
                botTeams.reload();
            }
            await addBotToChannel(selectedChannelId, botUserId);
            botChannels.reload();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const handleRemoveChannel = async (channelId: string) => {
        setSaving(true);
        setError('');
        try {
            await removeBotFromChannel(channelId, botUserId);
            botChannels.reload();
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setSaving(false);
        }
    };

    const teams = myTeams.data || [];

    return (
        <Panel
            title={t('wi.memberships.title')}
            subtitle={t('wi.memberships.subtitle')}
        >
            <Stack gap='l'>
                <ErrorText message={error}/>

                <div className='wi-chip-list'>
                    {(botTeams.data || []).length > 0 ? (
                        (botTeams.data || []).map((tm) => (
                            <Tag
                                key={tm.id}
                                label={tm.display_name || tm.name}
                                type='info-dim'
                                size='small'
                            />
                        ))
                    ) : (
                        <Muted>{t('wi.memberships.no_teams')}</Muted>
                    )}
                </div>

                {teams.length > 0 && (
                    <div className='wi-audience-add-row'>
                        <Select
                            label={t('wi.memberships.team_label')}
                            value={selectedTeamId}
                            options={teams.map((tm) => ({value: tm.id, label: tm.display_name || tm.name}))}
                            onChange={setSelectedTeamId}
                            data-testid='wi-membership-team'
                        />
                        {selectedTeamId && !botTeamIds.has(selectedTeamId) && (
                            <Button
                                emphasis='secondary'
                                size='small'
                                loading={saving}
                                onClick={handleAddTeam}
                                data-testid='wi-membership-add-team'
                            >
                                {t('wi.memberships.add_team')}
                            </Button>
                        )}
                    </div>
                )}

                {selectedTeamId && (
                    <Stack gap='m'>
                        {addableChannels.length > 0 && (
                            <div className='wi-audience-add-row'>
                                <Select
                                    label={t('wi.memberships.channel_label')}
                                    value={selectedChannelId}
                                    options={addableChannels.map((ch) => ({value: ch.id, label: ch.display_name || ch.name}))}
                                    onChange={setSelectedChannelId}
                                    data-testid='wi-membership-channel'
                                />
                                <Button
                                    emphasis='secondary'
                                    size='small'
                                    loading={saving}
                                    disabled={!selectedChannelId}
                                    onClick={handleAddChannel}
                                    data-testid='wi-membership-add-channel'
                                >
                                    {t('wi.memberships.add_channel')}
                                </Button>
                            </div>
                        )}

                        <div className='wi-chip-list'>
                            {(botChannels.data || []).length > 0 ? (
                                (botChannels.data || []).map((ch) => (
                                    <span
                                        key={ch.id}
                                        className='wi-audience-chip'
                                    >
                                        <span>{ch.display_name || ch.name}</span>
                                        <button
                                            type='button'
                                            className='wi-audience-chip-remove'
                                            aria-label={`Remove ${ch.display_name || ch.name}`}
                                            disabled={saving}
                                            onClick={() => handleRemoveChannel(ch.id)}
                                        >
                                            {'×'}
                                        </button>
                                    </span>
                                ))
                            ) : (
                                <Muted>{t('wi.memberships.no_channels')}</Muted>
                            )}
                        </div>
                    </Stack>
                )}
            </Stack>
        </Panel>
    );
};
