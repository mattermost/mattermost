// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import PostPriorityPicker from './post_priority_picker';

// The picker reads the current user for its persistent notification settings.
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

describe('PostPriorityPicker as a composer menu item', () => {
    const baseProps = {
        presentation: 'item' as const,
        onApply: jest.fn(),
        onClose: jest.fn(),
        disabled: false,
    };

    it('opens its menu from the plus button inside its own composer', async () => {
        const onOpenMenu = jest.fn();
        const scope = document.createElement('div');
        const plus = document.createElement('button');
        plus.id = 'agentComposerMenuButton';
        scope.appendChild(plus);

        // Another composer on the page renders the same button id.
        const other = document.createElement('button');
        other.id = 'agentComposerMenuButton';
        document.body.appendChild(other);

        renderWithContext(
            <PostPriorityPicker
                {...baseProps}
                onOpenMenu={onOpenMenu}
                anchorScope={scope}
            />,
            stateWithUser,
        );

        await userEvent.click(screen.getByRole('menuitem', {name: 'Message priority'}));

        expect(onOpenMenu).toHaveBeenCalledWith(plus);
        other.remove();
    });

    it('does nothing when there is no plus button to open from', async () => {
        const onOpenMenu = jest.fn();

        renderWithContext(
            <PostPriorityPicker
                {...baseProps}
                onOpenMenu={onOpenMenu}
                anchorScope={document.createElement('div')}
            />,
            stateWithUser,
        );

        await userEvent.click(screen.getByRole('menuitem', {name: 'Message priority'}));

        expect(onOpenMenu).not.toHaveBeenCalled();
    });
});
