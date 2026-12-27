// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    useFloating,
    autoUpdate,
    offset as floatingOffset,
    flip,
    shift,
    arrow,
    FloatingArrow,
    FloatingPortal,
    useTransitionStyles,
    type Placement,
} from '@floating-ui/react';
import classNames from 'classnames';
import React, {useCallback, useId, useLayoutEffect, useMemo, useRef, useState, type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {CloseIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {TourTipBackdrop} from './tour_tip_backdrop';

import type {Props as PunchOutCoordsHeightAndWidth} from '../common/hooks/useMeasurePunchouts';
import {PulsatingDot} from '../pulsating_dot';

import './tour_tip.scss';

export type TourTipEventSource = 'next' | 'prev' | 'dismiss' | 'jump' | 'skipped' | 'open' | 'punchOut';

// If this needs to alter, change in _variables $z-index-tour-tips-popover as well
const DEFAULT_Z_INDEX_TOUR_TIPS_POPOVER = 1300;
const ROOT_PORTAL_ID = 'root-portal';
const OverlayArrow = {
    WIDTH: 12,
    HEIGHT: 8,
};
const TRANSITION_DURATION = {
    open: 250,
    close: 150,
};

const SCALE_TRANSITION = {
    duration: TRANSITION_DURATION,
    initial: {
        opacity: 0,
        transform: 'scale(0.96)',
    },
};

const SLIDE_UP_TRANSITION = {
    duration: TRANSITION_DURATION,
    initial: {
        opacity: 0,
        transform: 'translateY(12px)',
    },
};

type Props = {
    show: boolean;
    screen: JSX.Element;
    title: JSX.Element;
    step: number;

    tourSteps?: Record<string, number>;
    nextBtn?: JSX.Element;
    prevBtn?: JSX.Element;

    // Compass icon glyphs (e.g. <ChevronRightIcon/>) for the Button icon slots. TourTip wraps
    // them in Icon itself so Button sizes them, and they stay off the label.
    nextTrailingGlyph?: React.ReactNode;
    prevLeadingGlyph?: React.ReactNode;
    imageURL?: string;
    singleTip?: boolean;
    showOptOut?: boolean;
    placement?: Placement;
    pulsatingDotPlacement?: Omit<Placement, 'auto' | 'auto-end'>;
    pulsatingDotTranslate?: {x: number; y: number};

    // Opt-in ~32px closed-dot hit target. Prefer for tips whose anchor can absorb the
    // extra hit area; corner-placed tips should keep expansion over the control.
    enlargedPulsatingDotHitArea?: boolean;

    // When the tip card is open, position against this element instead of the pulsating dot
    // (e.g. an open menu the tip should sit beside and point at).
    floatingReferenceId?: string;

    // Open animation. `slide-up` fades in from below; default scales in place.
    entrance?: 'scale' | 'slide-up';
    offset?: [number, number];
    width?: string | number;
    zIndex?: number;
    className?: string;
    hideBackdrop?: boolean;
    tippyBlueStyle?: boolean;

    // if you don't want punchOut just assign null, keep null as hook may return null first than actual value
    overlayPunchOut: PunchOutCoordsHeightAndWidth | null;

    // if we want to interact with element visible via punchOut
    interactivePunchOut?: boolean;

    handleOpen?: (e: React.MouseEvent) => void;
    handleNext?: (e: React.MouseEvent) => void;
    handlePrevious?: (e: React.MouseEvent) => void;
    handleJump?: (e: React.MouseEvent, jumpToStep: number) => void;
    handleSkip?: (e: React.MouseEvent) => void;
    handleDismiss?: (e: React.MouseEvent) => void;
    handlePunchOut?: (e: React.MouseEvent) => void;
};

export const TourTip = ({
    title,
    screen,
    imageURL,
    overlayPunchOut,
    singleTip,
    step,
    show,
    interactivePunchOut,
    tourSteps,
    handleOpen,
    handleDismiss,
    handleNext,
    handlePrevious,
    handleSkip,
    handleJump,
    handlePunchOut,
    pulsatingDotTranslate,
    pulsatingDotPlacement,
    enlargedPulsatingDotHitArea = false,
    floatingReferenceId,
    entrance = 'scale',
    nextBtn,
    prevBtn,
    nextTrailingGlyph,
    prevLeadingGlyph,
    className,
    offset: tipOffset = [-18, 4],
    placement = 'right-start',
    showOptOut = true,
    width = 352,
    zIndex = DEFAULT_Z_INDEX_TOUR_TIPS_POPOVER,
    hideBackdrop = false,
    tippyBlueStyle = false,
}: Props) => {
    const FIRST_STEP_INDEX = 0;
    const titleId = useId();
    const arrowRef = useRef<SVGSVGElement>(null);
    const tipButtonNodeRef = useRef<HTMLDivElement | null>(null);

    // When anchoring to an external node, wait for it so the tip doesn't open on the
    // pulsating dot and then jump sideways into place.
    const [positionReady, setPositionReady] = useState(!floatingReferenceId);
    const {formatMessage} = useIntl();
    const onJump = (event: React.MouseEvent, jumpToStep: number) => {
        handleJump?.(event, jumpToStep);
    };

    const rootPortal = document.getElementById(ROOT_PORTAL_ID);
    const backdropPortal = rootPortal ?? document.body;

    const tipOpen = show && positionReady;

    const {
        refs: {setReference, setFloating, setPositionReference},
        floatingStyles,
        context: floatingContext,
        placement: resolvedPlacement,
    } = useFloating({
        open: tipOpen,
        whileElementsMounted: autoUpdate,
        placement,
        middleware: [
            floatingOffset({
                crossAxis: tipOffset[0],
                mainAxis: tipOffset[1],
            }),
            flip(),
            shift({padding: 8}),
            arrow({
                element: arrowRef,
                padding: 8,
            }),
        ],
    });

    const setTipButtonReference = useCallback((node: HTMLDivElement | null) => {
        tipButtonNodeRef.current = node;
        setReference(node);
    }, [setReference]);

    // Prefer an external anchor (open menu, etc.) once it exists; otherwise keep the pulsating dot.
    // Watch the DOM for remounts (same id, new node) instead of polling on an interval.
    useLayoutEffect(() => {
        if (!show) {
            if (tipButtonNodeRef.current) {
                setPositionReference(tipButtonNodeRef.current);
            }
            setPositionReady(!floatingReferenceId);
            return undefined;
        }

        if (!floatingReferenceId) {
            if (tipButtonNodeRef.current) {
                setPositionReference(tipButtonNodeRef.current);
            }
            setPositionReady(true);
            return undefined;
        }

        let cancelled = false;
        let boundEl: HTMLElement | null = null;
        let fallbackTimer: number | undefined;

        const fallBackToPulsatingDot = () => {
            if (cancelled || boundEl) {
                return;
            }
            if (tipButtonNodeRef.current) {
                setPositionReference(tipButtonNodeRef.current);
            }
            setPositionReady(true);
        };

        const applyExternalReference = () => {
            if (cancelled) {
                return false;
            }
            const el = document.getElementById(floatingReferenceId);
            if (!el) {
                if (boundEl && tipButtonNodeRef.current) {
                    boundEl = null;
                    setPositionReference(tipButtonNodeRef.current);
                }
                return false;
            }
            if (el !== boundEl) {
                boundEl = el;
                setPositionReference(el);
                setPositionReady(true);
            }
            return true;
        };

        if (!applyExternalReference()) {
            // If the menu never mounts, still show the tip against the pulsating dot.
            fallbackTimer = window.setTimeout(fallBackToPulsatingDot, 500);
        }

        const observer = new MutationObserver(() => {
            if (applyExternalReference() && fallbackTimer !== undefined) {
                window.clearTimeout(fallbackTimer);
                fallbackTimer = undefined;
            }
        });
        observer.observe(document.body, {childList: true, subtree: true});

        return () => {
            cancelled = true;
            observer.disconnect();
            if (fallbackTimer !== undefined) {
                window.clearTimeout(fallbackTimer);
            }
        };
    }, [show, floatingReferenceId, setPositionReference]);

    const transitionStyleProps = useMemo(
        () => (entrance === 'slide-up' ? SLIDE_UP_TRANSITION : SCALE_TRANSITION),
        [entrance],
    );

    const {isMounted, styles: transitionStyles} = useTransitionStyles(
        floatingContext,
        transitionStyleProps,
    );

    const combinedTransform = [
        floatingStyles.transform,
        transitionStyles.transform,
    ].filter(Boolean).join(' ');

    const dots = [];
    if (!singleTip && tourSteps) {
        for (let dot = FIRST_STEP_INDEX; dot < (Object.values(tourSteps).length - 1); dot++) {
            let className = 'tour-tip__dot';
            let circularRing = 'tour-tip__dot-ring';

            if (dot === step) {
                className += ' active';
                circularRing += ' tour-tip__dot-ring-active';
            }
            dots.push(
                <div
                    key={'dotactive' + dot}
                    className={circularRing}
                >
                    <a
                        href='#'
                        className={className}
                        data-screen={dot}
                        onClick={(e) => onJump(e, dot)}
                    />
                </div>,
            );
        }
    }

    const content = (
        <>
            <div
                className='tour-tip__header'
                data-testid={'current_tutorial_tip'}
            >
                <h4
                    id={titleId}
                    className='tour-tip__header__title'
                >
                    {title}
                </h4>
                <WithTooltip title={formatMessage({id: 'tutorial_tip.close', defaultMessage: 'Close'})}>
                    <IconButton
                        size='small'
                        icon={<Icon glyph={<CloseIcon/>}/>}
                        onClick={handleDismiss}
                        aria-label={formatMessage({id: 'tutorial_tip.close', defaultMessage: 'Close'})}
                        data-testid={'close_tutorial_tip'}
                    />
                </WithTooltip>
            </div>
            <div className='tour-tip__body'>
                {screen}
            </div>
            {imageURL && (
                <div className='tour-tip__image'>
                    <img
                        src={imageURL}
                        alt={'tutorial tour tip product image'}
                    />
                </div>
            )}
            {(nextBtn || prevBtn || showOptOut) && (<div className='tour-tip__footer'>
                <div className='tour-tip__footer-buttons'>
                    <div className='tour-tip__dot-ctr'>{dots}</div>
                    <div className={'tour-tip__btn-ctr'}>
                        {step !== 0 && prevBtn && (
                            <Button
                                id='tipPreviousButton'
                                emphasis='tertiary'
                                size='small'
                                leadingIcon={prevLeadingGlyph ? <Icon glyph={prevLeadingGlyph}/> : undefined}
                                onClick={handlePrevious}
                            >
                                {prevBtn}
                            </Button>
                        )}
                        {nextBtn && (
                            <Button
                                id='tipNextButton'
                                emphasis='primary'
                                size='small'
                                trailingIcon={nextTrailingGlyph ? <Icon glyph={nextTrailingGlyph}/> : undefined}
                                onClick={handleNext}
                            >
                                {nextBtn}
                            </Button>
                        )}
                    </div>
                </div>
                {showOptOut && (
                    <div className='tour-tip__opt'>
                        <FormattedMessage
                            id='tutorial_tip.seen'
                            defaultMessage='Seen this before? '
                        />
                        <Button
                            className='tour-tip__opt-out'
                            emphasis='link'
                            size='x-small'
                            onClick={handleSkip}
                        >
                            <FormattedMessage
                                id='tutorial_tip.out'
                                defaultMessage='Opt out of these tips.'
                            />
                        </Button>
                    </div>
                )}
            </div>
            )}
        </>
    );

    return (
        <>
            <div
                id='tipButton'
                ref={setTipButtonReference}
                onClick={handleOpen}
                className={classNames(
                    'tour-tip__pulsating-dot-ctr',
                    {'tour-tip__pulsating-dot-ctr--enlarged-hit': enlargedPulsatingDotHitArea},
                )}
                data-pulsating-dot-placement={pulsatingDotPlacement || 'right'}
                style={{
                    transform: pulsatingDotTranslate ?
                        `translate(${pulsatingDotTranslate.x}px, ${pulsatingDotTranslate.y}px)` :
                        undefined,
                }}
            >
                <PulsatingDot/>
            </div>
            <TourTipBackdrop
                show={isMounted}
                onDismiss={handleDismiss}
                onPunchOut={handlePunchOut}
                interactivePunchOut={interactivePunchOut}
                overlayPunchOut={overlayPunchOut}
                appendTo={backdropPortal}
                transparent={hideBackdrop}
            />
            {isMounted && (
                <FloatingPortal id={ROOT_PORTAL_ID}>
                    <div
                        ref={setFloating}
                        className={classNames(
                            'tour-tip__box',
                            className,
                            {'tippy-blue-style': tippyBlueStyle},
                        )}
                        style={{
                            ...floatingStyles,
                            ...transitionStyles,
                            transform: combinedTransform || undefined,
                            maxWidth: width,
                            zIndex,
                        }}
                        data-placement={resolvedPlacement}
                        role='dialog'
                        aria-labelledby={titleId}
                    >
                        {content}
                        <FloatingArrow
                            ref={arrowRef}
                            context={floatingContext}
                            className='tour-tip__arrow'
                            width={OverlayArrow.WIDTH}
                            height={OverlayArrow.HEIGHT}
                            fill='var(--button-bg)'
                            stroke='rgba(var(--center-channel-color-rgb), 0.16)'
                            strokeWidth={1}
                        />
                    </div>
                </FloatingPortal>
            )}
        </>
    );
};
