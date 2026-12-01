// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import React, {useContext} from 'react';

import {FileUpload} from 'components/file_upload/file_upload';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import FileDropZone from './file_drop_zone';
import {FileDropTargetContext} from './file_drop_zone_context';

function ConnectedFileUpload({
    canUploadFiles = true,
    disabledByPolicy = false,
    uploadFile = jest.fn(),
    onUploadError = jest.fn(),
}: {
    canUploadFiles?: boolean;
    disabledByPolicy?: boolean;
    uploadFile?: jest.Mock;
    onUploadError?: jest.Mock;
}) {
    const dropTarget = useContext(FileDropTargetContext);

    return (
        <FileUpload
            channelId='channel_id'
            rootId=''
            postType='post'
            fileCount={0}
            getTarget={() => null}
            onClick={jest.fn()}
            onFileUpload={jest.fn()}
            onFileUploadChange={jest.fn()}
            onUploadStart={jest.fn()}
            onUploadError={onUploadError}
            onUploadProgress={jest.fn()}
            maxFileSize={50 * 1024 * 1024}
            canUploadFiles={canUploadFiles}
            disabledByPolicy={disabledByPolicy}
            locale='en'
            pluginFileUploadMethods={[]}
            pluginFilesWillUploadHooks={[]}
            centerChannelPostBeingEdited={false}
            rhsPostBeingEdited={false}
            dropTarget={dropTarget}
            intl={{formatMessage: ({defaultMessage}: {defaultMessage: string}) => defaultMessage} as any}
            actions={{uploadFile}}
        />
    );
}

const file = new File(['hello'], 'hello.txt', {type: 'text/plain'});
const fileDrag = {dataTransfer: {types: ['Files'], files: [file], items: []}};
const textDrag = {dataTransfer: {types: ['text/plain'], files: [], items: []}};

describe('FileDropZone', () => {
    const originalDragEvent = (global as any).DragEvent;

    beforeAll(() => {
        if (typeof (global as any).DragEvent === 'undefined') {
            (global as any).DragEvent = Event;
        }
    });

    afterAll(() => {
        (global as any).DragEvent = originalDragEvent;
    });

    test('binds FileUpload drag/drop onto the zone and uploads dropped files', () => {
        const uploadFile = jest.fn();

        renderWithContext(
            <FileDropZone
                testId='zone'
                overlayType='right'
            >
                <ConnectedFileUpload uploadFile={uploadFile}/>
            </FileDropZone>,
        );

        const zone = screen.getByTestId('zone');
        const overlay = screen.getByTestId('zone-overlay');
        expect(overlay).toHaveClass('hidden');
        expect(overlay).toHaveClass('right-file-overlay');

        fireEvent.dragEnter(zone, fileDrag);
        expect(overlay).not.toHaveClass('hidden');

        fireEvent.drop(zone, fileDrag);
        expect(overlay).toHaveClass('hidden');
        expect(uploadFile).toHaveBeenCalledTimes(1);
    });

    test('enforces disabledByPolicy on drop instead of bypassing it', () => {
        const uploadFile = jest.fn();
        const onUploadError = jest.fn();

        renderWithContext(
            <FileDropZone testId='zone'>
                <ConnectedFileUpload
                    disabledByPolicy={true}
                    uploadFile={uploadFile}
                    onUploadError={onUploadError}
                />
            </FileDropZone>,
        );

        const zone = screen.getByTestId('zone');
        const overlay = screen.getByTestId('zone-overlay');

        fireEvent.dragEnter(zone, fileDrag);
        expect(overlay).toHaveClass('hidden');

        fireEvent.drop(zone, fileDrag);
        expect(uploadFile).not.toHaveBeenCalled();
        expect(onUploadError).toHaveBeenCalledWith(expect.stringContaining('restricted'));
    });

    test('hides the overlay if the composer unmounts mid-drag', () => {
        const {rerender} = renderWithContext(
            <FileDropZone testId='zone'>
                <ConnectedFileUpload/>
            </FileDropZone>,
        );

        const zone = screen.getByTestId('zone');
        const overlay = screen.getByTestId('zone-overlay');

        fireEvent.dragEnter(zone, fileDrag);
        expect(overlay).not.toHaveClass('hidden');

        rerender(
            <FileDropZone testId='zone'>
                <p>{'No composer'}</p>
            </FileDropZone>,
        );
        expect(overlay).toHaveClass('hidden');
    });

    test('ignores non-file drags', () => {
        renderWithContext(
            <FileDropZone testId='zone'>
                <ConnectedFileUpload/>
            </FileDropZone>,
        );

        const zone = screen.getByTestId('zone');
        const overlay = screen.getByTestId('zone-overlay');

        fireEvent.dragEnter(zone, textDrag);
        expect(overlay).toHaveClass('hidden');
    });
});
