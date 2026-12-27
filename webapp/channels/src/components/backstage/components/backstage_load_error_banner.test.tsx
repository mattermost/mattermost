// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {screen} from '@testing-library/react';
import React from 'react';

import {renderWithContext} from 'tests/react_testing_utils';

import BackstageLoadErrorBanner from './backstage_load_error_banner';

describe('BackstageLoadErrorBanner', () => {
    const messages = {
        partialMessage: 'Some items could not be loaded.',
        fullMessage: 'Items could not be loaded.',
    };

    test('shows nothing when the list loaded', () => {
        const {container} = renderWithContext(
            <BackstageLoadErrorBanner
                loadError='none'
                {...messages}
            />,
        );

        expect(container).toBeEmptyDOMElement();
    });

    test('warns with the partial message when a later page failed', () => {
        renderWithContext(
            <BackstageLoadErrorBanner
                loadError='partial'
                {...messages}
            />,
        );

        expect(screen.getByText(messages.partialMessage).closest('.AlertBanner')).toHaveClass('warning');
        expect(screen.queryByText(messages.fullMessage)).not.toBeInTheDocument();
    });

    test('shows the full message as an error when nothing loaded', () => {
        renderWithContext(
            <BackstageLoadErrorBanner
                loadError='full'
                {...messages}
            />,
        );

        expect(screen.getByText(messages.fullMessage).closest('.AlertBanner')).toHaveClass('danger');
        expect(screen.queryByText(messages.partialMessage)).not.toBeInTheDocument();
    });
});
