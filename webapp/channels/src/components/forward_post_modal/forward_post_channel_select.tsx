// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';
import Select, {components} from 'react-select';
import type {OptionProps, SingleValueProps, OnChangeValue, DropdownIndicatorProps, OptionsOrGroups, GroupBase} from 'react-select';

import {
    ChevronDownIcon,
    GlobeIcon,
    LockOutlineIcon,
    MessageTextOutlineIcon,
} from '@mattermost/compass-icons/components';
import type {Channel} from '@mattermost/types/channels';

import {fetchMissingSpaces} from 'mattermost-redux/actions/spaces';
import {getDirectTeammate} from 'mattermost-redux/selectors/entities/channels';
import {getSpaceChannelFilter, isHiddenAsSpaceChannel} from 'mattermost-redux/selectors/entities/spaces';
import {getMyTeams, getTeam} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId, getStatusForUserId, getUser} from 'mattermost-redux/selectors/entities/users';
import {isGuest} from 'mattermost-redux/utils/user_utils';

import {compassIconForName, useChannelIconOverrideName} from 'components/channel_type_icon';
import CustomStatusEmoji from 'components/custom_status/custom_status_emoji';
import ProfilePicture from 'components/profile_picture';
import SharedChannelIndicator from 'components/shared_channel_indicator';
import {flattenItems, type ProviderResults} from 'components/suggestion/suggestion_results';
import SwitchChannelProvider from 'components/suggestion/switch_channel_provider';
import BotTag from 'components/widgets/tag/bot_tag';
import GuestTag from 'components/widgets/tag/guest_tag';

import {getArchiveIconComponent} from 'utils/channel_utils';
import Constants from 'utils/constants';
import * as Utils from 'utils/utils';

import type {GlobalState} from 'types/store';

import {getBaseStyles} from './forward_post_channel_select_styles';

type ChannelTypeFromProvider = Channel & {
    userId?: string;
};

export type ChannelOption = {
    label: string;
    value: string;
    details: ChannelTypeFromProvider;
};

export const makeSelectedChannelOption = (channel: Channel): ChannelOption => ({
    label: channel.display_name || channel.name,
    value: channel.id,
    details: channel,
});

