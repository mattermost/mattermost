// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {HTMLAttributes} from 'react';
import React, {useEffect, useRef, useState} from 'react';
import {useSelector} from 'react-redux';

import {getIsRhsExpanded, getRhsSize} from 'selectors/rhs';

import {isChannelPopoutWindow} from 'utils/popouts/popout_windows';

import {CssVarKeyForResizable, RHS_MIN_MAX_WIDTH, ResizeDirection, SidebarSize} from '../constants';
import ResizableDivider from '../resizable_divider';

interface Props extends HTMLAttributes<'div'> {
    children: React.ReactNode;
    rightWidthHolderRef: React.RefObject<HTMLDivElement | null>;
    ariaLabel?: string;
    ariaLabeledby?: string;
}

function ResizableRhs({
    role,
    children,
    id,
    className,
    rightWidthHolderRef,
    ariaLabel,
    ariaLabeledby,
}: Props) {
    const containerRef = useRef<HTMLDivElement>(null);

    const windowRhsSize = useSelector(getRhsSize);

    // A channel popout has no LHS, so its RHS keeps the large size's width and resizing
    const rhsSize = windowRhsSize === SidebarSize.MEDIUM && isChannelPopoutWindow() ? SidebarSize.LARGE : windowRhsSize;
    const isRhsExpanded = useSelector(getIsRhsExpanded);

    const [previousRhsExpanded, setPreviousRhsExpanded] = useState(false);

    const defaultWidth = RHS_MIN_MAX_WIDTH[rhsSize].default;

    // The RHS has a fixed width at this size so that it never covers the center channel
    const isResizeDisabled = isRhsExpanded || rhsSize === SidebarSize.MEDIUM;

    const handleResize = (_: number, cssVarProp: string, cssVarValue: string) => {
        rightWidthHolderRef.current?.style.setProperty(cssVarProp, cssVarValue);
    };

    const handleResizeEnd = (_: number, cssVarProp: string) => {
        const rightWidthHolderRefElement = rightWidthHolderRef.current;

        if (!rightWidthHolderRefElement) {
            return;
        }

        rightWidthHolderRefElement.style.removeProperty(cssVarProp);
    };

    const handleDividerDoubleClick = (_: number, cssVarProp: string) => {
        handleResizeEnd(_, cssVarProp);

        document.body.classList.add('layout-changing');

        setTimeout(() => {
            document.body.classList.remove('layout-changing');
        }, 1000);
    };

    // Disabling the divider mid-drag ends the drag without calling onResizeEnd
    useEffect(() => {
        if (isResizeDisabled) {
            rightWidthHolderRef.current?.style.removeProperty(`--${CssVarKeyForResizable.RHS}`);
        }
    }, [isResizeDisabled, rightWidthHolderRef]);

    // If max-width is applied immediately when expanded is collapsed, the transition will not work correctly.
    useEffect(() => {
        const containerRefElement = containerRef.current;

        if (!containerRefElement) {
            return;
        }

        setPreviousRhsExpanded(isRhsExpanded);

        if (previousRhsExpanded && !isRhsExpanded) {
            containerRefElement.classList.add('resize-disabled');

            setTimeout(() => {
                containerRefElement.classList.remove('resize-disabled');
            }, 1000);
        }
    }, [isRhsExpanded]);

    return (
        <div
            id={id}
            className={className}
            role={role}
            ref={containerRef}
            aria-label={ariaLabel}
            aria-labelledby={ariaLabeledby || 'rhsPanelTitle'}
        >
            {children}
            <ResizableDivider
                name='rhsResizeHandle'
                globalCssVar={CssVarKeyForResizable.RHS}
                defaultWidth={defaultWidth}
                dir={ResizeDirection.RIGHT}
                disabled={isResizeDisabled}
                containerRef={containerRef}
                onResize={handleResize}
                onResizeEnd={handleResizeEnd}
                onDividerDoubleClick={handleDividerDoubleClick}
            />
        </div>
    );
}

export default ResizableRhs;
