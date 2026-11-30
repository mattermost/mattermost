// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ComponentType, ReactElement, ReactNode} from 'react';

// Plugin-facing contract for window.WebappUtils.components. The web app asserts
// each shape stays assignable to the real component at build time in
// published_components.ts.

export type PublishedWithTooltipProps = {
    title: ReactNode;
    hint?: ReactNode;
    id?: string;

    // Vertical (above or below the trigger) by default.
    isVertical?: boolean;
    className?: string;
    disabled?: boolean;

    // Cloned with a ref for positioning: a native element, or a component that
    // forwards its ref and remaining props to the DOM element it renders.
    children: ReactElement<any>;
};

export type PublishedFileDropZoneProps = {
    children: ReactNode;

    // Which channels overlay to show: the one over the center channel or the right-hand sidebar.
    overlayType?: 'center' | 'right';
    testId?: string;
};

export type PublishedComponentProps = {
    WithTooltip: PublishedWithTooltipProps;

    // Makes the surface a drop target for the message composer inside it. While files are
    // dragged over it, it shows the same overlay as the channels, and a drop attaches the files
    // to that composer as if they were picked with its attach button.
    FileDropZone: PublishedFileDropZoneProps;
};

export type PublishedComponents = {
    [K in keyof PublishedComponentProps]: ComponentType<PublishedComponentProps[K]>;
};
