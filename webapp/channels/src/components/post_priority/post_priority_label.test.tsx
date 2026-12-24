// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {PostPriority} from '@mattermost/types/posts';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import PriorityLabel from './post_priority_label';

describe('components/post_priority/PriorityLabel', () => {
    test.each([
        [PostPriority.URGENT, 'Urgent'],
        [PostPriority.IMPORTANT, 'Important'],
    ])('a %s label keeps the default 16px size when none is passed', (priority, text) => {
        renderWithContext(<PriorityLabel priority={priority}/>);

        const label = screen.getByTestId('post-priority-label');
        expect(label).toHaveTextContent(text);
        expect(label).toHaveClass('Tag--xs');
        expect(label).not.toHaveClass('Tag--xs-plus');
    });

    test.each([
        PostPriority.URGENT,
        PostPriority.IMPORTANT,
    ])('a %s label takes the size it is given', (priority) => {
        renderWithContext(
            <PriorityLabel
                priority={priority}
                size='xs-plus'
            />,
        );

        expect(screen.getByTestId('post-priority-label')).toHaveClass('Tag--xs-plus');
    });
});
