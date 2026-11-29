// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {memo, useCallback, useMemo} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {SendIcon} from '@mattermost/compass-icons/components';
import {ShortcutKeys} from '@mattermost/shared/components/shortcut_key';
import type {ShortcutDefinition} from '@mattermost/shared/components/tooltip';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {SchedulingInfo} from '@mattermost/types/schedule_post';

import {isScheduledPostsEnabled} from 'mattermost-redux/selectors/entities/scheduled_posts';

import {isSendOnCtrlEnter} from 'selectors/preferences';

import {SendPostOptions} from 'components/advanced_text_editor/send_button/send_post_options';

import type {RepeatDisabledReason} from 'utils/scheduled_post_repeat';

import './send_button.scss';

type SendButtonProps = {
    handleSubmit: (schedulingInfo?: SchedulingInfo) => Promise<{error?: string}>;
    disabled: boolean;
    channelId: string;
    repeatDisabledReason?: RepeatDisabledReason;

    /** Agent chat has no scheduled or repeating send. The split stays off. */
    hideSchedule?: boolean;

    /** Agent chat. 32px square, IconButton corner. */
    round?: boolean;
    schedulingBlockedReason?: string;
};

const SendButton = ({disabled, handleSubmit, channelId, repeatDisabledReason, schedulingBlockedReason, hideSchedule = false, round = false}: SendButtonProps) => {
    const {formatMessage} = useIntl();
    const isScheduledPostEnabled = useSelector(isScheduledPostsEnabled) && !hideSchedule;

    const sendMessage = useCallback((e: React.FormEvent, schedulingInfo?: SchedulingInfo) => {
        e?.stopPropagation();
        e?.preventDefault();
        handleSubmit(schedulingInfo);
    }, [handleSubmit]);

    const sendOnCtrlEnter = useSelector(isSendOnCtrlEnter);

    const sendNowKeyboardShortcutDescriptor = useMemo<ShortcutDefinition>(() => {
        const shortcutDefinition: ShortcutDefinition = {
            default: [
                ShortcutKeys.enter,
            ],
            mac: [
                ShortcutKeys.enter,
            ],
        };

        if (sendOnCtrlEnter) {
            shortcutDefinition.default.unshift(ShortcutKeys.ctrl);
            shortcutDefinition.mac?.unshift(ShortcutKeys.cmd);
        }

        return shortcutDefinition;
    }, [sendOnCtrlEnter]);

    return (
        <div
            className={classNames('splitSendButton', {
                disabled,
                scheduledPost: isScheduledPostEnabled,
                'splitSendButton--round': round,
                'splitSendButton--pill': !round,
            })}
        >
            <WithTooltip
                title={formatMessage({id: 'create_post_button.option.send_now', defaultMessage: 'Send Now'})}
                shortcut={sendNowKeyboardShortcutDescriptor}
                disabled={disabled}
            >
                <button
                    className={classNames('SendMessageButton', {disabled}, {singleAction: !isScheduledPostEnabled})}
                    data-testid='SendMessageButton'
                    tabIndex={0}
                    aria-label={formatMessage({
                        id: 'create_post_button.option.send_now',
                        defaultMessage: 'Send Now',
                    })}
                    disabled={disabled}
                    onClick={sendMessage}
                >
                    <SendIcon
                        size={18}
                        color='currentColor'
                        className={round ? 'SendMessageButton__icon' : undefined}
                    />
                </button>
            </WithTooltip>

            {
                isScheduledPostEnabled &&
                <SendPostOptions
                    disabled={disabled}
                    onSelect={handleSubmit}
                    channelId={channelId}
                    repeatDisabledReason={repeatDisabledReason}
                    blockedReason={schedulingBlockedReason}
                />
            }
        </div>
    );
};

export default memo(SendButton);
