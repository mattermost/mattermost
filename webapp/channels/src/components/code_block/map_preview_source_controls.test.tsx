// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import MapPreviewSourceControls from './map_preview_source_controls';

describe('components/code_block/MapPreviewSourceControls', () => {
    test('renders collapsed Source toggle beside the card and expands on click', async () => {
        renderWithContext(
            <MapPreviewSourceControls
                code='{"type":"Point","coordinates":[0,0]}'
                language='geojson'
            >
                <div>{'Map card'}</div>
            </MapPreviewSourceControls>,
        );

        expect(screen.getByText('Map card')).toBeInTheDocument();
        const toggle = screen.getByRole('button', {name: 'Source'});
        expect(toggle).toHaveAttribute('aria-expanded', 'false');
        expect(screen.getByRole('button', {name: 'Copy'})).toBeInTheDocument();
        expect(screen.queryByText(/Point/)).not.toBeInTheDocument();

        await userEvent.click(toggle);

        expect(toggle).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByText(/Point/)).toBeInTheDocument();

        await userEvent.click(toggle);

        expect(toggle).toHaveAttribute('aria-expanded', 'false');
        expect(screen.queryByText(/Point/)).not.toBeInTheDocument();
    });
});
