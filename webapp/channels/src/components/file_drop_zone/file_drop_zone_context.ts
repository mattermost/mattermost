// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createContext} from 'react';

export type FileDropTarget = {
    container: HTMLElement;
    overlaySelector: string;
};

export const FileDropTargetContext = createContext<FileDropTarget | null>(null);
