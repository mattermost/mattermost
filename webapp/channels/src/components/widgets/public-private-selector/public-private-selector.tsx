// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback, type JSX} from 'react';
import {useIntl} from 'react-intl';

import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {ChannelType} from '@mattermost/types/channels';

import CheckCircleIcon from 'components/widgets/icons/check_circle_icon';
import GlobeCircleSolidIcon from 'components/widgets/icons/globe_circle_solid_icon';
import LockCircleSolidIcon from 'components/widgets/icons/lock_circle_solid_icon';
import UpgradeBadge from 'components/widgets/icons/upgrade_badge_icon';

import {Constants} from 'utils/constants';

import './public-private-selector.scss';

const ARROW_KEY_STEPS: Record<string, number> = {ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1};

export type PluginOptionButtonProps = {
    id: string;
    label: React.ReactNode;
    description: React.ReactNode;
    icon: React.ReactNode;
};

type BigButtonSelectorProps = {
    id: string;
    title: string | React.ReactNode;
    description: string | React.ReactNode;
    iconSVG: (props: React.HTMLAttributes<HTMLSpanElement>) => JSX.Element;
    titleClassName?: string;
    descriptionClassName?: string;
    iconClassName?: string;
    tooltip?: string;
    selected?: boolean;
    disabled?: boolean;
    locked?: boolean;
    tabbable: boolean;
    onClick: (id: string) => void;
};

const BigButtonSelector = ({
    id,
    title,
    description,
    iconSVG: IconSVG,
    titleClassName,
    descriptionClassName,
    iconClassName,
    tooltip,
    selected,
    disabled,
    locked,
    tabbable,
    onClick,
}: BigButtonSelectorProps) => {
    const handleOnClick = useCallback(
        (e: React.MouseEvent<HTMLButtonElement, MouseEvent>) => {
            e.preventDefault();
            onClick(id);
        },
        [id, onClick],
    );

    const button = (
        <button
            id={`public-private-selector-button-${id}`}
            className={classNames('public-private-selector-button', {selected, disabled, locked})}
            role='radio'
            aria-checked={Boolean(selected)}
            aria-disabled={disabled || locked || undefined}
            tabIndex={tabbable ? 0 : -1}
            onClick={handleOnClick}
        >
            <IconSVG className={classNames('public-private-selector-button-icon', iconClassName)}/>
            <div className='public-private-selector-button-text'>
                <div className={classNames('public-private-selector-button-title', titleClassName)}>
                    {title}
                    {locked && <UpgradeBadge className='public-private-selector-button-icon-upgrade'/>}
                </div>
                <div className={classNames('public-private-selector-button-description', descriptionClassName)}>
                    {description}
                </div>
            </div>
            {selected && <CheckCircleIcon className='public-private-selector-button-icon-check'/>}
        </button>
    );

    if (!tooltip) {
        return button;
    }

    return (
        <WithTooltip
            title={tooltip}
        >
            {button}
        </WithTooltip>
    );
};

type ButtonSelectorProps = {
    title?: string | React.ReactNode;
    description?: string | React.ReactNode;
    titleClassName?: string;
    descriptionClassName?: string;
    iconClassName?: string;
    tooltip?: string;
    selected?: boolean;
    disabled?: boolean;
    locked?: boolean;
};

type PublicPrivateSelectorProps = {
    selected: string;
    className?: string;
    ariaLabel?: string;
    publicButtonProps?: ButtonSelectorProps;
    privateButtonProps?: ButtonSelectorProps;
    pluginOptions?: PluginOptionButtonProps[];

    /** Shows only `pluginOptions`, for a modal opened for one plugin's channel types. */
    hideBuiltInOptions?: boolean;
    onChange: (selected: string) => void;
};

