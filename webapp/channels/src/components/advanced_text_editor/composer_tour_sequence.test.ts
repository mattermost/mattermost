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

    it('keeps series chrome on burn when earlier tips are still in the path', () => {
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
        expect(sequence.singleTip).toBe(false);
        expect(sequence.isLastStep).toBe(true);
    });

    it('keeps series chrome on the last tip after earlier tips were seen', () => {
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
        expect(sequence.singleTip).toBe(false);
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
});
