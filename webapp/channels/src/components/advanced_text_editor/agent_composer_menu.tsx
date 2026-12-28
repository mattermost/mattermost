// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {memo, useCallback, useContext, type ReactElement, type ReactNode} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {
    AlertCircleOutlineIcon,
    CheckIcon,
    EmoticonHappyOutlineIcon,
    FireIcon,
    FormatLetterCaseIcon,
    PaperclipIcon,
    PlusIcon,
} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';

import {closeModal} from 'actions/views/modals';

import * as Menu from 'components/menu';
import type {FirstMenuItemProps} from 'components/menu';
import {MenuContext} from 'components/menu/menu_context';

import type {FileUploadMethodAction} from 'types/store/plugins';

import AIActionsMenu from './ai_actions_menu';

const AgentComposerMenuTrigger = Menu.createMenuIconButtonTrigger({
    size: 'small',
    className: 'agent-composer-menu-button',
});

type Props = {
    buttonId: string;
    menuId: string;
    disabled?: boolean;
    canAttach: boolean;
    attachDisabled: boolean;
    attachBlockedReason?: string;
    onAttach: () => void;

    // Upload sources plugins register. They sit under Attach files and are
    // shown only while attaching is allowed.
    pluginUploadMethods?: FileUploadMethodAction[];
    onPluginUploadMethod?: (action: FileUploadMethodAction['action']) => void;
    enableEmojiPicker: boolean;
    emojiDisabled: boolean;
    onEmoji: () => void;
    formattingOpen: boolean;
    formattingDisabled: boolean;
    onToggleFormatting: () => void;
    priority?: {
        disabled: boolean;
        onOpen: () => void;
    } | null;
    burnOnRead?: {
        on: boolean;
        disabled: boolean;

        // Why it can't be turned on right now. Shown under the label.
        blockedReason?: string;
        onToggle: () => void;
    } | null;

    // Opens the field picker from this + button. Omitted when there is nothing to add.
    attributes?: {

        // Why nothing can be added right now. Shown under the label; the row is disabled.
        blockedReason?: string;
        onOpen: () => void;
    } | null;
    aiActions?: Omit<React.ComponentProps<typeof AIActionsMenu>, 'embedded'> | null;

    // Fires when the menu opens. The plus tour uses this to expand its tip card.
    onOpen?: () => void;

    // Fires when the menu closes (Escape, item select, etc.). The plus tour uses this
    // to clear forced-open so the tip dot / + can reopen the menu.
    onClose?: () => void;

    // Optional controlled open. Used so the plus tour's pulsing dot can open the menu.
    isMenuOpen?: boolean;

    // While the plus tour card is open, block MUI click-away close so the tip overlay
    // cannot dismiss the menu underneath. Escape still closes; Tab can leave for Got it.
    hideBackdrop?: boolean;
};

const attachLabel = (
    <FormattedMessage
        id='textbox.agent_menu.attach'
        defaultMessage='Attach files'
        description='Menu item in the agent composer that opens the file picker. A verb phrase: the action the menu item performs.'
    />
);

const emojiLabel = (
    <FormattedMessage
        id='textbox.agent_menu.emoji'
        defaultMessage='Emoji'
        description='Menu item in the agent composer that opens the emoji picker.'
    />
);

const priorityLabel = (
    <FormattedMessage
        id='shortcuts.msgs.formatting_bar.post_priority'
        defaultMessage='Message priority'
    />
);

const burnOnReadLabel = (
    <FormattedMessage
        id='burn_on_read.button.tooltip.title'
        defaultMessage='Burn-on-read'
    />
);

const attributesLabel = (
    <FormattedMessage
        id='post_attributes.composer.add'
        defaultMessage='Add attributes'
        description='Tooltip and accessible label of the button in the message composer formatting bar, and the label of the matching row in the composer + menu, that opens a menu of attributes to add to the message being written. Plural noun after a verb.'
    />
);

// compass-icons has no tag glyph. This is the same 24px outline the other
// items use, so Add attributes lines up with Attach, Emoji, and formatting.
const TagOutlineIcon = ({size, color}: {size?: number | string; color?: string}) => (
    <svg
        xmlns='http://www.w3.org/2000/svg'
        width={size || '1em'}
        height={size || '1em'}
        fill={color || 'currentColor'}
        viewBox='0 0 24 24'
        aria-hidden={true}
    >
        <path d='M21.41 11.58L12.41 2.58A2 2 0 0 0 11 2H4A2 2 0 0 0 2 4V11A2 2 0 0 0 2.59 12.42L11.59 21.42A2 2 0 0 0 13 22A2 2 0 0 0 14.41 21.41L21.41 14.41A2 2 0 0 0 22 13A2 2 0 0 0 21.41 11.58M13 20L4 11V4H11L20 13M6.5 5A1.5 1.5 0 1 1 5 6.5A1.5 1.5 0 0 1 6.5 5Z'/>
    </svg>
);

// A label with the reason it can't be used right now under it.
const withReason = (label: ReactElement<any>, reason?: string): ReactElement<any> => (reason ? (
    <>
        {label}
        <span>{reason}</span>
    </>
) : label);

const showFormattingLabel = (
    <FormattedMessage
        id='textbox.agent_menu.show_formatting'
        defaultMessage='Show formatting'
        description='Menu item in the composer + menu that opens the formatting bar.'
    />
);

const hideFormattingLabel = (
    <FormattedMessage
        id='textbox.agent_menu.hide_formatting'
        defaultMessage='Hide formatting'
        description='Menu item in the composer + menu that closes the formatting bar.'
    />
);

