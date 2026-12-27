// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createContext} from 'react';

export type FileDropTarget = {
    container: HTMLElement | null;
    overlaySelector: string;
};

// `undefined` means outside any FileDropZone. Inside a FileDropZone, `container`
// starts `null` on Render 1 until the ref attaches, so FileUpload waits instead
// of falling back to global channel selectors.
export const FileDropTargetContext = createContext<FileDropTarget | undefined>(undefined);
