// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useEffect, useMemo} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {shallowEqual, useDispatch, useSelector} from 'react-redux';

import {Chip} from '@mattermost/compass-ui/components/chip';
import type {PropertyField, PropertyValue} from '@mattermost/types/properties';

import {getMissingProfilesByIds} from 'mattermost-redux/actions/users';
import {getUser, makeGetDisplayName} from 'mattermost-redux/selectors/entities/users';

import ChannelIcon from 'components/channel_type_icon/channel_icon';
import {useUser} from 'components/common/hooks/useUser';
import type {ChannelFieldMetadata, PostPreviewFieldMetadata, TeamFieldMetadata} from 'components/properties_card_view/properties_card_view';
import {toValueList} from 'components/properties_card_view/propertyValueRenderer/multi_value_utils';
import {textSubtype} from 'components/properties_card_view/propertyValueRenderer/renderable';
import TimestampPropertyRenderer from 'components/properties_card_view/propertyValueRenderer/timestamp_property_renderer/timestamp_property_renderer';
import UserProfileComponent from 'components/user_profile';
import Avatar from 'components/widgets/users/avatar';

import Constants from 'utils/constants';
import {chipColorStyle, getOptionsChipColors} from 'utils/post_attribute_chip_colors';
import {resolveFieldOptionChips} from 'utils/property_options';
import {imageURLForTeam, imageURLForUser} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {usePropertyValueMetadata} from './use_property_value_metadata';

import './post_attribute_chip.scss';

type Props = {
    field: PropertyField;
    value: PropertyValue<unknown>;

    // False inside another control, such as a composer chip that is itself a
    // button: the user's name is then plain text rather than the profile
    // popover's own button. Defaults to true.
    interactive?: boolean;
};

/**
 * A post attribute value as one Compass chip: a multiselect's options joined
 * into one, a multiuser's people as one chip with a stack of avatars.
 *
 * Shared by the chip row under a post and the composer's staged chips, so a
 * staged value looks like the chip it becomes. `PropertyValueRenderer` stays
 * for content flagging, which still draws the richer renderers.
 *
 * The chips are never removable here: `Chip`'s `onRemove` turns Enter and Space
 * into "remove", and the composer needs both to open a chip's value menu. The
 * test ids are the old renderers', so the chip row's tests read the same.
 */
export default function PostAttributeChip({field, value, interactive = true}: Props) {
    switch (field.type) {
    // `select` and `rank` store one option, so the join is that option's label
    // alone.
    case 'select':
    case 'rank':
    case 'multiselect':
        return (
            <OptionsChip
                field={field}
                value={value}
            />
        );

    case 'user':
        return (
            <UserChip
                userId={typeof value.value === 'string' ? value.value : ''}
                interactive={interactive}
            />
        );

    // One person reads as a `user` chip and nobody as nothing, decided here so
    // that only a chip of several people looks up the profiles it needs.
    case 'multiuser': {
        const userIds = toValueList(value.value).map(String);
        if (userIds.length === 0) {
            return null;
        }

        if (userIds.length === 1) {
            return (
                <UserChip
                    userId={userIds[0]}
                    interactive={interactive}
                />
            );
        }

        return (
            <MultiUserChip userIds={userIds}/>
        );
    }

    case 'text':
        return (
            <TextChip
                field={field}
                value={value}
            />
        );

    default:
        return null;
    }
}

// From this many options up, a multiselect chip reads "{first} + N more"
// instead of the joined list, so the count survives the chip's maximum width.
const OPTIONS_COUNT_THRESHOLD = 3;

/**
 * The options in one chip. Up to two are joined with the locale's own
 * separator and no "and"; from three up, a multiselect shows the first and how
 * many others, and only the first gives way when it is long. An entry naming an
 * option that was deleted resolves to nothing and is left out of both. The
 * joined text is the chip's title either way.
 *
 * A chip showing one option is drawn in that option's colour when the webapp
 * understands it. A chip joining several options stays neutral, as no single
 * colour stands for all of them.
 */
