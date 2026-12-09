// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {flip, offset, shift} from '@floating-ui/react';
import React, {useCallback, useState} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {EmoticonHappyOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {Emoji, SystemEmoji} from '@mattermost/types/emojis';

import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getEmojiName, isSystemEmoji} from 'mattermost-redux/utils/emoji_utils';

import useEmojiPicker, {useEmojiPickerOffset} from 'components/emoji_picker/use_emoji_picker';
import KeyboardShortcutSequence, {KEYBOARD_SHORTCUTS} from 'components/keyboard_shortcuts/keyboard_shortcuts_sequence';

import {unifiedToUnicode} from 'utils/emoji_utils';
import {focusAndInsertText} from 'utils/exec_commands';
import {horizontallyWithin} from 'utils/floating';

import type {GlobalState} from 'types/store';

const useEditorEmojiPicker = (
    textboxId: string,
    isDisabled: boolean,
    shouldShowPreview: boolean,
    insertWysiwygText?: (text: string) => void,
    plusAnchor: HTMLElement | null = null,
    formattingBarOpen = true,
) => {
    const intl = useIntl();

    const enableEmojiPicker = useSelector((state: GlobalState) => getConfig(state).EnableEmojiPicker === 'true');
    const enableGifPicker = useSelector((state: GlobalState) => getConfig(state).EnableGifPicker === 'true');

    const [showEmojiPicker, setShowEmojiPicker] = useState(false);

    const insertTextAtCaret = useCallback(
        (text: string) => {
            if (insertWysiwygText) {
                insertWysiwygText(text);
                return;
            }

            const textbox = document.getElementById(textboxId) as HTMLTextAreaElement | undefined;
            if (!textbox) {
                return;
            }

            const needsSpaceBefore = textbox.selectionStart !== 0 && !/\s/.test(textbox.value[textbox.selectionStart - 1]);
            const textToBeAdded = needsSpaceBefore ? ` ${text} ` : `${text} `;

            focusAndInsertText(textbox, textToBeAdded);
        },
        [textboxId, insertWysiwygText],
    );

    const handleEmojiClick = useCallback(
        (emoji: Emoji) => {
            if (isSystemEmoji(emoji)) {
                insertTextAtCaret(unifiedToUnicode((emoji as SystemEmoji).unified));
            } else {
                const emojiAlias = getEmojiName(emoji);
                if (!emojiAlias) {
                    return;
                }
                insertTextAtCaret(`:${emojiAlias}:`);
            }

            setShowEmojiPicker(false);
        },
        [insertTextAtCaret],
    );

    const handleGifClick = useCallback(
        (gif: string) => {
            insertTextAtCaret(gif);

            setShowEmojiPicker(false);
        },
        [insertTextAtCaret],
    );

    const {emojiPicker, getReferenceProps, setReference} = useEmojiPicker({
        showEmojiPicker,
        setShowEmojiPicker,
        placement: formattingBarOpen ? 'top' : 'top-start',

        enableGifPicker,
        onGifClick: handleGifClick,
        onEmojiClick: handleEmojiClick,

        overrideMiddleware: [
            offset(useEmojiPickerOffset),
            shift(),
            horizontallyWithin({
                boundary: document.getElementById(textboxId),
            }),
            flip({
                fallbackAxisSideDirection: 'end',
            }),
        ],
    });

    const toggleEmojiPicker = useCallback(
        (e?: React.MouseEvent<HTMLButtonElement, MouseEvent>): void => {
            e?.stopPropagation();

            if (!formattingBarOpen && plusAnchor) {
                setReference(plusAnchor);
            }
            setShowEmojiPicker((prev) => !prev);
        },
        [formattingBarOpen, plusAnchor, setReference],
    );

    const openEmojiPickerFromMenu = useCallback(() => {
        if (plusAnchor) {
            setReference(plusAnchor);
        }
        setShowEmojiPicker(true);
    }, [plusAnchor, setReference]);

    let emojiButton = null;
    if (enableEmojiPicker && !isDisabled) {
        emojiButton = (
            <WithTooltip
                title={
                    <KeyboardShortcutSequence
                        shortcut={KEYBOARD_SHORTCUTS.msgShowEmojiPicker}
                        hoistDescription={true}
                        isInsideTooltip={true}
                    />
                }
            >
                <IconButton
                    id='emojiPickerButton'
                    ref={setReference}
                    size='small'
                    icon={<Icon glyph={<EmoticonHappyOutlineIcon color='currentColor' />} />}
                    aria-label={intl.formatMessage({id: 'emoji_picker.emojiPicker.button.ariaLabel', defaultMessage: 'select an emoji'})}
                    disabled={shouldShowPreview}
                    toggled={showEmojiPicker}
                    {...getReferenceProps()}
                />
            </WithTooltip>
        );
    }

    return {
        emojiButton,
        emojiPicker: enableEmojiPicker && !isDisabled ? emojiPicker : null,
        enableEmojiPicker,
        toggleEmojiPicker,
        openEmojiPickerFromMenu,
    };
};

export default useEditorEmojiPicker;
