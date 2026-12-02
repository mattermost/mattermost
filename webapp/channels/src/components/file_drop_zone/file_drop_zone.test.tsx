// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent} from '@testing-library/react';
import React, {useContext} from 'react';

import {FileUpload} from 'components/file_upload/file_upload';

import {renderWithContext} from 'tests/react_testing_utils';

import FileDropZone from './file_drop_zone';
import {FileDropTargetContext} from './file_drop_zone_context';

function ConnectedFileUpload({
    postType = 'post',
    canUploadFiles = true,
    disabledByPolicy = false,
    centerChannelPostBeingEdited = false,
    rhsPostBeingEdited = false,
    uploadFile = jest.fn(),
    onUploadError = jest.fn(),
}: {
    postType?: 'post' | 'comment' | 'thread' | 'edit_post';
    canUploadFiles?: boolean;
    disabledByPolicy?: boolean;
    centerChannelPostBeingEdited?: boolean;
    rhsPostBeingEdited?: boolean;
    uploadFile?: jest.Mock;
    onUploadError?: jest.Mock;
}) {
    const dropTarget = useContext(FileDropTargetContext);

    return (
        <FileUpload
            channelId='channel_id'
            rootId=''
            postType={postType}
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
            centerChannelPostBeingEdited={centerChannelPostBeingEdited}
            rhsPostBeingEdited={rhsPostBeingEdited}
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

    test('binds FileUpload drag/drop onto the zone and uploads dropped files even after nested dragEnter without dragLeave', () => {
        const uploadFile = jest.fn();

        const {container} = renderWithContext(
            <FileDropZone
                id='zone'
                className='custom-zone'
                overlayType='right'
            >
                <div className='nested-child'>
                    <ConnectedFileUpload uploadFile={uploadFile}/>
                </div>
            </FileDropZone>,
        );

        const zone = container.querySelector('#zone')!;
        const nested = container.querySelector('.nested-child')!;
        const overlay = zone.querySelector('.file-overlay')!;
        expect(zone).toHaveClass('custom-zone');
        expect(overlay).toHaveClass('hidden');
        expect(overlay).toHaveClass('right-file-overlay');

        // Enter zone (first=true), then enter nested child (second=true), then drop without dragLeave.
        fireEvent.dragEnter(zone, fileDrag);
        fireEvent.dragEnter(nested, fileDrag);
        expect(overlay).not.toHaveClass('hidden');

        fireEvent.drop(nested, fileDrag);
        expect(overlay).toHaveClass('hidden');
        expect(uploadFile).toHaveBeenCalledTimes(1);
    });

    test('never falls back to global channel selectors during center or RHS post editing, and ignores drops inside .post--editing', () => {
        const centerMain = document.createElement('div');
        centerMain.className = 'row main';
        const centerForm = document.createElement('form');
        centerForm.id = 'create_post';
        const centerBody = document.createElement('div');
        centerBody.className = 'AdvancedTextEditor__body';
        centerForm.appendChild(centerBody);
        centerMain.appendChild(centerForm);
        document.body.appendChild(centerMain);

        const uploadFile = jest.fn();
        const editUploadFile = jest.fn();

        try {
            const {container} = renderWithContext(
                <FileDropZone id='zone'>
                    <div className='post--editing'>
                        <textarea data-testid='edit-box'/>
                        <ConnectedFileUpload
                            postType='edit_post'
                            uploadFile={editUploadFile}
                        />
                    </div>
                    <ConnectedFileUpload
                        centerChannelPostBeingEdited={true}
                        rhsPostBeingEdited={true}
                        uploadFile={uploadFile}
                    />
                </FileDropZone>,
            );

            // Dropping onto the center channel composer must NOT leak into the FileDropZone's FileUpload.
            fireEvent.dragEnter(centerBody, fileDrag);
            fireEvent.drop(centerBody, fileDrag);
            expect(uploadFile).not.toHaveBeenCalled();
            expect(editUploadFile).not.toHaveBeenCalled();

            // Dropping inside an inline .post--editing inside the zone must upload to the edit
            // composer (postType='edit_post') and be ignored by the zone's outer composer.
            const editBox = container.querySelector('[data-testid="edit-box"]')!;
            fireEvent.dragEnter(editBox, fileDrag);
            fireEvent.drop(editBox, fileDrag);
            expect(editUploadFile).toHaveBeenCalledTimes(1);
            expect(uploadFile).not.toHaveBeenCalled();

            // Dropping on the zone outside .post--editing still uploads cleanly to the outer composer.
            const zone = container.querySelector('#zone')!;
            fireEvent.dragEnter(zone, fileDrag);
            fireEvent.drop(zone, fileDrag);
            expect(uploadFile).toHaveBeenCalledTimes(1);
            expect(editUploadFile).toHaveBeenCalledTimes(1);
        } finally {
            centerMain.remove();
        }
    });

    test('enforces disabledByPolicy on drop instead of bypassing it', () => {
        const uploadFile = jest.fn();
        const onUploadError = jest.fn();

        const {container} = renderWithContext(
            <FileDropZone id='zone'>
                <ConnectedFileUpload
                    disabledByPolicy={true}
                    uploadFile={uploadFile}
                    onUploadError={onUploadError}
                />
            </FileDropZone>,
        );

        const zone = container.querySelector('#zone')!;
        const overlay = zone.querySelector('.file-overlay')!;

        fireEvent.dragEnter(zone, fileDrag);
        expect(overlay).toHaveClass('hidden');

        fireEvent.drop(zone, fileDrag);
        expect(uploadFile).not.toHaveBeenCalled();
        expect(onUploadError).toHaveBeenCalledWith(expect.stringContaining('restricted'));
    });

    test('hides the overlay if the composer unmounts mid-drag', () => {
        const {container, rerender} = renderWithContext(
            <FileDropZone id='zone'>
                <ConnectedFileUpload/>
            </FileDropZone>,
        );

        const zone = container.querySelector('#zone')!;
        const overlay = zone.querySelector('.file-overlay')!;

        fireEvent.dragEnter(zone, fileDrag);
        expect(overlay).not.toHaveClass('hidden');

        rerender(
            <FileDropZone id='zone'>
                <p>{'No composer'}</p>
            </FileDropZone>,
        );
        expect(overlay).toHaveClass('hidden');
    });

    test('ignores non-file drags', () => {
        const {container} = renderWithContext(
            <FileDropZone id='zone'>
                <ConnectedFileUpload/>
            </FileDropZone>,
        );

        const zone = container.querySelector('#zone')!;
        const overlay = zone.querySelector('.file-overlay')!;

        fireEvent.dragEnter(zone, textDrag);
        expect(overlay).toHaveClass('hidden');
    });
});
