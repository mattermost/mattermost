// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import React from 'react';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import FileDropZone from './file_drop_zone';

function renderZone({withComposer = true, overlayType}: {withComposer?: boolean; overlayType?: 'center' | 'right'} = {}) {
    return renderWithContext(
        <FileDropZone
            testId='zone'
            overlayType={overlayType}
        >
            {withComposer ? (
                <div className='post-create__container'>
                    <input
                        type='file'
                        data-testid='composer-file-input'
                    />
                </div>
            ) : (
                <p>{'No composer here'}</p>
            )}
        </FileDropZone>,
    );
}

const file = new File(['hello'], 'hello.txt', {type: 'text/plain'});
const fileDrag = {dataTransfer: {types: ['Files'], files: [file]}};
const textDrag = {dataTransfer: {types: ['text/plain'], files: []}};

function overlay() {
    return document.querySelector('.file-overlay');
}

describe('FileDropZone', () => {
    test('shows the channels overlay while files are dragged over a zone with a composer', () => {
        renderZone();

        expect(overlay()).toBeNull();

        fireEvent.dragEnter(screen.getByTestId('zone'), fileDrag);

        expect(overlay()).toBeInTheDocument();
        expect(overlay()).not.toHaveClass('hidden');
        expect(overlay()).toHaveClass('center-file-overlay');
        expect(screen.getByTestId('zone-overlay')).toBe(overlay());
        expect(screen.getByText('Drop a file to upload it.')).toBeInTheDocument();
    });

    test('uses the right-hand sidebar overlay when asked', () => {
        renderZone({overlayType: 'right'});

        fireEvent.dragEnter(screen.getByTestId('zone'), fileDrag);

        expect(overlay()).toHaveClass('right-file-overlay');
    });

    test('hides the overlay when the drag leaves, even after crossing inner elements', () => {
        renderZone();
        const zone = screen.getByTestId('zone');
        const input = screen.getByTestId('composer-file-input');

        fireEvent.dragEnter(zone, fileDrag);
        fireEvent.dragEnter(input, fileDrag);
        fireEvent.dragLeave(input, fileDrag);
        expect(overlay()).toBeInTheDocument();

        fireEvent.dragLeave(zone, fileDrag);
        expect(overlay()).toBeNull();
    });

    test('hands dropped files to the composer\'s file input and hides the overlay', () => {
        renderZone();
        const input = screen.getByTestId('composer-file-input') as HTMLInputElement;

        // jsdom only accepts a real FileList here.
        Object.defineProperty(input, 'files', {configurable: true, writable: true, value: null});
        const onChange = jest.fn();
        input.addEventListener('change', onChange);

        fireEvent.dragEnter(screen.getByTestId('zone'), fileDrag);
        fireEvent.drop(screen.getByTestId('zone'), fileDrag);

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(input.files).toEqual([file]);
        expect(overlay()).toBeNull();
    });

    test('leaves drags that carry no files alone', () => {
        renderZone();

        fireEvent.dragEnter(screen.getByTestId('zone'), textDrag);

        expect(overlay()).toBeNull();
    });

    test('does nothing while there is no composer in the zone', () => {
        renderZone({withComposer: false});

        fireEvent.dragEnter(screen.getByTestId('zone'), fileDrag);

        expect(overlay()).toBeNull();
    });
});
