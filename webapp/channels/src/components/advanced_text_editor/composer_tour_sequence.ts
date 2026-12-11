// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * Shared step map for composer tour tips (plus → rich-text → burn-on-read).
 * TourTip's series dots use `Object.values(tourSteps).length - 1`, so FINISHED
 * is included as a sentinel the same way Channels onboarding does.
 */
export const COMPOSER_TOUR_FINISHED = 999;

export const ComposerTourTipId = {
    PLUS: 'plus',
    WYSIWYG: 'wysiwyg',
    BURN: 'burn',
} as const;

export type ComposerTourTipId = typeof ComposerTourTipId[keyof typeof ComposerTourTipId];

export type ComposerTourPathInput = {
    plusEligible: boolean;
    wysiwygEligible: boolean;
    burnEligible: boolean;
    hasSeenPlus: boolean;
    hasSeenWysiwyg: boolean;
    hasSeenBurn: boolean;
};

export type ComposerTourSequence = {
    path: ComposerTourTipId[];
    tourSteps: Record<string, number>;
    currentId: ComposerTourTipId | null;
    step: number;
    singleTip: boolean;
    isLastStep: boolean;
};

export function buildComposerTourSteps(path: ComposerTourTipId[]): Record<string, number> {
    const tourSteps: Record<string, number> = {};
    path.forEach((id, index) => {
        tourSteps[id] = index;
    });
    tourSteps.FINISHED = COMPOSER_TOUR_FINISHED;
    return tourSteps;
}

function hasSeenTip(id: ComposerTourTipId, input: ComposerTourPathInput): boolean {
    switch (id) {
    case ComposerTourTipId.PLUS:
        return input.hasSeenPlus;
    case ComposerTourTipId.WYSIWYG:
        return input.hasSeenWysiwyg;
    case ComposerTourTipId.BURN:
        return input.hasSeenBurn;
    default:
        return true;
    }
}

/**
 * Builds the active composer tip path from eligibility + seen prefs.
 * Mount the tip for `currentId` at its own anchor; pass tourSteps/step/singleTip
 * into that tip so TourTip can show series chrome when more than one tip remains.
 */
export function resolveComposerTourSequence(input: ComposerTourPathInput): ComposerTourSequence {
    const path: ComposerTourTipId[] = [];
    if (input.plusEligible) {
        path.push(ComposerTourTipId.PLUS);
    }
    if (input.wysiwygEligible) {
        path.push(ComposerTourTipId.WYSIWYG);
    }
    if (input.burnEligible) {
        path.push(ComposerTourTipId.BURN);
    }

    const tourSteps = buildComposerTourSteps(path);
    const step = path.findIndex((id) => !hasSeenTip(id, input));
    if (step < 0 || path.length === 0) {
        return {
            path,
            tourSteps,
            currentId: null,
            step: 0,
            singleTip: true,
            isLastStep: true,
        };
    }

    const remaining = path.length - step;
    return {
        path,
        tourSteps,
        currentId: path[step],
        step,
        // One tip left to show → standalone CTAs. ATE may keep series chrome
        // after the user has already started a multi-tip path (Previous/Done).
        singleTip: remaining <= 1,
        isLastStep: step === path.length - 1,
    };
}
