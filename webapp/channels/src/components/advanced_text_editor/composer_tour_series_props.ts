// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type React from 'react';

/**
 * TourTip series props shared by composer tips. When `singleTip` is true, tips
 * keep their one-shot CTAs; when false, TourTip shows dots + Previous/Next.
 */
export type ComposerTourSeriesProps = {
    tourSteps?: Record<string, number>;
    step: number;
    singleTip: boolean;
    isLastStep: boolean;

    // When true, the newly mounted tip opens its card (Next / Previous / Jump).
    startOpen?: boolean;

    // Call before marking the current tip seen so the next tip can start open.
    onAdvance?: () => void;
    onPrevious?: (e: React.MouseEvent) => void;
    onJump?: (e: React.MouseEvent, jumpStep: number) => void;

    // X / opt-out mid-series: mark every tip on the path seen (same as onboarding tours).
    onDismissSeries?: () => void;
};
