// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useState} from 'react';
import {FormattedMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {TourTip, useMeasurePunchouts} from '@mattermost/components';

import {savePreferences} from 'mattermost-redux/actions/preferences';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/common';
import {getInt} from 'mattermost-redux/selectors/entities/preferences';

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
};

const WysiwygEditorTourTip = ({anchorId}: Props) => {
    const dispatch = useDispatch();
    const currentUserId = useSelector(getCurrentUserId);
    const hasSeenTip = useSelector(hasSeenWysiwygEditorTourTip);
    const [showTourTip, setShowTourTip] = useState(false);
    const overlayPunchOut = useMeasurePunchouts([anchorId], [anchorId]);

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

    const handleDismiss = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        dispatch(savePreferences(currentUserId, [seenPreference]));
        setShowTourTip(false);
    }, [currentUserId, dispatch, seenPreference]);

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

    return (
        <div data-testid='wysiwyg-editor-tour'>
            <TourTip
                show={showTourTip}
                screen={screen}
                title={title}
                overlayPunchOut={overlayPunchOut}
                placement='top-start'
                pulsatingDotPlacement='top-end'

                // Same corner as the composer plus tip — both anchor to the + button.
                pulsatingDotTranslate={{x: 7, y: -7}}
                step={1}
                singleTip={true}
                showOptOut={false}
                interactivePunchOut={false}
                handleOpen={handleOpen}
                handleDismiss={handleDismiss}
                handlePrevious={handleDismiss}
                handleNext={handleTryItOut}
                prevBtn={
                    <FormattedMessage
                        id='wysiwyg_editor.tour_tip.dismiss'
                        defaultMessage='Not now'
                    />
                }
                nextBtn={
                    <FormattedMessage
                        id='wysiwyg_editor.tour_tip.try_it_out'
                        defaultMessage='Try it out'
                    />
                }
                width={352}
                tippyBlueStyle={true}
                hideBackdrop={true}
                className='WysiwygEditorTourTip'
            />
        </div>
    );
};

export default WysiwygEditorTourTip;