function OptionsChip({field, value}: {field: PropertyField; value: PropertyValue<unknown>}) {
    const {formatList} = useIntl();
    const chips = resolveFieldOptionChips(field, value.value);
    if (chips.length === 0) {
        return null;
    }

    const labels = chips.map((chip) => chip.label);
    const joined = formatList(labels, {type: 'unit'});
    const showCount = field.type === 'multiselect' && labels.length >= OPTIONS_COUNT_THRESHOLD;
    const colors = getOptionsChipColors(chips);

    return (
        <Chip
            size='small'
            compact={true}
            className={classNames('PostAttributeChip', 'PostAttributeChip--capped', {'PostAttributeChip--colored': colors})}
            style={chipColorStyle(colors)}
            data-testid='select-property'
            title={joined}
        >
            {showCount ? (
                <span className='PostAttributeChip__usersLabel'>
                    <FormattedMessage
                        id='post_attributes.chip.options_more'
                        defaultMessage='{name} <more>{count, plural, one {+ # more} other {+ # more}}</more>'
                        description='Text of an attribute chip, under a post or in the composer, for an attribute with several selected options. {name} is the first option, which is cut short when it is long; <more> wraps the part that says how many others there are, which is always shown in full; {count} is how many others there are, and selects the plural form.'
                        values={{
                            name: <span className='PostAttributeChip__userName'>{labels[0]}</span>,
                            more: (chunks) => <span className='PostAttributeChip__usersMore'>{chunks}</span>,
                            count: labels.length - 1,
                        }}
                    />
                </span>
            ) : joined}
        </Chip>
    );
}

/**
 * The name keeps `UserProfileComponent`, so clicking it still opens the
 * profile popover, unless the chip sits inside another control. An id whose
 * profile has not arrived renders its "Someone" fallback, as before.
 */
function UserChip({userId, interactive}: {userId: string; interactive: boolean}) {
    const user = useUser(userId);

    return (
        <Chip
            size='small'
            compact={true}
            className='PostAttributeChip'
            data-testid='user-property'
            leadingAvatar={user ? {src: imageURLForUser(user.id, user.last_picture_update), alt: ''} : undefined}
        >
            <UserProfileComponent
                userId={user?.id || ''}
                disablePopover={!interactive}
            />
        </Chip>
    );
}

/**
 * A text value, by subtype. A subtype that stores an id shows what the id
 * names, read from the store by `usePropertyValueMetadata`; nothing is fetched
 * per chip. Every text chip is capped at 124px; the hover card has the rest.
 */
function TextChip({field, value}: {field: PropertyField; value: PropertyValue<unknown>}) {
    const metadata = usePropertyValueMetadata(field, value);
    const stored = value.value === null || value.value === undefined ? '' : String(value.value);

    switch (textSubtype(field)) {
    case 'channel': {
        const channel = (metadata as ChannelFieldMetadata | undefined)?.channel;
        const hasIcon = channel?.type === Constants.OPEN_CHANNEL || channel?.type === Constants.PRIVATE_CHANNEL;

        return (
            <Chip
                size='small'
                compact={true}
                className='PostAttributeChip PostAttributeChip--capped'
                data-testid='channel-property'
                leadingIcon={hasIcon ? <ChannelIcon channel={channel}/> : undefined}
            >
                {channel ? channel.display_name : (
                    <FormattedMessage
                        id='post_card.channel_property.deleted_channel'
                        defaultMessage='Deleted channel ID: {channelId}'
                        values={{channelId: stored}}
                    />
                )}
            </Chip>
        );
    }

    case 'team': {
        const team = (metadata as TeamFieldMetadata | undefined)?.team;
        const image = team ? imageURLForTeam(team) : null;

        return (
            <Chip
                size='small'
                compact={true}
                className='PostAttributeChip PostAttributeChip--capped'
                data-testid='team-property'
                leadingAvatar={image ? {src: image, alt: ''} : undefined}
            >
                {team ? team.display_name : (
                    <FormattedMessage
                        id='post_card.channel_property.deleted_team'
                        defaultMessage='Deleted team ID: {teamId}'
                        values={{teamId: stored}}
                    />
                )}
            </Chip>
        );
    }

    case 'timestamp':
        return (
            <Chip
                size='small'
                compact={true}
                className='PostAttributeChip PostAttributeChip--capped'
                data-testid='timestamp-property'
            >
                <TimestampPropertyRenderer value={value}/>
            </Chip>
        );

    // A whole message preview can't sit in a chip. The chip names where the
    // message is; the hover card and the modal show the rest.
    case 'post': {
        const channel = (metadata as PostPreviewFieldMetadata | undefined)?.channel;

        return (
            <Chip
                size='small'
                compact={true}
                className='PostAttributeChip PostAttributeChip--capped'
                data-testid='post-preview-property'
            >
                {channel ? (
                    <FormattedMessage
                        id='post_attributes.chip.post_in_channel'
                        defaultMessage='Message in ~{channel}'
                        description='Text of an attribute chip under a post whose value is a link to another message. {channel} is the name of the channel that message is in.'
                        values={{channel: channel.display_name}}
                    />
                ) : (
                    <FormattedMessage
                        id='post_attributes.chip.post'
                        defaultMessage='Message'
                        description='Text of an attribute chip under a post whose value is a link to another message, when that message is not loaded. Noun.'
                    />
                )}
            </Chip>
        );
    }

    default:
        return (
            <Chip
                size='small'
                compact={true}
                className='PostAttributeChip PostAttributeChip--capped'
                data-testid='text-property'
                title={stored}
            >
                {stored}
            </Chip>
        );
    }
}

