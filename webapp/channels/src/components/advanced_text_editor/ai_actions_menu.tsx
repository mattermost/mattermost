// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useRef} from 'react';
import type {JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {ChevronRightIcon, CreationOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';

import PluggableErrorBoundary from 'plugins/pluggable/error_boundary';
import Constants from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

import type {GlobalState} from 'types/store';
import type {PostDraft} from 'types/store/draft';
import type {AIActionMenuItemComponent} from 'types/store/plugins';

const AIActionsMenuTrigger = Menu.createMenuIconButtonTrigger({size: 'small'});

interface AIActionsMenuProps {
    draft: PostDraft;
    getSelectedText: () => {start: number; end: number};
    updateText: (message: string) => void;
    channelId: string;
    isRHS: boolean;
    onOpenRewrite?: (anchor: HTMLElement | null) => void;
    aiRewriteEnabled?: boolean;

    // Render the rows inside the composer + menu instead of a separate button.
    embedded?: boolean;
}

const AIActionsMenu = ({
    draft,
    getSelectedText,
    updateText,
    channelId,
    isRHS,
    onOpenRewrite,
    aiRewriteEnabled,
    embedded = false,
}: AIActionsMenuProps): JSX.Element | null => {
    const {formatMessage} = useIntl();
    const standaloneAnchorRef = useRef<HTMLDivElement>(null);

    const pluginItems = useSelector((state: GlobalState) => state.plugins.components.AIActionMenuItem) as AIActionMenuItemComponent[] | undefined;

    const sortedItems = useMemo(() => {
        const items = [...(pluginItems || [])];
        items.sort((a, b) => a.sortOrder - b.sortOrder);
        return items;
    }, [pluginItems]);

    const hasItems = sortedItems.length > 0 || (aiRewriteEnabled && Boolean(onOpenRewrite));

    const openRewrite = useCallback(() => {
        if (!onOpenRewrite) {
            return;
        }
        onOpenRewrite(embedded ? null : standaloneAnchorRef.current);
    }, [embedded, onOpenRewrite]);

    const handleActionClick = useCallback(
        (action: NonNullable<AIActionMenuItemComponent['action']>) => {
            return () => {
                action({draft, getSelectedText, updateText, channelId, isRHS});
            };
        },
        [draft, getSelectedText, updateText, channelId, isRHS],
    );

    if (!hasItems) {
        return null;
    }

    const rows = [
        ...sortedItems.map((item) => {
            if (item.component) {
                const PluginComponent = item.component;
                return (
                    <Menu.SubMenu
                        key={item.id}
                        id={`ai-action-${item.id}`}
                        menuId={`ai-action-submenu-${item.id}`}
                        leadingElement={item.icon}
                        labels={<span>{item.text}</span>}
                        trailingElements={<ChevronRightIcon size={18} />}
                    >
                        <div
                            role='presentation'
                            onClick={(e) => e.stopPropagation()}
                            onKeyDown={(e) => {
                                if (isKeyPressed(e, Constants.KeyCodes.TAB)) {
                                    e.stopPropagation();
                                }
                            }}
                        >
                            <PluggableErrorBoundary pluginId={item.pluginId}>
                                <PluginComponent
                                    draft={draft}
                                    getSelectedText={getSelectedText}
                                    updateText={updateText}
                                    channelId={channelId}
                                    isRHS={isRHS}
                                />
                            </PluggableErrorBoundary>
                        </div>
                    </Menu.SubMenu>
                );
            }
            if (item.action) {
                return (
                    <Menu.Item
                        key={item.id}
                        id={`ai-action-${item.id}`}
                        role='menuitem'
                        leadingElement={item.icon}
                        labels={<span>{item.text}</span>}
                        onClick={handleActionClick(item.action)}
                    />
                );
            }
            return null;
        }),
        aiRewriteEnabled && onOpenRewrite && (
            <Menu.Item
                key='ai-action-rewrite'
                id='ai-action-rewrite'
                role='menuitem'
                leadingElement={<CreationOutlineIcon size={18} />}
                labels={
                    <FormattedMessage
                        id='texteditor.rewrite'
                        defaultMessage='Rewrite'
                    />
                }
                onClick={openRewrite}
            />
        ),
    ];

    if (embedded) {
        return <>{rows}</>;
    }

    return (
        <div ref={standaloneAnchorRef}>
            <Menu.Container
                menuButton={{
                    id: 'ai-actions-button',
                    as: AIActionsMenuTrigger,
                    class: 'control',
                    'aria-label': formatMessage({
                        id: 'texteditor.ai_actions',
                        defaultMessage: 'AI Actions',
                    }),
                    children: <Icon glyph={<CreationOutlineIcon />} />,
                }}
                menuButtonTooltip={{
                    text: formatMessage({
                        id: 'texteditor.ai_actions',
                        defaultMessage: 'AI Actions',
                    }),
                }}
                menu={{
                    id: 'ai-actions-menu',
                    'aria-label': formatMessage({
                        id: 'texteditor.ai_actions.menu',
                        defaultMessage: 'AI Actions',
                    }),
                    className: 'ai-actions-menu',
                    compass: true,
                }}
                anchorOrigin={{
                    vertical: 'top',
                    horizontal: 'left',
                }}
                transformOrigin={{
                    vertical: 'bottom',
                    horizontal: 'left',
                }}
            >
                {rows}
            </Menu.Container>
        </div>
    );
};

export default AIActionsMenu;
