// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {PropertyBoundsBreaches} from '@mattermost/types/properties';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {ChannelsAboveLevel} from './channels_above_level';
import ChannelsAboveLevelModal from './channels_above_level_modal';

import {fetchBoundsBreaches} from '../../utils';

jest.mock('../../utils', () => ({
    __esModule: true,
    fetchBoundsBreaches: jest.fn(),
}));

const mockedFetch = jest.mocked(fetchBoundsBreaches);

const request = {value: {field_id: 'system_field', target_type: 'system', target_id: 'system', value: 'lvl1'}};

function breaches(overrides: Partial<ChannelsAboveLevel> = {}): ChannelsAboveLevel {
    return {request, level: 'UNCLASSIFIED', channels: 2, posts: 0, others: 0, optionNames: {lvl2: 'SECRET', lvl3: 'TOP SECRET'}, ...overrides};
}

function breach(targetId: string, value: string) {
    return {field_id: 'channel_field', target_type: 'channel', target_id: targetId, value};
}

function page(overrides: Partial<PropertyBoundsBreaches> = {}): PropertyBoundsBreaches {
    return {total_count: 0, target_type_counts: {}, breaches: [], targets: {}, ...overrides};
}

function renderModal(shown: ChannelsAboveLevel = breaches(), kind: 'limit' | 'server_level' = 'server_level') {
    return renderWithContext(
        <ChannelsAboveLevelModal
            breaches={shown}
            kind={kind}
            onExited={jest.fn()}
        />,
    );
}