/**
 * Display names of the users, in order, with the profiles that are not loaded
 * yet requested. An id with no profile reads as the "Someone" fallback, as
 * `UserProfileComponent` does.
 */
function useUserNames(userIds: string[]) {
    const dispatch = useDispatch();
    const getDisplayName = useMemo(() => makeGetDisplayName(), []);

    const names = useSelector((state: GlobalState) => userIds.map((id) => getDisplayName(state, id, true)), shallowEqual);
    const missing = useSelector((state: GlobalState) => userIds.filter((id) => !getUser(state, id)), shallowEqual);

    useEffect(() => {
        if (missing.length > 0) {
            dispatch(getMissingProfilesByIds(missing));
        }
    }, [dispatch, missing]);

    return names;
}

/**
 * Several people as one chip: the first two people's avatars, then
 * "{first name} + {n} more". The first name is plain text, not the profile
 * popover's button: a popover on it would suggest the chip is about that one
 * person, and the hover card lists everyone. `count` is the stored ids minus
 * one, so an id whose profile has not arrived keeps its place.
 */
function MultiUserChip({userIds}: {userIds: string[]}) {
    const {formatList} = useIntl();
    const names = useUserNames(userIds);
    const avatarUsers = useSelector((state: GlobalState) => userIds.slice(0, 2).map((id) => getUser(state, id)), shallowEqual);

    return (
        <Chip
            size='small'
            compact={true}
            className='PostAttributeChip PostAttributeChip--capped PostAttributeChip--users'
            data-testid='multiuser-property'
            leadingIcon={
                <span
                    className='PostAttributeChip__avatars'
                    aria-hidden={true}
                >
                    {avatarUsers.map((user, index) => (
                        <Avatar
                            key={`${index}:${user?.id ?? ''}`}
                            size='xxs'
                            alt=''
                            url={user ? imageURLForUser(user.id, user.last_picture_update) : undefined}
                        />
                    ))}
                </span>
            }
            title={formatList(names, {type: 'conjunction'})}
        >
            <span className='PostAttributeChip__usersLabel'>
                <FormattedMessage
                    id='post_attributes.chip.users_more'
                    defaultMessage='{name} <more>{count, plural, one {+ # more} other {+ # more}}</more>'
                    description='Text of an attribute chip, under a post or in the composer, for an attribute that names several people. {name} is the first person, which is cut short when it is long; <more> wraps the part that says how many others there are, which is always shown in full; {count} is how many others there are, and selects the plural form.'
                    values={{
                        name: <span className='PostAttributeChip__userName'>{names[0]}</span>,
                        more: (chunks) => <span className='PostAttributeChip__usersMore'>{chunks}</span>,
                        count: userIds.length - 1,
                    }}
                />
            </span>
        </Chip>
    );
}