export const FormattedOption = (props: ChannelOption & {className: string; isSingleValue?: boolean}) => {
    const {details} = props;

    const {formatMessage} = useIntl();

    const currentUserId = useSelector((state: GlobalState) => getCurrentUserId(state));
    const user = useSelector((state: GlobalState) => getUser(state, details.userId || ''));
    const status = useSelector((state: GlobalState) => getStatusForUserId(state, details.userId || ''));
    const teammate = useSelector((state: GlobalState) => getDirectTeammate(state, details.id));
    const team = useSelector((state: GlobalState) => getTeam(state, details.team_id));
    const userImageUrl = user?.id && Utils.imageURLForUser(user.id, user.last_picture_update);
    const isPartOfOnlyOneTeam = useSelector((state: GlobalState) => getMyTeams(state).length === 1);

    const channelIsArchived = details.delete_at > 0;
    const overrideName = useChannelIconOverrideName(details.id ? details : undefined);

    let icon;
    const iconProps = {
        size: 16,
        color: 'rgba(var(--center-channel-color-rgb), 0.75)',
    };

    const OverrideIcon = overrideName ? compassIconForName(overrideName) : null;

    if (channelIsArchived) {
        const ArchiveIcon = OverrideIcon ?? getArchiveIconComponent(details.type);
        icon = <ArchiveIcon {...iconProps}/>;
    } else if (details.type === Constants.OPEN_CHANNEL) {
        const OpenIcon = OverrideIcon ?? GlobeIcon;
        icon = <OpenIcon {...iconProps}/>;
    } else if (details.type === Constants.PRIVATE_CHANNEL) {
        const PrivateIcon = OverrideIcon ?? LockOutlineIcon;
        icon = <PrivateIcon {...iconProps}/>;
    } else if (details.type === Constants.THREADS) {
        icon = <MessageTextOutlineIcon {...iconProps}/>;
    } else if (details.type === Constants.GM_CHANNEL) {
        icon = <div className='status status--group'>{'G'}</div>;
    } else {
        icon = (
            <ProfilePicture
                src={userImageUrl}
                status={teammate && teammate.is_bot ? undefined : status}
                size='sm'
            />
        );
    }

    let customStatus = null;

    let name = details.display_name;
    let description = `~${details.name}`;

    let tag = null;
    if (details.type === Constants.DM_CHANNEL) {
        if (teammate?.is_bot) {
            tag = <BotTag/>;
        } else if (isGuest(teammate?.roles ?? '')) {
            tag = <GuestTag/>;
        }

        const emojiStyle = {
            marginBottom: 2,
            marginLeft: 8,
        };

        customStatus = (
            <CustomStatusEmoji
                showTooltip={true}
                userID={user.id}
                emojiStyle={emojiStyle}
            />
        );

        const deactivated = user.delete_at ? ` - ${formatMessage({id: 'channel_switch_modal.deactivated', defaultMessage: 'Deactivated'})}` : '';

        if (details.display_name && !teammate?.is_bot) {
            description = `@${user.username}${deactivated}`;
        } else {
            name = user.username;
            if (user.id === currentUserId) {
                name += ` ${formatMessage({id: 'suggestion.user.isCurrent', defaultMessage: '(you)'})}`;
            }
            description = deactivated;
        }
    } else if (details.type === Constants.GM_CHANNEL) {
        // remove the slug from the option
        name = details.display_name;
        description = '';
    }

    const sharedIcon = details.shared ? (
        <SharedChannelIndicator
            className='shared-channel-icon'
        />
    ) : null;

    const teamName = details.team_id && team ? (
        <span className='option__team-name'>{team.display_name}</span>
    ) : null;

    const componentType = props.isSingleValue ? 'singleValue' : 'option';

    const componentId = `post-forward_channel-select_${componentType}_${details.id}`;

    return (
        <div
            id={componentId}
            className={props.className}
            data-testid={details.name}
            aria-label={name}
        >
            {icon}
            <span className='option__content'>
                <span className='option__content--text'>{name}</span>
                {(isPartOfOnlyOneTeam || details.type === Constants.DM_CHANNEL) && description && (
                    <span className='option__content--description'>{description}</span>
                )}
                {customStatus}
                {sharedIcon}
                {tag}
            </span>
            {!isPartOfOnlyOneTeam && teamName}
        </div>
    );
};

const Option = (props: OptionProps<ChannelOption>) => {
    const {data} = props;

    const teammate = useSelector((state: GlobalState) => getDirectTeammate(state, data.details.id));

    if (teammate?.is_bot) {
        return null;
    }

    return (
        <components.Option {...props}>
            <FormattedOption
                {...data}
                className='option'
            />
        </components.Option>
    );
};

const SingleValue = (props: SingleValueProps<ChannelOption>) => {
    const {data} = props;

    return (
        <components.SingleValue {...props}>
            <FormattedOption
                {...data}
                isSingleValue={true}
                className='singleValue'
            />
        </components.SingleValue>
    );
};

const DropdownIndicator = (props: DropdownIndicatorProps<ChannelOption>) => {
    return (
        <components.DropdownIndicator {...props}>
            <ChevronDownIcon
                size={16}
                color={'rgba(var(--center-channel-color-rgb), 0.75)'}
            />
        </components.DropdownIndicator>
    );
};

type Props<O> = {
    onSelect: (channel: OnChangeValue<O, boolean>) => void;
    currentBodyHeight: number;
    value?: O;
    validChannelTypes?: string[];
};

const DEFAULT_VALID_CHANNEL_TYPES = ['O', 'P', 'D', 'G'];

