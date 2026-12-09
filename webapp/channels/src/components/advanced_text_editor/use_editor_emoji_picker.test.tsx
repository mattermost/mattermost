// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import useEditorEmojiPicker from './use_editor_emoji_picker';

jest.mock('components/emoji_picker/emoji_picker_tabs', () => () => <div className='emoji-picker'>{'picker'}</div>);

function rect(top: number, left: number): DOMRect {
    return {
        top,
        left,
        right: left + 32,
        bottom: top + 32,
        width: 32,
        height: 32,
        x: left,
        y: top,
        toJSON: () => '',
    } as DOMRect;
}

function Harness({plusAnchor}: {plusAnchor: HTMLElement | null}) {
    const picker = useEditorEmojiPicker('post_textbox', false, false, undefined, plusAnchor, false);
    return (
        <>
            <button
                type='button'
                onClick={picker.openEmojiPickerFromMenu}
            >
                {'Open from menu'}
            </button>
            {picker.emojiPicker}
        </>
    );
}

describe('useEditorEmojiPicker', () => {
    const state = {
        entities: {
            general: {
                config: {
                    EnableEmojiPicker: 'true',
                },
            },
        },
    };

    it('anchors to the passed plusAnchor rather than another composer button with the same id', async () => {
        const portal = document.createElement('div');
        portal.id = 'root-portal';
        const textbox = document.createElement('textarea');
        textbox.id = 'post_textbox';
        textbox.getBoundingClientRect = () =>
            ({
                top: 80,
                left: 40,
                right: 760,
                bottom: 520,
                width: 720,
                height: 440,
                x: 40,
                y: 80,
                toJSON: () => '',
            }) as DOMRect;

        let otherReads = 0;
        let ownReads = 0;
        const otherButton = document.createElement('button');
        otherButton.id = 'agentComposerMenuButton';
        otherButton.getBoundingClientRect = () => {
            otherReads += 1;
            return rect(100, 10);
        };
        const ownAnchor = document.createElement('div');
        ownAnchor.getBoundingClientRect = () => {
            ownReads += 1;
            return rect(400, 80);
        };
        document.body.append(portal, textbox, otherButton, ownAnchor);

        try {
            renderWithContext(<Harness plusAnchor={ownAnchor} />, state);
            await userEvent.click(screen.getByRole('button', {name: 'Open from menu'}));

            await waitFor(() => {
                expect(document.querySelector('.emoji-picker')).toBeInTheDocument();
            });
            await waitFor(() => {
                expect(ownReads).toBeGreaterThan(0);
            });
            expect(otherReads).toBe(0);
        } finally {
            portal.remove();
            textbox.remove();
            otherButton.remove();
            ownAnchor.remove();
        }
    });
});
