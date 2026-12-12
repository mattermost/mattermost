// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    ComposerTourTipId,
    buildComposerTourSteps,
    resolveComposerTourSequence,
} from './composer_tour_sequence';

describe('composer_tour_sequence', () => {
    it('builds tourSteps with a FINISHED sentinel for TourTip dots', () => {
        expect(buildComposerTourSteps([ComposerTourTipId.PLUS, ComposerTourTipId.BURN])).toEqual({
            plus: 0,
            burn: 1,
            FINISHED: 999,
        });
    });

    it('uses series chrome when multiple tips remain', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: true,
            burnEligible: true,
            hasSeenPlus: false,
            hasSeenWysiwyg: false,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.PLUS);
        expect(sequence.step).toBe(0);
        expect(sequence.singleTip).toBe(false);
        expect(sequence.isLastStep).toBe(false);
        expect(sequence.path).toEqual([
            ComposerTourTipId.PLUS,
            ComposerTourTipId.WYSIWYG,
            ComposerTourTipId.BURN,
        ]);
    });

    it('treats burn as a single tip when earlier eligible tips were already seen', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: false,
            burnEligible: true,
            hasSeenPlus: true,
            hasSeenWysiwyg: false,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.BURN);
        expect(sequence.step).toBe(1);
        expect(sequence.singleTip).toBe(true);
        expect(sequence.isLastStep).toBe(true);
    });

    it('treats the last remaining tip as single until a multi-tip series is started', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: true,
            burnEligible: true,
            hasSeenPlus: true,
            hasSeenWysiwyg: true,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.BURN);
        expect(sequence.step).toBe(2);
        expect(sequence.singleTip).toBe(true);
        expect(sequence.isLastStep).toBe(true);
    });

    it('skips series chrome when burn is the only eligible tip', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: false,
            wysiwygEligible: false,
            burnEligible: true,
            hasSeenPlus: false,
            hasSeenWysiwyg: false,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.BURN);
        expect(sequence.step).toBe(0);
        expect(sequence.singleTip).toBe(true);
        expect(sequence.isLastStep).toBe(true);
    });

    it('skips series chrome when plus is the only eligible tip', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: false,
            burnEligible: false,
            hasSeenPlus: false,
            hasSeenWysiwyg: false,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.PLUS);
        expect(sequence.singleTip).toBe(true);
        expect(sequence.isLastStep).toBe(true);
    });

    it('skips series chrome when rich-text is the only remaining tip', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: true,
            burnEligible: false,
            hasSeenPlus: true,
            hasSeenWysiwyg: false,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.WYSIWYG);
        expect(sequence.step).toBe(1);
        expect(sequence.singleTip).toBe(true);
        expect(sequence.isLastStep).toBe(true);
    });

    it('keeps series chrome on the rich-text tip when burn still follows', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: true,
            burnEligible: true,
            hasSeenPlus: true,
            hasSeenWysiwyg: false,
            hasSeenBurn: false,
        });

        expect(sequence.currentId).toBe(ComposerTourTipId.WYSIWYG);
        expect(sequence.step).toBe(1);
        expect(sequence.singleTip).toBe(false);
        expect(sequence.isLastStep).toBe(false);
    });

    it('drops already-seen later tips so rich-text is last when burn was seen', () => {
        const sequence = resolveComposerTourSequence({
            plusEligible: true,
            wysiwygEligible: true,
            burnEligible: true,
            hasSeenPlus: true,
            hasSeenWysiwyg: false,
            hasSeenBurn: true,
        });

        expect(sequence.path).toEqual([ComposerTourTipId.PLUS, ComposerTourTipId.WYSIWYG]);
        expect(sequence.currentId).toBe(ComposerTourTipId.WYSIWYG);
        expect(sequence.step).toBe(1);
        expect(sequence.singleTip).toBe(true);
        expect(sequence.isLastStep).toBe(true);
    });
});
