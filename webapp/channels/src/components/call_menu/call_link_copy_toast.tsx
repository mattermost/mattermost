// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {autoUpdate, flip, FloatingPortal, offset, shift, useFloating} from '@floating-ui/react';
import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {Toast} from '@mattermost/compass-ui/components/toast';

// Space between the call button and the toast, as --spacing-xxs, and the least space kept from the window's edge.
const GAP = 4;
const EDGE_PADDING = 8;

type Props = {

    // The call button the toast sits under.
    anchor: HTMLElement | null;
    copied: boolean;
    onDismiss: () => void;

    // The pointer moved onto or off the toast, which holds its auto-dismiss timer meanwhile.
    onPause: () => void;
    onResume: () => void;
};

/**
 * Confirms Copy call link from the Start call menu, shown under the call button. It is portalled to the page, so a
 * scrolling container such as the profile popover doesn't clip it.
 */
export const CallLinkCopyToast = (props: Props) => {
    const {formatMessage} = useIntl();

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
                        id='start_call_menu.call_link_copied'
                        defaultMessage='Call link copied'
                        description='Toast under the call button after Copy call link put the link to join a call in the channel on the clipboard.'
                    />
                }
                dismissLabel={formatMessage({id: 'general_button.close', defaultMessage: 'Close'})}
                onDismiss={props.onDismiss}
            />
        );
    } else {
        toast = (
            <Toast
                type='danger'
                message={
                    <FormattedMessage
                        id='start_call_menu.call_link_copy_failed'
                        defaultMessage="Couldn't copy call link"
                        description='Toast under the call button when Copy call link could not put the link on the clipboard, for example because the browser blocked it.'
                    />
                }
                dismissLabel={formatMessage({id: 'general_button.close', defaultMessage: 'Close'})}
                onDismiss={props.onDismiss}
            />
        );
    }

    return (
        <FloatingPortal>
            <div
                ref={refs.setFloating}
                className='CallLinkCopyToast'
                style={floatingStyles}
                onMouseEnter={props.onPause}
                onMouseLeave={props.onResume}
            >
                {toast}
            </div>
        </FloatingPortal>
    );
};