describe('ChannelsAboveLevelModal', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    it('lists each channel with its team and value, and the posts falling back to the server', async () => {
        mockedFetch.mockResolvedValue(page({
            total_count: 5,
            target_type_counts: {channel: 2, post: 3},
            breaches: [breach('c1', 'lvl3'), breach('c2', 'lvl2')],
            targets: {
                c1: {name: 'ops', display_name: 'Ops', type: 'P', team_id: 't1', team_display_name: 'Team One'},
                c2: {name: 'town', display_name: 'Town Square', type: 'O', team_id: 't2', team_display_name: 'Team Two'},
            },
        }));

        renderModal();

        expect(await screen.findByText('Ops')).toBeInTheDocument();
        expect(mockedFetch).toHaveBeenCalledWith(request, 0, 20);
        expect(screen.getByText('Channels above UNCLASSIFIED')).toBeInTheDocument();
        expect(screen.getByText('Team One')).toBeInTheDocument();
        expect(screen.getByText('TOP SECRET')).toBeInTheDocument();
        expect(screen.getByText('Town Square')).toBeInTheDocument();
        expect(screen.getByText('SECRET')).toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Open Ops in a new tab'})).toHaveAttribute('href', expect.stringContaining('/admin_console/user_management/channels/c1'));
        expect(screen.getByTestId('channelsAboveLevelPosts')).toHaveTextContent('3 posts in channels with no value are above UNCLASSIFIED too.');
    });

    it('shows a channel that no longer exists without a link', async () => {
        mockedFetch.mockResolvedValue(page({
            target_type_counts: {channel: 1},
            breaches: [breach('gone', 'lvl2')],
            targets: null,
        }));

        renderModal();

        expect(await screen.findByText('Deleted channel')).toBeInTheDocument();
        expect(screen.queryByRole('link')).not.toBeInTheDocument();
    });

    it('names a value on a deleted level instead of showing its option ID', async () => {
        mockedFetch.mockResolvedValue(page({
            target_type_counts: {channel: 2},
            breaches: [breach('c1', 'removed_option'), breach('c2', 'lvl2')],
            targets: {
                c1: {name: 'ops', display_name: 'Ops', type: 'P', team_id: 't1', team_display_name: 'Team One'},
                c2: {name: 'town', display_name: 'Town Square', type: 'O', team_id: 't2', team_display_name: 'Team Two'},
            },
        }));

        renderModal();

        expect(await screen.findByText('Deleted level')).toBeInTheDocument();
        expect(screen.queryByText('removed_option')).not.toBeInTheDocument();
        expect(screen.getByText('SECRET')).toBeInTheDocument();
    });

    it('pages by the channel count and says how many rows a page couldn\'t show', async () => {
        const firstPage = Array.from({length: 18}, (_, i) => breach(`c${i}`, 'lvl2'));
        mockedFetch.mockResolvedValueOnce(page({target_type_counts: {channel: 25, post: 0}, breaches: firstPage}));
        mockedFetch.mockResolvedValueOnce(page({target_type_counts: {channel: 25, post: 0}, breaches: []}));

        renderModal(breaches({channels: 25}));

        expect(await screen.findByTestId('channelsAboveLevelHidden')).toHaveTextContent('2 more channels on this page you can\'t see.');
        expect(screen.queryByTestId('channelsAboveLevelPosts')).not.toBeInTheDocument();

        // An empty page can still be followed by rows: the count says whether there is a next one.
        await userEvent.click(screen.getByRole('button', {name: 'Next'}));
        await waitFor(() => expect(mockedFetch).toHaveBeenLastCalledWith(request, 1, 20));
        expect(await screen.findByTestId('channelsAboveLevelHidden')).toHaveTextContent('5 more channels on this page you can\'t see.');
        expect(screen.getByRole('button', {name: 'Next'})).toBeDisabled();
    });

    it('explains how to lower channels a lock keeps from being lowered', async () => {
        mockedFetch.mockResolvedValue(page({target_type_counts: {channel: 2}}));

        renderModal(breaches({lockedBy: 'raise_only'}), 'limit');

        expect(await screen.findByText(/the attribute's Channels row is set to "Can only be raised", so they can't be lowered/)).toBeInTheDocument();
        expect(screen.getByText(/set Limit on that Channels row to "No limit"/)).toBeInTheDocument();
    });

    it('names a lock the way the Changing-the-value menu does, pointing at the attribute\'s Channels row', async () => {
        mockedFetch.mockResolvedValue(page({target_type_counts: {channel: 2}}));

        renderModal(breaches({lockedBy: 'set_on_create'}));

        expect(await screen.findByText(/the attribute's Channels row is set to "Set when the channel is created", so they can't be lowered/)).toBeInTheDocument();
        expect(screen.getByText(/set Changing the value on that Channels row to "Can be changed at any time"/)).toBeInTheDocument();
    });

    it('says to save again when no channel is above the level any more', async () => {
        // With nothing above the level the server sends no counts at all, so
        // the notice's earlier counts must not carry over.
        mockedFetch.mockResolvedValue(page());

        renderModal(breaches({posts: 3}));

        expect(await screen.findByText('No channels are above UNCLASSIFIED any more. Save again.')).toBeInTheDocument();
        expect(screen.queryByTestId('channelsAboveLevelHidden')).not.toBeInTheDocument();
        expect(screen.queryByTestId('channelsAboveLevelPosts')).not.toBeInTheDocument();
        expect(screen.queryByRole('table')).not.toBeInTheDocument();
        expect(screen.queryByText(/These channels are marked higher than/)).not.toBeInTheDocument();
    });

    it('says users are still above the level, not to save again, when only users are left', async () => {
        mockedFetch.mockResolvedValue(page({total_count: 1, target_type_counts: {user: 1}}));

        renderModal(breaches({channels: 2, others: 1}));

        expect(await screen.findByText('No channels are above UNCLASSIFIED any more, but 1 user is still above it.')).toBeInTheDocument();
        expect(screen.queryByText(/Save again/)).not.toBeInTheDocument();
        expect(screen.queryByRole('table')).not.toBeInTheDocument();
    });

    it('says the posts are above the level without "too" when no channel is', async () => {
        mockedFetch.mockResolvedValue(page({target_type_counts: {post: 2}}));

        // The notice counted one post; the list shows the count it reads.
        renderModal(breaches({channels: 0, posts: 1}));

        await waitFor(() => expect(screen.getByTestId('channelsAboveLevelPosts')).toHaveTextContent(/^2 posts in channels with no value are above UNCLASSIFIED\.$/));
        expect(screen.queryByText(/Save again/)).not.toBeInTheDocument();
    });

    it('asks only for the lowering steps when nothing stops them', async () => {
        mockedFetch.mockResolvedValue(page({target_type_counts: {channel: 2}}));

        renderModal();

        expect(await screen.findByText(/Each one has to be lowered to UNCLASSIFIED or below before you can save/)).toBeInTheDocument();
    });
});
