// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {autoUpdate, flip, FloatingPortal, offset, shift, useFloating} from '@floating-ui/react';
import React, {useEffect} from 'react';
import {defineMessages, useIntl} from 'react-intl';

import {Toast} from '@mattermost/compass-ui/components/toast';

// Space between the call button and the toast, as --spacing-xxs, and the least space kept from the window's edge.
const GAP = 4;
const EDGE_PADDING = 8;

const DURATION = 3000;

// What the toast says, which CallMenu also reads aloud: a screen reader often skips a status region that appears with
// its text already in it.
export const callLinkCopyMessages = defineMessages({
    copied: {
        id: 'call_menu.call_link_copied',
        defaultMessage: 'Call link copied',
        description: 'Toast under the call button, also read by screen readers, after Copy call link put the link to join a call in the channel on the clipboard.',
    },
    failed: {
        id: 'call_menu.call_link_copy_failed',
        defaultMessage: "Couldn't copy call link",
        description: 'Toast under the call button, also read by screen readers, when Copy call link could not put the link on the clipboard, for example because the browser blocked it.',
    },
});

type Props = {

    // The call button the toast sits under.
    anchor: HTMLElement | null;
    copied: boolean;

    // The toast's time ran out or its close button was pressed.
    onHide: () => void;
};

/**
 * Confirms Copy call link from the Start call menu, shown under the call button. It is portalled to the page, so a
 * scrolling container such as the profile popover doesn't clip it. It hides itself after a few seconds, counted from
 * when it mounts: give it a new key for each copy so it starts over.
 */
export const CallLinkCopyToast = (props: Props) => {
    const {onHide} = props;
    const {formatMessage} = useIntl();

    // Runs once per mount as long as onHide is stable; the parent gives each copy a new key to start over.
    useEffect(() => {
        const timer = window.setTimeout(onHide, DURATION);
        return () => window.clearTimeout(timer);
    }, [onHide]);

    const {refs, floatingStyles} = useFloating({
        elements: {reference: props.anchor},
        placement: 'bottom-end',
        strategy: 'fixed',
        middleware: [offset(GAP), flip(), shift({padding: EDGE_PADDING})],
        whileElementsMounted: autoUpdate,
    });

    return (
        <FloatingPortal>
            <div
                ref={refs.setFloating}
                className='CallLinkCopyToast'
                style={floatingStyles}
            >
                <Toast
                    type={props.copied ? 'general' : 'danger'}
                    message={formatMessage(props.copied ? callLinkCopyMessages.copied : callLinkCopyMessages.failed)}
                    dismissLabel={formatMessage({id: 'general_button.close', defaultMessage: 'Close'})}
                    onDismiss={props.onHide}
                />
            </div>
        </FloatingPortal>
    );
};
