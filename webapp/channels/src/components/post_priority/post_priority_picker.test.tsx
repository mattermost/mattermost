// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {PostPriority} from '@mattermost/types/posts';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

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
});