type ImmediateMenuRowProps = FirstMenuItemProps & {
    menuId: string;
    labels: ReactElement<any>;
    icon: ReactNode;
    disabled?: boolean;
    onSelect: () => void;
};

// Runs in the click gesture (required by Safari for file dialogs) and closes the menu.
const ImmediateMenuRow = ({menuId, labels, icon, disabled, onSelect, ...otherProps}: ImmediateMenuRowProps) => {
    const menu = useContext(MenuContext);
    const dispatch = useDispatch();

    return (
        <Menu.Item
            {...otherProps}
            labels={labels}
            leadingElement={icon}
            onClick={() => {
                onSelect();
                if (menu.close) {
                    menu.close();
                } else {
                    dispatch(closeModal(menuId));
                }
            }}
            disabled={disabled}
            disableCloseOnSelect={true}
        />
    );
};

/**
 * The left + menu on the composer. Attach, attributes, and formatting live here;
 * emoji, message priority, burn-on-read, skills, and rewrite join while the formatting bar is hidden.
 */
const AgentComposerMenu = ({
    buttonId,
    menuId,
    disabled = false,
    canAttach,
    attachDisabled,
    attachBlockedReason,
    onAttach,
    pluginUploadMethods,
    onPluginUploadMethod,
    enableEmojiPicker,
    emojiDisabled,
    onEmoji,
    formattingOpen,
    formattingDisabled,
    onToggleFormatting,
    priority,
    burnOnRead,
    attributes,
    aiActions,
    onOpen,
    onClose,
    isMenuOpen,
    hideBackdrop,
}: Props) => {
    const {formatMessage} = useIntl();
    const label = formatMessage({
        id: 'textbox.agent_menu',
        defaultMessage: 'Message options',
        description: 'Accessible name of the + button on the composer. Opens a menu of attach, attributes, and formatting. Emoji, priority, burn-on-read, skills, and rewrite join this menu while the formatting bar is hidden.',
    });
    const handleToggle = useCallback((open: boolean) => {
        if (open) {
            onOpen?.();
        } else {
            onClose?.();
        }
    }, [onOpen, onClose]);

    return (
        <Menu.Container
            menuButton={{
                id: buttonId,
                dataTestId: 'agent-composer-menu-button',
                as: AgentComposerMenuTrigger,
                'aria-label': label,
                disabled,
                children: <Icon glyph={<PlusIcon/>}/>,
            }}
            menuButtonTooltip={{text: label}}
            menu={{
                id: menuId,
                'aria-label': label,
                onToggle: handleToggle,
                isMenuOpen,
                hideBackdrop,
                allowEscapeClose: hideBackdrop,
                disableEnforceFocus: hideBackdrop,
                compass: true,
            }}
            anchorOrigin={{vertical: 'top', horizontal: 'left'}}
            transformOrigin={{vertical: 'bottom', horizontal: 'left'}}
        >
            {canAttach && (
                <ImmediateMenuRow
                    menuId={menuId}
                    labels={withReason(attachLabel, attachBlockedReason)}
                    icon={<PaperclipIcon size={18}/>}
                    disabled={attachDisabled}
                    onSelect={onAttach}
                />
            )}
            {canAttach && !attachDisabled && onPluginUploadMethod && pluginUploadMethods?.map((method) => (
                <ImmediateMenuRow
                    key={`${method.pluginId}_${method.id}_upload`}
                    menuId={menuId}
                    labels={<span>{method.text}</span>}
                    icon={method.icon}
                    onSelect={() => onPluginUploadMethod(method.action)}
                />
            ))}
            {enableEmojiPicker && (
                <Menu.Item
                    labels={emojiLabel}
                    leadingElement={<EmoticonHappyOutlineIcon size={18}/>}
                    disabled={emojiDisabled}
                    onClick={onEmoji}
                />
            )}
            {attributes && (
                <Menu.Item
                    labels={withReason(attributesLabel, attributes.blockedReason)}
                    leadingElement={<TagOutlineIcon size={18}/>}
                    disabled={Boolean(attributes.blockedReason)}
                    onClick={attributes.onOpen}
                />
            )}
            {priority && (
                <Menu.Item
                    id='messagePriority'
                    labels={priorityLabel}
                    leadingElement={<AlertCircleOutlineIcon size={18}/>}
                    disabled={priority.disabled}
                    onClick={priority.onOpen}
                />
            )}
            {burnOnRead && (
                <Menu.Item
                    labels={withReason(burnOnReadLabel, burnOnRead.on ? undefined : burnOnRead.blockedReason)}
                    leadingElement={<FireIcon size={18}/>}
                    trailingElements={burnOnRead.on ? <CheckIcon size={18}/> : undefined}
                    disabled={burnOnRead.disabled || (!burnOnRead.on && Boolean(burnOnRead.blockedReason))}
                    onClick={burnOnRead.onToggle}
                />
            )}
            {aiActions && (
                <AIActionsMenu
                    {...aiActions}
                    embedded={true}
                />
            )}
            {(canAttach || enableEmojiPicker || Boolean(attributes) || Boolean(priority) || Boolean(burnOnRead) || Boolean(aiActions)) && (
                <Menu.Separator/>
            )}
            <Menu.Item
                labels={formattingOpen ? hideFormattingLabel : showFormattingLabel}
                leadingElement={<FormatLetterCaseIcon size={18}/>}
                onClick={onToggleFormatting}
                disabled={formattingDisabled}
            />
        </Menu.Container>
    );
};

export default memo(AgentComposerMenu);
