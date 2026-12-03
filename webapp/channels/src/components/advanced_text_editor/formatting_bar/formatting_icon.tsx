// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {forwardRef, memo} from 'react';
import {defineMessages, useIntl} from 'react-intl';
import type {TypedMessageDescriptor} from 'react-intl';

import {
    FormatBoldIcon,
    FormatItalicIcon,
    LinkVariantIcon,
    FormatStrikethroughVariantIcon,
    CodeTagsIcon,
    FormatHeaderIcon,
    FormatQuoteOpenIcon,
    FormatListBulletedIcon,
    FormatListNumberedIcon,
} from '@mattermost/compass-icons/components';
import type IconProps from '@mattermost/compass-icons/components/props';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import KeyboardShortcutSequence, {
    KEYBOARD_SHORTCUTS,
} from 'components/keyboard_shortcuts/keyboard_shortcuts_sequence';
import type {
    KeyboardShortcutDescriptor} from 'components/keyboard_shortcuts/keyboard_shortcuts_sequence';

import type {MarkdownMode} from 'utils/markdown/apply_markdown';

interface FormattingIconProps {
    id?: string;
    mode: MarkdownMode;
    onClick?: () => void;
    className?: string;
    disabled?: boolean;
    isActive?: boolean;
}

const MAP_MARKDOWN_MODE_TO_ICON: Record<FormattingIconProps['mode'], React.FC<IconProps>> = {
    bold: FormatBoldIcon,
    italic: FormatItalicIcon,
    link: LinkVariantIcon,
    strike: FormatStrikethroughVariantIcon,
    code: CodeTagsIcon,
    heading: FormatHeaderIcon,
    quote: FormatQuoteOpenIcon,
    ul: FormatListBulletedIcon,
    ol: FormatListNumberedIcon,
};

const MAP_MARKDOWN_MODE_TO_ARIA_LABEL: {readonly bold: TypedMessageDescriptor; readonly italic: TypedMessageDescriptor; readonly link: TypedMessageDescriptor; readonly strike: TypedMessageDescriptor; readonly code: TypedMessageDescriptor; readonly heading: TypedMessageDescriptor; readonly quote: TypedMessageDescriptor; readonly ul: TypedMessageDescriptor; readonly ol: TypedMessageDescriptor} = defineMessages({
    bold: {id: 'accessibility.button.bold', defaultMessage: 'bold'},
    italic: {id: 'accessibility.button.italic', defaultMessage: 'italic'},
    link: {id: 'accessibility.button.link', defaultMessage: 'link'},
    strike: {id: 'accessibility.button.strike', defaultMessage: 'strike through'},
    code: {id: 'accessibility.button.code', defaultMessage: 'code'},
    heading: {id: 'accessibility.button.heading', defaultMessage: 'heading'},
    quote: {id: 'accessibility.button.quote', defaultMessage: 'quote'},
    ul: {id: 'accessibility.button.bulleted_list', defaultMessage: 'bulleted list'},
    ol: {id: 'accessibility.button.numbered_list', defaultMessage: 'numbered list'},
});

const MAP_MARKDOWN_MODE_TO_KEYBOARD_SHORTCUTS: Record<FormattingIconProps['mode'], KeyboardShortcutDescriptor> = {
    bold: KEYBOARD_SHORTCUTS.msgMarkdownBold,
    italic: KEYBOARD_SHORTCUTS.msgMarkdownItalic,
    link: KEYBOARD_SHORTCUTS.msgMarkdownLink,
    strike: KEYBOARD_SHORTCUTS.msgMarkdownStrike,
    code: KEYBOARD_SHORTCUTS.msgMarkdownCode,
    heading: KEYBOARD_SHORTCUTS.msgMarkdownH3,
    quote: KEYBOARD_SHORTCUTS.msgMarkdownQuote,
    ul: KEYBOARD_SHORTCUTS.msgMarkdownUl,
    ol: KEYBOARD_SHORTCUTS.msgMarkdownOl,
};

const FormattingIcon = forwardRef<HTMLButtonElement, FormattingIconProps>((props, ref) => {
    const {mode, onClick, isActive, className, ...otherProps} = props;
    const handleMouseDown = React.useCallback((e: React.MouseEvent<HTMLButtonElement>) => {
        e.preventDefault();
    }, []);

    const CompassIcon = MAP_MARKDOWN_MODE_TO_ICON[mode];
    const {formatMessage} = useIntl();
    const ariaLabelDefinition = MAP_MARKDOWN_MODE_TO_ARIA_LABEL[mode];
    const buttonAriaLabel = formatMessage(ariaLabelDefinition);

    const shortcut = MAP_MARKDOWN_MODE_TO_KEYBOARD_SHORTCUTS[mode];

    return (
        <WithTooltip
            title={
                <KeyboardShortcutSequence
                    shortcut={shortcut}
                    hoistDescription={true}
                    isInsideTooltip={true}
                />
            }
        >
            <IconButton
                ref={ref}
                id={props.id || `FormattingControl_${mode}`}
                size='small'
                icon={<Icon glyph={<CompassIcon/>}/>}
                onClick={onClick}
                onMouseDown={handleMouseDown}
                aria-label={buttonAriaLabel}
                aria-pressed={typeof isActive === 'boolean' ? isActive : undefined}
                toggled={isActive === true}
                className={classNames(className)}
                {...otherProps}
            />
        </WithTooltip>
    );
});

FormattingIcon.displayName = 'FormattingIcon';

export default memo(FormattingIcon);
