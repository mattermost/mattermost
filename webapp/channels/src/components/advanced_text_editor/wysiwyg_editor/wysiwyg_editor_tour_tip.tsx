// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useState} from 'react';
import {FormattedMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {ChevronLeftIcon, ChevronRightIcon} from '@mattermost/compass-icons/components';
import {TourTip, useMeasurePunchouts} from '@mattermost/components';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/common';
import {getInt} from 'mattermost-redux/selectors/entities/preferences';

import type {ComposerTourSeriesProps} from 'components/advanced_text_editor/composer_tour_series_props';

import {Preferences} from 'utils/constants';

import type {GlobalState} from 'types/store';

import './wysiwyg_editor_tour_tip.scss';

export const WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE = 'wysiwyg_editor_tour_tip';

export function hasSeenWysiwygEditorTourTip(state: GlobalState): boolean {
    const currentUserId = getCurrentUserId(state);
    return getInt(state, WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE, currentUserId, 0) === 1;
}

type Props = {
    anchorId: string;
    series?: ComposerTourSeriesProps;
};

const WysiwygEditorTourTip = ({anchorId, series}: Props) => {
    const dispatch = useDispatch();
    const currentUserId = useSelector(getCurrentUserId);
    const hasSeenTip = useSelector(hasSeenWysiwygEditorTourTip);
    const [showTourTip, setShowTourTip] = useState(Boolean(series?.startOpen));
    const overlayPunchOut = useMeasurePunchouts([anchorId], [anchorId]);
    const singleTip = series?.singleTip ?? true;

    const seenPreference = useMemo(() => ({
        user_id: currentUserId,
        category: WYSIWYG_EDITOR_TOUR_TIP_PREFERENCE,
        name: currentUserId,
        value: '1',
    }), [currentUserId]);

    const handleOpen = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        setShowTourTip(true);
    }, []);

    const markSeen = useCallback(() => {
        dispatch(savePreferences(currentUserId, [seenPreference]));
        setShowTourTip(false);
    }, [currentUserId, dispatch, seenPreference]);

    const handleDismiss = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        if (!singleTip && series?.onDismissSeries) {
            series.onDismissSeries();
            setShowTourTip(false);
            return;
        }
        markSeen();
    }, [markSeen, series, singleTip]);

    const handleTryItOut = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        dispatch(savePreferences(currentUserId, [
            seenPreference,
            {
                user_id: currentUserId,
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.WYSIWYG_EDITOR,
                value: 'true',
            },
        ]));
        setShowTourTip(false);
    }, [currentUserId, dispatch, seenPreference]);

    const handleNext = useCallback((e: React.MouseEvent) => {
        // Series: mid-step advances; last step Done only marks seen. Single tip keeps Try it out.
        // Do not route through handleDismiss — X ends the whole series; Next only completes this tip.
        if (!singleTip) {
            if (!series?.isLastStep) {
                series?.onAdvance?.();
            }
            markSeen();
            return;
        }
        handleTryItOut(e);
    }, [handleTryItOut, markSeen, series, singleTip]);

    if (hasSeenTip) {
        return null;
    }

    const title = (
        <div className='WysiwygEditorTourTip__title'>
            <FormattedMessage
                id='wysiwyg_editor.tour_tip.title'
                defaultMessage='Try the rich text editor'
            />
            <span className='WysiwygEditorTourTip__badge'>
                <FormattedMessage
                    id='wysiwyg_editor.tour_tip.badge'
                    defaultMessage='NEW'
                />
            </span>
        </div>
    );

    const screen = (
        <p>
            <FormattedMessage
                id='wysiwyg_editor.tour_tip.description'
                defaultMessage='See bold, italics, lists, and headings as you type, without writing markdown. You can switch back anytime in Settings > Display > Rich text editing.'
            />
        </p>
    );

    let prevBtn: React.JSX.Element | undefined = (
        <FormattedMessage
            id='wysiwyg_editor.tour_tip.dismiss'
            defaultMessage='Dismiss'
            description='Secondary button on the standalone rich text editor tour tip that closes it without enabling the editor.'
        />
    );
    let nextBtn: React.JSX.Element = (
        <FormattedMessage
            id='wysiwyg_editor.tour_tip.try_it_out'
            defaultMessage='Try now'
            description='Primary button on the standalone rich text editor tour tip that enables the editor.'
        />
    );
    let prevLeadingGlyph: React.ReactNode;
    let nextTrailingGlyph: React.ReactNode;
    let handlePrevious = handleDismiss;

    if (!singleTip) {
        prevBtn = (
            <FormattedMessage
                id='generic.previous'
                defaultMessage='Previous'
            />
        );
        prevLeadingGlyph = <ChevronLeftIcon/>;
        handlePrevious = series?.onPrevious ?? handleDismiss;
        if (series?.isLastStep) {
            nextBtn = (
                <FormattedMessage
                    id='tutorial_tip.done'
                    defaultMessage='Done'
                />
            );
        } else {
            nextBtn = (
                <FormattedMessage
                    id='tutorial_tip.ok'
                    defaultMessage='Next'
                />
            );
            nextTrailingGlyph = <ChevronRightIcon/>;
        }
    }

    return (
        <div data-testid='wysiwyg-editor-tour'>
            <TourTip
                show={showTourTip}
                screen={screen}
                title={title}
                overlayPunchOut={overlayPunchOut}
                placement='top-start'
                pulsatingDotPlacement='top-start'

                // Top-left of the message box (#post_textbox / AdvancedTextEditor__message).
                pulsatingDotTranslate={{x: -7, y: -7}}

                // TourTip hides Previous when step === 0; single-tip keeps step 1 so Dismiss shows.
                step={singleTip ? 1 : (series?.step ?? 0)}
                tourSteps={series?.tourSteps}
                singleTip={singleTip}
                showOptOut={false}
                interactivePunchOut={false}
                handleOpen={handleOpen}
                handleDismiss={handleDismiss}
                handlePrevious={handlePrevious}
                handleNext={handleNext}
                handleJump={series?.onJump}
                prevBtn={prevBtn}
                prevLeadingGlyph={prevLeadingGlyph}
                nextBtn={nextBtn}
                nextTrailingGlyph={nextTrailingGlyph}
                width={352}
                tippyBlueStyle={true}
                hideBackdrop={true}
                className='WysiwygEditorTourTip'
            />
        </div>
    );
};

export default WysiwygEditorTourTip;
