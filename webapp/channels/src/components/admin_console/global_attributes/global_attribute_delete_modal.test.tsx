// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {waitFor} from '@testing-library/react';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import GlobalAttributeDeleteModal from './global_attribute_delete_modal';
import {
    clearAttributeFieldValueCountCache,
    refreshAttributeFieldValueCount,
} from './value_count_cache';

describe('GlobalAttributeDeleteModal', () => {
    beforeEach(() => {
        clearAttributeFieldValueCountCache();
    });

    const renderModal = (overrides: Partial<React.ComponentProps<typeof GlobalAttributeDeleteModal>> = {}) => {
        const props = {
            name: 'Department',
            onConfirm: jest.fn(),
            onExited: jest.fn(),
            ...overrides,
        };
        renderWithContext(<GlobalAttributeDeleteModal {...props}/>);
        return props;
    };

    it('names the attribute being deleted in the title, rather than a generic prompt', () => {
        renderModal({name: 'Department'});

        expect(screen.getByRole('heading', {name: /delete department attribute/i})).toBeInTheDocument();
        expect(screen.getByText(/permanently remove its definition/i)).toBeInTheDocument();
    });

    it('invokes onConfirm when the Delete button is clicked', async () => {
        const props = renderModal();

        await userEvent.click(screen.getByRole('button', {name: /^delete$/i}));

        expect(props.onConfirm).toHaveBeenCalledTimes(1);
    });

    it('does not invoke onConfirm when the Cancel button is clicked', async () => {
        const props = renderModal();

        await userEvent.click(screen.getByRole('button', {name: /cancel/i}));

        expect(props.onConfirm).not.toHaveBeenCalled();
    });

    describe('orphaned attribute', () => {
        it('names the uninstalled plugin the attribute was left behind by', () => {
            renderModal({isOrphaned: true, sourcePluginId: 'com.acme.plugin'});

            expect(screen.getByText(/was created by the plugin "com\.acme\.plugin", which is no longer installed/i)).toBeInTheDocument();

            // * The standard warning is kept alongside it rather than replaced — an
            // orphaned attribute is just as permanently deleted as any other
            expect(screen.getByText(/permanently remove its definition/i)).toBeInTheDocument();
        });

        it('falls back to "unknown" when the source plugin id is missing', () => {
            renderModal({isOrphaned: true});

            expect(screen.getByText(/was created by the plugin "unknown"/i)).toBeInTheDocument();
        });

        it('names a single uninstalled owner plugin', () => {
            renderModal({isOrphaned: true, ownerPluginIds: ['com.acme.scim']});

            expect(screen.getByText(/was managed by com\.acme\.scim, which is no longer installed/i)).toBeInTheDocument();
            expect(screen.queryByText(/was created by the plugin/i)).not.toBeInTheDocument();
            expect(screen.getByText(/permanently remove its definition/i)).toBeInTheDocument();
        });

        it('names every uninstalled owner plugin', () => {
            renderModal({isOrphaned: true, ownerPluginIds: ['com.acme.scim', 'com.acme.sync']});

            expect(screen.getByText(/was managed by com\.acme\.scim and com\.acme\.sync, which are no longer installed/i)).toBeInTheDocument();
        });

        it('says nothing about plugins for an ordinary attribute', () => {
            renderModal();

            expect(screen.queryByText(/no longer installed/i)).not.toBeInTheDocument();
        });
    });

    it('shows a stored-value count and keeps Delete disabled until the count settles', async () => {
        let resolveCount: (value: {count: number}) => void = () => {};
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockImplementation(() => new Promise((resolve) => {
            resolveCount = resolve;
        }));

        renderModal({valueImpact: {kind: 'stored', objectType: 'user', fieldId: 'user-field'}});

        const confirm = screen.getByRole('button', {name: /^delete$/i});
        expect(confirm).toBeDisabled();
        expect(screen.getByText(/checking stored values/i)).toBeInTheDocument();

        resolveCount({count: 4});

        expect(await screen.findByText(/permanently delete 4 stored values/i)).toBeInTheDocument();
        await waitFor(() => expect(confirm).toBeEnabled());
    });

    it('opens with a warm cached count enabled, then refreshes', async () => {
        const countSpy = jest.spyOn(Client4, 'getPropertyFieldValueCount').mockResolvedValue({count: 2});
        await refreshAttributeFieldValueCount('user', 'user-field');

        let resolveRefresh: (value: {count: number}) => void = () => {};
        countSpy.mockImplementation(() => new Promise((resolve) => {
            resolveRefresh = resolve;
        }));

        renderModal({valueImpact: {kind: 'stored', objectType: 'user', fieldId: 'user-field'}});

        const confirm = screen.getByRole('button', {name: /^delete$/i});
        expect(confirm).toBeEnabled();
        expect(screen.getByText(/permanently delete 2 stored values/i)).toBeInTheDocument();
        expect(screen.queryByText(/checking stored values/i)).not.toBeInTheDocument();

        resolveRefresh({count: 5});
        expect(await screen.findByText(/permanently delete 5 stored values/i)).toBeInTheDocument();
        expect(confirm).toBeEnabled();
    });

    it('replaces a warm cached count with the unavailable warning when refresh fails', async () => {
        jest.spyOn(Client4, 'getPropertyFieldValueCount').
            mockResolvedValueOnce({count: 0}).
            mockRejectedValueOnce(new Error('nope'));
        await refreshAttributeFieldValueCount('user', 'user-field');

        renderModal({valueImpact: {kind: 'stored', objectType: 'user', fieldId: 'user-field'}});

        expect(screen.getByText(/no stored values were found/i)).toBeInTheDocument();
        expect(await screen.findByText(/permanently delete every value stored for it/i)).toBeInTheDocument();
        expect(screen.queryByText(/no stored values were found/i)).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('button', {name: /^delete$/i})).toBeEnabled());
    });

    it('falls back to a value-loss warning when the count cannot be loaded', async () => {
        jest.spyOn(Client4, 'getPropertyFieldValueCount').mockRejectedValue(new Error('nope'));

        renderModal({valueImpact: {kind: 'stored', objectType: 'channel', fieldId: 'channel-field'}});

        expect(await screen.findByText(/permanently delete every value stored for it/i)).toBeInTheDocument();
        expect(screen.queryByText(/permanently remove its definition/i)).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('button', {name: /^delete$/i})).toBeEnabled());
    });

    it('does not promise a value wipe when the attribute still applies to other resources', () => {
        renderModal({valueImpact: {kind: 'linked'}});

        expect(screen.getByText(/blocked until those Applies-to resources are removed/i)).toBeInTheDocument();
        expect(screen.queryByText(/permanently remove its definition/i)).not.toBeInTheDocument();
        expect(screen.getByRole('button', {name: /^delete$/i})).toBeEnabled();
    });
});
