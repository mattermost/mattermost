// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import MapPreviewSourceControls from './map_preview_source_controls';

describe('components/code_block/MapPreviewSourceControls', () => {
    test('renders collapsed disclosure button with formatted label and expands on click', async () => {
        renderWithContext(
            <MapPreviewSourceControls
                code='{"type":"Point","coordinates":[0,0]}'
                language='geojson'
                displayLanguage='GeoJSON'
            />,
        );

        const toggle = screen.getByRole('button', {name: 'GeoJSON source'});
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
