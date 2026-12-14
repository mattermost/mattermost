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
    const total = Object.values(counts ?? {}).reduce((sum, n) => sum + n, 0);
    return {total_count: total, target_type_counts: counts, breaches: [], targets: null};
}

function breaches(overrides: Partial<ChannelsAboveLevel> = {}): ChannelsAboveLevel {
    return {request, level: 'SECRET', channels: 2, posts: 0, others: 0, optionNames: {}, ...overrides};
}

describe('loadChannelsAboveLevel', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    it('reads the channel, post and other counts of the refused change', async () => {
        mockedFetch.mockResolvedValue(result({channel: 3, post: 4, user: 1}));

        const loaded = await loadChannelsAboveLevel({request, level: 'SECRET', optionNames: {}});

        expect(mockedFetch).toHaveBeenCalledWith(request, 0, 1);
        expect(loaded).toEqual({request, level: 'SECRET', optionNames: {}, channels: 3, posts: 4, others: 1});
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

    it('says what to lower, with no list to review, when only posts are above the level', () => {
        renderWithContext(
            <ChannelsAboveLevelNotice
                breaches={breaches({channels: 0, posts: 5})}
                kind='server_level'
            />,
        );

        expect(screen.getByText('5 posts are above SECRET')).toBeInTheDocument();
        expect(screen.getByText('5 posts in channels with no value are marked above SECRET. Lower them before setting the server level to SECRET.')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Review channels'})).not.toBeInTheDocument();
    });

    it('says how many other values are above the level too', () => {
        const {rerender} = renderWithContext(
            <ChannelsAboveLevelNotice
                breaches={breaches({others: 3})}
                kind='limit'
            />,
        );
        expect(screen.getByText(/3 other values \(users\) are above SECRET too; they aren't listed here\./)).toBeInTheDocument();

        rerender(
            <ChannelsAboveLevelNotice
                breaches={breaches()}
                kind='limit'
            />,
        );
        expect(screen.queryByText(/other value/)).not.toBeInTheDocument();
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
