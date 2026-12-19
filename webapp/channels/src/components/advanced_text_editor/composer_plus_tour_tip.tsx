// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {TourTip, useMeasurePunchouts} from '@mattermost/components';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/common';
import {getInt} from 'mattermost-redux/selectors/entities/preferences';

import type {GlobalState} from 'types/store';

export const COMPOSER_PLUS_TOUR_TIP_PREFERENCE = 'composer_plus_tour_tip';

export function hasSeenComposerPlusTourTip(state: GlobalState): boolean {
    const currentUserId = getCurrentUserId(state);
    return getInt(state, COMPOSER_PLUS_TOUR_TIP_PREFERENCE, currentUserId, 0) === 1;
}

const title = (
    <FormattedMessage
        id='textbox.plus_tour.title'
        defaultMessage='Message options moved here'
    />
);

const closedBarScreen = (
    <FormattedMessage
        id='textbox.plus_tour.description'
        defaultMessage='Attach files, add an emoji, set a priority, and open formatting from this button. Skills and AI rewrite show up here when they are available.'
    />
);

const openBarScreen = (
    <FormattedMessage
        id='textbox.plus_tour.description_formatting_open'
        defaultMessage='Attach files from this button. Emoji, message priority, and AI actions are in the formatting bar.'
    />
);

const nextBtn = (
    <FormattedMessage
        id='tutorial_tip.got_it'
        defaultMessage='Got it'
    />
);

type Props = {
    anchorId: string;

    // Open + menu id — tip card anchors here so it sits to the right and points at the menu.
    menuId: string;
    formattingBarOpen: boolean;
    onDismiss: () => void;

    // When true (e.g. the + menu just opened), expand the tip card.
    expandTip?: boolean;

    // Opens the + menu when the closed pulsing dot is clicked.
    onOpenMenu?: () => void;
};

const ComposerPlusTourTip = ({
    anchorId,
    menuId,
    formattingBarOpen,
    onDismiss,
    expandTip = false,
    onOpenMenu,
}: Props) => {
    // Start expanded when remounted with expandTip (e.g. after a rewrite unmount).
    const [showTourTip, setShowTourTip] = useState(expandTip);

    // Expand when the + menu opens while this tip is still mounted.
    const [wasExpandTip, setWasExpandTip] = useState(expandTip);
    if (expandTip !== wasExpandTip) {
        setWasExpandTip(expandTip);
        if (expandTip) {
            setShowTourTip(true);
        }
    }

    const overlayPunchOut = useMeasurePunchouts([anchorId], [anchorId]);

    const handleOpen = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        setShowTourTip(true);
        onOpenMenu?.();
    }, [onOpenMenu]);

    const handleDismiss = useCallback((e: React.MouseEvent) => {
        e.preventDefault();
        e.stopPropagation();
        setShowTourTip(false);
        onDismiss();
    }, [onDismiss]);

    return (
        <div data-testid='composer-plus-tour'>
            <TourTip
                show={showTourTip}
                screen={formattingBarOpen ? openBarScreen : closedBarScreen}
                title={title}
                overlayPunchOut={overlayPunchOut}
                placement='right-start'
                offset={[0, 12]}
                floatingReferenceId={menuId}
                entrance='slide-up'
                pulsatingDotPlacement='top-end'

                // Center the 12px core on the + button's top-right corner (32px control).
                pulsatingDotTranslate={{x: 7, y: -7}}
                enlargedPulsatingDotHitArea={true}
                step={1}
                singleTip={true}
                showOptOut={false}
                interactivePunchOut={false}
                handleOpen={handleOpen}
                handleDismiss={handleDismiss}
                handlePrevious={handleDismiss}
                handleNext={handleDismiss}
                nextBtn={nextBtn}
                width={352}
                tippyBlueStyle={true}
                hideBackdrop={true}
            />
        </div>
    );
};

export default ComposerPlusTourTip;
