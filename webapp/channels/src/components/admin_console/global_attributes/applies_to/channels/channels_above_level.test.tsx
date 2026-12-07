// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {PropertyBoundsBreaches} from '@mattermost/types/properties';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';

import {ChannelsAboveLevelNotice, loadChannelsAboveLevel} from './channels_above_level';
import type {ChannelsAboveLevel} from './channels_above_level';

import {fetchBoundsBreaches} from '../../utils';

jest.mock('../../utils', () => ({
    __esModule: true,
    fetchBoundsBreaches: jest.fn(),
}));

const mockedFetch = jest.mocked(fetchBoundsBreaches);

const request = {field: {id: 'channel_field', bounds: [{operator: 'at_or_below', reference: 'parent'}]}};

function result(counts: Record<string, number> | null): PropertyBoundsBreaches {
    return {total_count: 0, target_type_counts: counts, breaches: [], targets: null};
}

function breaches(overrides: Partial<ChannelsAboveLevel> = {}): ChannelsAboveLevel {
    return {request, level: 'SECRET', channels: 2, posts: 0, optionNames: {}, ...overrides};
}

describe('loadChannelsAboveLevel', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    it('reads the channel and post counts of the refused change', async () => {
        mockedFetch.mockResolvedValue(result({channel: 3, post: 4, user: 1}));

        const loaded = await loadChannelsAboveLevel({request, level: 'SECRET', optionNames: {}});

        expect(mockedFetch).toHaveBeenCalledWith(request, 0, 1);
        expect(loaded).toEqual({request, level: 'SECRET', optionNames: {}, channels: 3, posts: 4});
    });

    it('gives nothing when no channel or post is above the level', async () => {
        mockedFetch.mockResolvedValue(result({user: 2}));
        expect(await loadChannelsAboveLevel({request, level: 'SECRET', optionNames: {}})).toBeNull();

        mockedFetch.mockResolvedValue(result(null));
        expect(await loadChannelsAboveLevel({request, level: 'SECRET', optionNames: {}})).toBeNull();
    });

    it('gives nothing when the read fails', async () => {
        mockedFetch.mockRejectedValue(new Error('403'));
        expect(await loadChannelsAboveLevel({request, level: 'SECRET', optionNames: {}})).toBeNull();
    });
});

describe('ChannelsAboveLevelNotice', () => {
    it('says how many channels a refused limit leaves above the level', () => {
        renderWithContext(
            <ChannelsAboveLevelNotice
                breaches={breaches()}
                kind='limit'
            />,
        );

        expect(screen.getByText('2 channels are above SECRET')).toBeInTheDocument();
        expect(screen.getByText('This limit can\'t be saved until they are lowered to SECRET or below.')).toBeInTheDocument();
    });

    it('says the server level waits for those channels', () => {
        renderWithContext(
            <ChannelsAboveLevelNotice
                breaches={breaches({channels: 1})}
                kind='server_level'
            />,
        );

        expect(screen.getByText('1 channel is above SECRET')).toBeInTheDocument();
        expect(screen.getByText('The server level can\'t be set to SECRET until that one is lowered.')).toBeInTheDocument();
    });

    it('counts posts when no channel is above the level', () => {
        renderWithContext(
            <ChannelsAboveLevelNotice
                breaches={breaches({channels: 0, posts: 5})}
                kind='server_level'
            />,
        );

        expect(screen.getByText('5 posts are above SECRET')).toBeInTheDocument();
    });

    it('opens the list of those channels', async () => {
        const shown = breaches();
        const {store} = renderWithContext(
            <ChannelsAboveLevelNotice
                breaches={shown}
                kind='limit'
            />,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Review channels'}));

        const modal = store.getState().views.modals.modalState[ModalIdentifiers.GLOBAL_ATTRIBUTE_CHANNELS_ABOVE_LEVEL];
        expect(modal.open).toBe(true);
        expect(modal.dialogProps).toEqual({breaches: shown, kind: 'limit'});
    });
});
