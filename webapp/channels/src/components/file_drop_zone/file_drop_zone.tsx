// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useId, useMemo, useState} from 'react';
import type {ReactNode} from 'react';
import styled from 'styled-components';

import FileUploadOverlay from 'components/file_upload_overlay';

import {FileDropTargetContext} from './file_drop_zone_context';

// Above sticky date separators and post menus inside a thread.
const OVERLAY_Z_INDEX = 20;

type Props = {
    children: ReactNode;
    overlayType?: 'center' | 'right';
    className?: string;
    id?: string;
};

/**
 * Provides a drop container and FileUploadOverlay for any FileUpload mounted inside it.
 * Drag/drop handling, upload-policy enforcement, folder/URI filtering, and cleanup stay
 * in FileUpload itself.
 */
const FileDropZone = ({children, overlayType = 'center', className, id}: Props) => {
    const rawId = useId();
    const overlayId = `fileDropZoneOverlay-${rawId.replace(/[^a-zA-Z0-9_-]/g, '_')}`;
    const [container, setContainer] = useState<HTMLDivElement | null>(null);

    const dropTarget = useMemo(
        () => ({
            container,
            overlaySelector: `#${overlayId}`,
        }),
        [container, overlayId],
    );

    return (
        <FileDropTargetContext.Provider value={dropTarget}>
            <Zone
                ref={setContainer}
                id={id}
                className={className}
            >
                {children}
                <FileUploadOverlay
                    id={overlayId}
                    overlayType={overlayType}
                />
            </Zone>
        </FileDropTargetContext.Provider>
    );
};

const Zone = styled.div`
    position: relative;

    > .file-overlay {
        z-index: ${OVERLAY_Z_INDEX};
    }
`;

export default FileDropZone;
