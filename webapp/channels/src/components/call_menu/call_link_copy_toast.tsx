// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {autoUpdate, flip, FloatingPortal, offset, shift, useFloating} from '@floating-ui/react';
import React, {useCallback, useEffect, useRef} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {Toast} from '@mattermost/compass-ui/components/toast';

// Space between the call button and the toast, as --spacing-xxs, and the least space kept from the window's edge.
const GAP = 4;
const EDGE_PADDING = 8;

const DURATION = 3000;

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

    const timer = useRef<number | undefined>(undefined);

    // When the toast is due to hide, and how long it had left when the pointer paused it.
    const hidesAt = useRef(0);
    const remaining = useRef(DURATION);

    const hideIn = useCallback((duration: number) => {
        window.clearTimeout(timer.current);
        hidesAt.current = Date.now() + duration;
        timer.current = window.setTimeout(onHide, duration);
    }, [onHide]);

    // Runs once per mount as long as onHide is stable; the parent gives each copy a new key to start over.
    useEffect(() => {
        hideIn(DURATION);
        return () => window.clearTimeout(timer.current);
    }, [hideIn]);

    // The toast waits while the pointer is over it, so it isn't hidden mid-read, and then takes up where it left off.
    function pause() {
        window.clearTimeout(timer.current);
        remaining.current = Math.max(hidesAt.current - Date.now(), 0);
    }

    function resume() {
        hideIn(remaining.current);
    }

    const {refs, floatingStyles} = useFloating({
        elements: {reference: props.anchor},
        placement: 'bottom-end',
        strategy: 'fixed',
        middleware: [offset(GAP), flip(), shift({padding: EDGE_PADDING})],
        whileElementsMounted: autoUpdate,
    });

    let toast;
    if (props.copied) {
        toast = (
            <Toast
                type='general'
                message={
                    <FormattedMessage
                        id='call_menu.call_link_copied'
                        defaultMessage='Call link copied'
                        description='Toast under the call button after Copy call link put the link to join a call in the channel on the clipboard.'
                    />
                }
                dismissLabel={formatMessage({id: 'general_button.close', defaultMessage: 'Close'})}
                onDismiss={props.onHide}
            />
        );
    } else {
        toast = (
            <Toast
                type='danger'
                message={
                    <FormattedMessage
                        id='call_menu.call_link_copy_failed'
                        defaultMessage="Couldn't copy call link"
                        description='Toast under the call button when Copy call link could not put the link on the clipboard, for example because the browser blocked it.'
                    />
                }
                dismissLabel={formatMessage({id: 'general_button.close', defaultMessage: 'Close'})}
                onDismiss={props.onHide}
            />
        );
    }

    return (
        <FloatingPortal>
            <div
                ref={refs.setFloating}
                className='CallLinkCopyToast'
                style={floatingStyles}
                onMouseEnter={pause}
                onMouseLeave={resume}
            >
                {toast}
            </div>
        </FloatingPortal>
    );
};
