// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import ProfilePicture from './index';

describe('components/ProfilePicture status badge', () => {
    const baseProps = {
        src: 'http://localhost:8065/api/v4/users/user_id/image',
        username: 'someone',
        status: 'online',
    };

    test('shows the status badge with its label for a user', () => {
        renderWithContext(<ProfilePicture {...baseProps} />);

        expect(screen.getByRole('img', {name: 'Online'})).toBeInTheDocument();
    });

    test('shows no status badge when no status is available', () => {
        renderWithContext(
            <ProfilePicture
                {...baseProps}
                status={undefined}
            />,
        );

        expect(screen.queryByRole('img', {name: 'Online'})).not.toBeInTheDocument();
    });

    test.each([
        ['a bot', {isBot: true}],
        ['a webhook post', {fromWebhook: true}],
        ['an auto-responder post', {fromAutoResponder: true}],
    ])('shows no status badge for %s even when a status is passed', (_, extraProps) => {
        renderWithContext(
            <ProfilePicture
                {...baseProps}
                {...extraProps}
            />,
        );

        expect(screen.queryByRole('img', {name: 'Online'})).not.toBeInTheDocument();
    });
});
