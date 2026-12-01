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
    testId?: string;
};

/**
 * Provides a drop container and FileUploadOverlay for any FileUpload mounted inside it.
 * Drag/drop handling, upload-policy enforcement, folder/URI filtering, and cleanup stay
 * in FileUpload itself.
 */
const FileDropZone = ({children, overlayType = 'center', testId}: Props) => {
    const rawId = useId();
    const overlayId = `fileDropZoneOverlay-${rawId.replace(/[^a-zA-Z0-9_-]/g, '_')}`;
    const [container, setContainer] = useState<HTMLDivElement | null>(null);

    const dropTarget = useMemo(() => (
        container ? {container, overlaySelector: `#${overlayId}`} : null
    ), [container, overlayId]);

    return (
        <FileDropTargetContext.Provider value={dropTarget}>
            <Zone
                ref={setContainer}
                data-testid={testId}
            >
                {children}
                <FileUploadOverlay
                    id={overlayId}
                    overlayType={overlayType}
                    testId={testId && `${testId}-overlay`}
                />
            </Zone>
        </FileDropTargetContext.Provider>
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