const PublicPrivateSelector = ({
    selected,
    className,
    ariaLabel,
    publicButtonProps: {
        title: titlePublic,
        description: descriptionPublic,
        titleClassName: titleClassNamePublic,
        descriptionClassName: descriptionClassNamePublic,
        iconClassName: iconClassNamePublic,
        tooltip: tooltipPublic,
        disabled: disabledPublic,
        locked: lockedPublic,
    } = {} as ButtonSelectorProps,
    privateButtonProps: {
        title: titlePrivate,
        description: descriptionPrivate,
        titleClassName: titleClassNamePrivate,
        descriptionClassName: descriptionClassNamePrivate,
        iconClassName: iconClassNamePrivate,
        tooltip: tooltipPrivate,
        disabled: disabledPrivate,
        locked: lockedPrivate,
    } = {} as ButtonSelectorProps,
    pluginOptions,
    hideBuiltInOptions = false,
    onChange,
}: PublicPrivateSelectorProps) => {
    const {formatMessage} = useIntl();

    const canSelectPublic = !disabledPublic && !lockedPublic;
    const canSelectPrivate = !disabledPrivate && !lockedPrivate;

    const handleOnClick = useCallback(
        (selection: string) => {
            if (
                selection === selected ||
                (selection === Constants.OPEN_CHANNEL && !canSelectPublic) ||
                (selection === Constants.PRIVATE_CHANNEL && !canSelectPrivate)
            ) {
                return;
            }

            onChange(selection);
        },
        [selected, canSelectPublic, canSelectPrivate, onChange],
    );

    const handleKeyDown = useCallback((e: React.KeyboardEvent<HTMLDivElement>) => {
        const step = ARROW_KEY_STEPS[e.key];
        if (!step) {
            return;
        }
        const radios = Array.from(e.currentTarget.querySelectorAll<HTMLElement>('[role="radio"]:not([aria-disabled="true"])'));
        if (radios.length === 0) {
            return;
        }
        e.preventDefault();
        const current = radios.indexOf(document.activeElement as HTMLElement);
        const next = radios[(current + step + radios.length) % radios.length];
        next.focus();
        next.click();
    }, []);

    const optionIds = [
        ...(hideBuiltInOptions ? [] : [Constants.OPEN_CHANNEL, Constants.PRIVATE_CHANNEL]),
        ...(pluginOptions?.map((option) => option.id) ?? []),
    ];
    const tabbableId = optionIds.includes(selected) ? selected : optionIds[0];

    return (

        // eslint-disable-next-line jsx-a11y/interactive-supports-focus -- focus moves between the radios (roving tabindex)
        <div
            className={classNames('public-private-selector', className)}
            role='radiogroup'
            aria-label={ariaLabel ?? formatMessage({id: 'public_private_selector.label', defaultMessage: 'Channel type'})}
            onKeyDown={handleKeyDown}
        >
            {!hideBuiltInOptions && (
                <>
                    <BigButtonSelector
                        id={Constants.OPEN_CHANNEL as ChannelType}
                        title={titlePublic || formatMessage({id: 'public_private_selector.public.title', defaultMessage: 'Public'})}
                        description={descriptionPublic || formatMessage({id: 'public_private_selector.public.description', defaultMessage: 'Anyone'})}
                        iconSVG={GlobeCircleSolidIcon}
                        titleClassName={titleClassNamePublic}
                        descriptionClassName={descriptionClassNamePublic}
                        iconClassName={iconClassNamePublic}
                        tooltip={tooltipPublic}
                        selected={selected === Constants.OPEN_CHANNEL}
                        disabled={disabledPublic}
                        locked={lockedPublic}
                        tabbable={tabbableId === Constants.OPEN_CHANNEL}
                        onClick={handleOnClick}
                    />
                    <BigButtonSelector
                        id={Constants.PRIVATE_CHANNEL as ChannelType}
                        title={titlePrivate || formatMessage({id: 'public_private_selector.private.title', defaultMessage: 'Private'})}
                        description={descriptionPrivate || formatMessage({id: 'public_private_selector.private.description', defaultMessage: 'Only invited members'})}
                        iconSVG={LockCircleSolidIcon}
                        titleClassName={titleClassNamePrivate}
                        descriptionClassName={descriptionClassNamePrivate}
                        iconClassName={iconClassNamePrivate}
                        tooltip={tooltipPrivate}
                        selected={selected === Constants.PRIVATE_CHANNEL}
                        disabled={disabledPrivate}
                        locked={lockedPrivate}
                        tabbable={tabbableId === Constants.PRIVATE_CHANNEL}
                        onClick={handleOnClick}
                    />
                </>
            )}
            {pluginOptions?.map((option) => (
                <BigButtonSelector
                    key={option.id}
                    id={option.id}
                    title={option.label}
                    description={option.description}
                    iconSVG={({className: cls}) => <span className={cls}>{option.icon}</span>}
                    selected={selected === option.id}
                    disabled={false}
                    locked={false}
                    tabbable={tabbableId === option.id}
                    onClick={handleOnClick}
                />
            ))}
        </div>
    );
};

export default PublicPrivateSelector;
