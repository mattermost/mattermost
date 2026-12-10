// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback} from 'react';
import type {MessageDescriptor} from 'react-intl';
import {FormattedMessage, useIntl} from 'react-intl';

import AlertCircleOutlineIcon from '@mattermost/compass-icons/components/alert-circle-outline';
import CheckIcon from '@mattermost/compass-icons/components/check';
import ContentCopyIcon from '@mattermost/compass-icons/components/content-copy';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import type {IconButtonProps} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import useCopyText from 'components/common/hooks/useCopyText';

import {defineMessages} from 'utils/define_message';

type Props = {
    content: string;
    isForText?: boolean;
    className?: string;
    testId?: string;

    // Tooltip and accessible name before copying, overriding isForText
    label?: MessageDescriptor;

    // Render as a Compass IconButton instead of the inline code block control
    iconButtonProps?: Pick<IconButtonProps, 'size' | 'style' | 'padding'>;
};

const COPY_FEEDBACK_TIMEOUT = 2000;

const CopyButton: React.FC<Props> = (props: Props) => {
    const intl = useIntl();
    const {copiedRecently, copyError, onClick} = useCopyText({
        text: props.content,
        successCopyTimeout: COPY_FEEDBACK_TIMEOUT,
    });

    const copyText = useCallback((e: React.MouseEvent<HTMLElement, MouseEvent>): void => {
        e.preventDefault();
        onClick();
    }, [onClick]);

    let tooltipMessage: MessageDescriptor;
    if (copiedRecently) {
        tooltipMessage = messages.copied;
    } else if (copyError) {
        tooltipMessage = messages.copyFailed;
    } else if (props.label) {
        tooltipMessage = props.label;
    } else if (props.isForText) {
        tooltipMessage = messages.copyText;
    } else {
        tooltipMessage = messages.copyCode;
    }

    const tooltipText = (
        <FormattedMessage {...tooltipMessage}/>
    );

    if (props.iconButtonProps) {
        let glyph = <ContentCopyIcon/>;
        if (copiedRecently) {
            glyph = <CheckIcon/>;
        } else if (copyError) {
            glyph = <AlertCircleOutlineIcon/>;
        }

        return (
            <WithTooltip
                title={tooltipText}
            >
                <IconButton
                    {...props.iconButtonProps}
                    data-testid={props.testId}
                    className={props.className}
                    destructive={copyError}
                    icon={<Icon glyph={glyph}/>}
                    onClick={copyText}
                    aria-label={intl.formatMessage(tooltipMessage)}
                />
            </WithTooltip>
        );
    }

    const spanClassName = classNames('post-code__clipboard', props.className);

    let iconClassName = 'icon icon-content-copy';
    if (copiedRecently) {
        iconClassName = 'icon icon-check';
    } else if (copyError) {
        iconClassName = 'icon icon-alert-circle-outline';
    }

    return (
        <WithTooltip
            title={tooltipText}
        >
            <span
                className={spanClassName}
                onClick={copyText}
                aria-label={intl.formatMessage(tooltipMessage)}
                role='button'
                data-testid={props.testId}
            >
                <i className={iconClassName}/>
            </span>
        </WithTooltip>
    );
};

const messages = defineMessages({
    copied: {
        id: 'copied.message',
        defaultMessage: 'Copied',
    },
    copyCode: {
        id: 'copy.code.message',
        defaultMessage: 'Copy code',
    },
    copyFailed: {
        id: 'copy.failed.message',
        defaultMessage: 'Copy failed',
    },
    copyText: {
        id: 'copy.text.message',
        defaultMessage: 'Copy text',
    },
});

export default CopyButton;
