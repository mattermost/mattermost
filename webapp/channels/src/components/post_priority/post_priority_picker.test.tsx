// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {PostPriority} from '@mattermost/types/posts';

import ModalController from 'components/modal_controller';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {WindowSizes} from 'utils/constants';

import PostPriorityPicker from './post_priority_picker';

const stateWithUser = {
    entities: {
        users: {
            currentUserId: 'user_id',
            profiles: {
                user_id: {id: 'user_id', roles: 'system_user'},
            },
        },
    },
};

describe('PostPriorityPicker popover presentation', () => {
    it('renders the picker anchored to popoverAnchor and applies the chosen priority', async () => {
        const onApply = jest.fn();
        const anchor = document.createElement('div');
        document.body.appendChild(anchor);

        try {
            renderWithContext(
                <PostPriorityPicker
                    presentation='popover'
                    popoverOpen={true}
                    popoverAnchor={anchor}
                    onApply={onApply}
                    onClose={jest.fn()}
                    disabled={false}
                />,
                stateWithUser,
            );

            await userEvent.click(screen.getByText('Important'));

            await waitFor(() => {
                expect(onApply).toHaveBeenCalledWith(expect.objectContaining({
                    priority: PostPriority.IMPORTANT,
                }));
            });
        } finally {
            anchor.remove();
        }
    });

    it('focuses the applied priority on open and keeps it as the only tab stop', async () => {
        const anchor = document.createElement('div');
        document.body.appendChild(anchor);

        try {
            renderWithContext(
                <PostPriorityPicker
                    presentation='popover'
                    popoverOpen={true}
                    popoverAnchor={anchor}
                    settings={{priority: PostPriority.IMPORTANT, requested_ack: false}}
                    onApply={jest.fn()}
                    onClose={jest.fn()}
                    disabled={false}
                />,
                stateWithUser,
            );

            const important = await screen.findByRole('menuitemradio', {name: 'Important'});
            await waitFor(() => expect(important).toHaveFocus());
            expect(important).toHaveAttribute('aria-checked', 'true');
            expect(important).toHaveAttribute('tabindex', '0');
            expect(screen.getByRole('menuitemradio', {name: 'Standard'})).toHaveAttribute('tabindex', '-1');
            expect(screen.getByRole('menuitemradio', {name: 'Urgent'})).toHaveAttribute('tabindex', '-1');
        } finally {
            anchor.remove();
        }
    });

    it('moves the tab stop to the newly checked priority', async () => {
        const anchor = document.createElement('div');
        document.body.appendChild(anchor);

        const stateWithAcks = {
            ...stateWithUser,
            entities: {
                ...stateWithUser.entities,
                general: {
                    config: {
                        PostPriority: 'true',
                        PostAcknowledgements: 'true',
                    },
                },
            },
        };

        try {
            renderWithContext(
                <PostPriorityPicker
                    presentation='popover'
                    popoverOpen={true}
                    popoverAnchor={anchor}
                    onApply={jest.fn()}
                    onClose={jest.fn()}
                    disabled={false}
                />,
                stateWithAcks,
            );

            const urgent = await screen.findByRole('menuitemradio', {name: 'Urgent'});
            await userEvent.click(urgent);

            await waitFor(() => expect(urgent).toHaveAttribute('aria-checked', 'true'));
            expect(urgent).toHaveAttribute('tabindex', '0');
            expect(screen.getByRole('menuitemradio', {name: 'Standard'})).toHaveAttribute('tabindex', '-1');
        } finally {
            anchor.remove();
        }
    });

    it('renders nothing when popoverAnchor is missing', () => {
        renderWithContext(
            <PostPriorityPicker
                presentation='popover'
                popoverOpen={true}
                popoverAnchor={null}
                onApply={jest.fn()}
                onClose={jest.fn()}
                disabled={false}
            />,
            stateWithUser,
        );

        expect(screen.queryByText('Message priority')).not.toBeInTheDocument();
    });

    it('submits updated priority and acknowledgement selections on mobile when postAcknowledgementsEnabled is true', async () => {
        const onApply = jest.fn();
        const onClose = jest.fn();
        const anchor = document.createElement('div');
        document.body.appendChild(anchor);

        const mobileState = {
            ...stateWithUser,
            entities: {
                ...stateWithUser.entities,
                general: {
                    config: {
                        PostPriority: 'true',
                        PostAcknowledgements: 'true',
                    },
                },
            },
            views: {
                browser: {
                    windowSize: WindowSizes.MOBILE_VIEW,
                },
                modals: {
                    modalState: {},
                    showLaunchingWorkspace: false,
                },
            },
        };

        try {
            renderWithContext(
                <>
                    <ModalController/>
                    <PostPriorityPicker
                        presentation='popover'
                        popoverOpen={true}
                        popoverAnchor={anchor}
                        onApply={onApply}
                        onClose={onClose}
                        disabled={false}
                    />
                </>,
                mobileState,
            );

            await userEvent.click(await screen.findByText('Important'));
            await userEvent.click(screen.getByText('Request acknowledgement'));
            await userEvent.click(screen.getByRole('button', {name: 'Apply'}));

            await waitFor(() => {
                expect(onApply).toHaveBeenCalledWith({
                    priority: PostPriority.IMPORTANT,
                    requested_ack: true,
                    persistent_notifications: false,
                });
            });
        } finally {
            anchor.remove();
        }
    });
});
