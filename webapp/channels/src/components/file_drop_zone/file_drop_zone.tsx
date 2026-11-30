// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useId, useRef, useState} from 'react';
import type {DragEvent, ReactNode} from 'react';
import styled from 'styled-components';

import FileUploadOverlay from 'components/file_upload_overlay';

// A composer in the zone. An edited post's editor is not one: its file input is not under
// `.post-create__container`.
const COMPOSER_FILE_INPUT_SELECTOR = ".post-create__container input[type='file']";

// Above sticky date separators and post menus inside a thread, which the overlay's own
// z-index sits under.
const OVERLAY_Z_INDEX = 20;

const hasFiles = (dataTransfer: DataTransfer | null): boolean => Boolean(dataTransfer?.types && Array.from(dataTransfer.types).includes('Files'));

type Props = {
    children: ReactNode;

    // The channels overlay over the center channel, or over the right-hand sidebar.
    overlayType?: 'center' | 'right';
    testId?: string;
};

/**
 * Makes a whole surface a drop target for the message composer inside it, with the same
 * overlay the channels show. The composer binds its own drop target by a page-level selector,
 * so a surface that is not a channel or a thread needs this. A drop hands the files to the
 * composer's file input, so they are uploaded and attached as if picked with its attach button.
 *
 * Drags that carry no files, such as text or links, are left alone, and so is everything
 * while there is no composer in the zone.
 */
const FileDropZone = ({children, overlayType = 'center', testId}: Props) => {
    const overlayId = useId();
    const zoneRef = useRef<HTMLDivElement>(null);
    const depth = useRef(0);
    const [dragging, setDragging] = useState(false);

    const fileInput = () => zoneRef.current?.querySelector<HTMLInputElement>(COMPOSER_FILE_INPUT_SELECTOR) ?? null;
    const accepts = (e: DragEvent) => hasFiles(e.dataTransfer) && fileInput() !== null;

    const onDragEnter = (e: DragEvent) => {
        if (!accepts(e)) {
            return;
        }
        e.preventDefault();
        depth.current += 1;
        setDragging(true);
    };

    const onDragOver = (e: DragEvent) => {
        if (!accepts(e)) {
            return;
        }
        e.preventDefault();
        e.dataTransfer.dropEffect = 'copy';
    };

    const onDragLeave = (e: DragEvent) => {
        if (!accepts(e)) {
            return;
        }
        depth.current = Math.max(0, depth.current - 1);
        if (depth.current === 0) {
            setDragging(false);
        }
    };

    const onDrop = (e: DragEvent) => {
        if (!hasFiles(e.dataTransfer)) {
            return;
        }
        e.preventDefault();
        depth.current = 0;
        setDragging(false);

        const input = fileInput();
        const files = e.dataTransfer.files;
        if (!input || !files?.length) {
            return;
        }

        // The composer's change handler on that input uploads input.files.
        input.files = files;
        input.dispatchEvent(new Event('change', {bubbles: true}));
    };

    return (
        <Zone
            ref={zoneRef}
            data-testid={testId}
            onDragEnter={onDragEnter}
            onDragOver={onDragOver}
            onDragLeave={onDragLeave}
            onDrop={onDrop}
        >
            {children}
            {dragging && (
                <FileUploadOverlay
                    id={overlayId}
                    overlayType={overlayType}
                    visible={true}
                    testId={testId && `${testId}-overlay`}
                />
            )}
        </Zone>
    );
};

const Zone = styled.div`
    position: relative;
    display: flex;
    min-width: 0;
    min-height: 0;
    flex: 1 1 auto;
    flex-direction: column;

    > .file-overlay {
        z-index: ${OVERLAY_Z_INDEX};
    }
`;

export default FileDropZone;
