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

    // The + menu anchors the picker to the button's top-left, like message
    // priority and rewrite. The formatting-bar button keeps the centered placement.
    const [anchorToPlus, setAnchorToPlus] = useState(false);

    const setPickerOpen = useCallback((open: boolean) => {
        if (!open) {
            setAnchorToPlus(false);
        }
        setShowEmojiPicker(open);
    }, []);

    const insertTextAtCaret = useCallback((text: string) => {
        if (insertWysiwygText) {
            insertWysiwygText(text);
            return;
        }

        const textbox = document.getElementById(textboxId) as HTMLTextAreaElement | undefined;
        if (!textbox) {
            return;
        }

        const needsSpaceBefore = textbox.selectionStart !== 0 && !(/\s/).test(textbox.value[textbox.selectionStart - 1]);
        const textToBeAdded = needsSpaceBefore ? ` ${text} ` : `${text} `;

        focusAndInsertText(textbox, textToBeAdded);
    }, [textboxId, insertWysiwygText]);

    const handleEmojiClick = useCallback((emoji: Emoji) => {
        if (isSystemEmoji(emoji)) {
            insertTextAtCaret(unifiedToUnicode((emoji as SystemEmoji).unified));
        } else {
            const emojiAlias = getEmojiName(emoji);
            if (!emojiAlias) {
                return;
            }
            insertTextAtCaret(`:${emojiAlias}:`);
        }

        setPickerOpen(false);
    }, [insertTextAtCaret, setPickerOpen]);

    const handleGifClick = useCallback((gif: string) => {
        insertTextAtCaret(gif);

        setPickerOpen(false);
    }, [insertTextAtCaret, setPickerOpen]);

    const {
        emojiPicker,
        getReferenceProps,
        setReference,
    } = useEmojiPicker({
        showEmojiPicker,
        setShowEmojiPicker: setPickerOpen,
        placement: anchorToPlus ? 'top-start' : 'top',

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

    const toggleEmojiPicker = useCallback((e?: React.MouseEvent<HTMLButtonElement, MouseEvent>): void => {
        e?.stopPropagation();

        if (formattingBarOpen) {
            setAnchorToPlus(false);
        } else {
            if (plusAnchor) {
                setReference(plusAnchor);
            }
            setAnchorToPlus(true);
        }
        setShowEmojiPicker((prev) => !prev);
    }, [formattingBarOpen, plusAnchor, setReference]);

    const openEmojiPickerFromMenu = useCallback(() => {
        if (plusAnchor) {
            setReference(plusAnchor);
        }
        setAnchorToPlus(true);
        setShowEmojiPicker(true);
    }, [plusAnchor, setReference]);

    let emojiPickerControls = null;
    if (enableEmojiPicker && !isDisabled) {
        emojiPickerControls = (
            <>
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
                        icon={
                            <Icon glyph={<EmoticonHappyOutlineIcon color='currentColor'/>}/>
                        }
                        onClick={toggleEmojiPicker}
                        aria-label={intl.formatMessage({id: 'emoji_picker.emojiPicker.button.ariaLabel', defaultMessage: 'select an emoji'})}
                        disabled={shouldShowPreview}
                        toggled={showEmojiPicker}
                        {...getReferenceProps()}
                    />
                </WithTooltip>
                {emojiPicker}
            </>
        );
    }

    return {
        emojiPicker: emojiPickerControls,
        emojiPickerPortal: enableEmojiPicker && !isDisabled ? emojiPicker : null,
        enableEmojiPicker,
        toggleEmojiPicker,
        openEmojiPickerFromMenu,
    };
};

export default useEditorEmojiPicker;