function ForwardPostChannelSelect({onSelect, value, currentBodyHeight, validChannelTypes = DEFAULT_VALID_CHANNEL_TYPES}: Props<ChannelOption>) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const {current: provider} = useRef<SwitchChannelProvider>(new SwitchChannelProvider());
    const spaceFilter = useSelector(getSpaceChannelFilter);

    useEffect(() => {
        provider.forceDispatch = true;
    }, [provider]);

    // Channels of a team are left out until its space summaries have loaded, so a team whose load failed is
    // tried again when the modal opens.
    useEffect(() => {
        dispatch(fetchMissingSpaces());
    }, [dispatch]);

    const baseStyles = getBaseStyles(currentBodyHeight);

    const isValidChannelType = useCallback((channel: Channel) => {
        return validChannelTypes.includes(channel.type) && !channel.delete_at && !isHiddenAsSpaceChannel(channel, spaceFilter);
    }, [validChannelTypes, spaceFilter]);

    // Built from the current space filter, so that the recent channels of a team whose summaries arrive after
    // the modal opened appear once they have.
    const defaultOptions = useMemo(() => {
        let options: OptionsOrGroups<ChannelOption, GroupBase<ChannelOption>> = [];

        const handleDefaultResults = (res: ProviderResults<any>) => {
            options = [
                {
                    label: formatMessage({id: 'suggestion.mention.recent.channels', defaultMessage: 'Recent'}),
                    options: flattenItems(res).filter((item) => item?.channel && isValidChannelType(item.channel) && !item.deactivated && !item.discoverableNonMember).map((item) => {
                        const {channel} = item;
                        return makeSelectedChannelOption(channel);
                    }),
                },
            ];
        };

        provider.fetchAndFormatRecentlyViewedChannels(handleDefaultResults);
        return options;
    }, [provider, formatMessage, isValidChannelType]);

    const searchChannels = useCallback((query: string) => {
        return new Promise<ChannelOption[]>((resolve) => {
            let callCount = query ? 0 : 1;
            const options: ChannelOption[] = [];

            /** we optimistically assume this callback gets invoked twice when we have a value to be passed into the provider.
             * If, for some reason, we decide to change the behavior of the provider we should change the handling here as well.
             * A comment will be added to the repective section of the provider as well.
             *
             * @see {@link components/suggestion/switch_channel_provider.jsx}
             */
            const handleResults = async (res: ProviderResults<any>) => {
                callCount++;
                await flattenItems(res).filter((item) => item?.channel && isValidChannelType(item.channel) && !item.deactivated && !item.discoverableNonMember).forEach((item) => {
                    const {channel} = item;

                    if (options.findIndex((option) => option.value === channel.id) === -1) {
                        options.push(makeSelectedChannelOption(channel));
                    }
                });

                if (callCount === 2) {
                    resolve(options);
                }
            };

            provider.handlePretextChanged(query, handleResults);
        });
    }, [provider, isValidChannelType]);

    // The results of a query depend on the space filter, and AsyncSelect would keep showing the ones it loaded
    // for the query until the query is edited, so the options are loaded here instead. A change of the filter
    // loads them again, and the results of a search started before it are dropped.
    const [inputValue, setInputValue] = useState('');
    const [loaded, setLoaded] = useState<{query: string; options: ChannelOption[]}>();
    const searchGeneration = useRef(0);

    useEffect(() => {
        const generation = ++searchGeneration.current;
        if (!inputValue) {
            setLoaded(undefined);
            return;
        }

        searchChannels(inputValue).then((options) => {
            if (generation === searchGeneration.current) {
                setLoaded({query: inputValue, options});
            }
        });
    }, [inputValue, searchChannels]);

    const hasQuery = Boolean(inputValue);

    return (
        <Select
            value={value}
            onChange={onSelect}
            inputValue={inputValue}
            onInputChange={setInputValue}
            options={hasQuery ? loaded?.options ?? [] : defaultOptions}
            isLoading={hasQuery && loaded?.query !== inputValue}
            filterOption={null}
            components={{DropdownIndicator, Option, SingleValue}}
            styles={baseStyles}
            placeholder={formatMessage({id: 'forward_post_modal.channel_select.placeholder', defaultMessage: 'Select channel or people'})}
            className='forward-post__select'
            data-testid='forward-post-select'
        />
    );
}

export default ForwardPostChannelSelect;
