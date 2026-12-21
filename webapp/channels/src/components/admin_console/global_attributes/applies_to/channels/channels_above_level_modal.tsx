// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';

import {GlobeIcon, LockOutlineIcon, OpenInNewIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {GenericModal} from '@mattermost/components';
import type {PropertyBoundsBreaches} from '@mattermost/types/properties';

import ExternalLink from 'components/external_link';
import LoadingScreen from 'components/loading_screen';

import {getSiteURL} from 'utils/url';

import type {ChannelsAboveLevel, ChannelsAboveLevelKind} from './channels_above_level';

import {fetchBoundsBreaches} from '../../utils';
import {changeChoiceLabel} from '../value_rules_fields';

// Same look as the Required toggle's channel list, so it reuses that list's styles.
import './channels_without_value_modal.scss';

const PER_PAGE = 20;

type Props = {
    breaches: ChannelsAboveLevel;
    kind: ChannelsAboveLevelKind;
    onExited: () => void;
};

// The channels a refused save would leave above its level. Read-only: lowering
// a channel's level is a deliberate change made on that channel, one at a time.
export default function ChannelsAboveLevelModal({breaches, kind, onExited}: Props) {
    const {formatMessage} = useIntl();
    const {request, level, optionNames, lockedBy} = breaches;

    const [result, setResult] = useState<PropertyBoundsBreaches | null>(null);
    const [loading, setLoading] = useState(true);
    const [failed, setFailed] = useState(false);
    const [page, setPage] = useState(0);

    // Drops a response that a newer page request has overtaken.
    const seqRef = useRef(0);

    const load = useCallback((targetPage: number) => {
        const mySeq = ++seqRef.current;
        setLoading(true);
        setFailed(false);

        fetchBoundsBreaches(request, targetPage, PER_PAGE).then((data) => {
            if (seqRef.current !== mySeq) {
                return;
            }
            setResult(data);
            setLoading(false);
        }).catch(() => {
            if (seqRef.current !== mySeq) {
                return;
            }
            setFailed(true);
            setLoading(false);
        });
    }, [request]);

    useEffect(() => {
        load(0);
    }, [load]);

    // The server leaves a type out of the counts when it has no breaches, so
    // after a read an absent count is zero, not the notice's stale one.
    const channelCount = result ? (result.target_type_counts?.channel ?? 0) : breaches.channels;
    const postCount = result ? (result.target_type_counts?.post ?? 0) : breaches.posts;
    const otherCount = result ? Math.max(0, result.total_count - channelCount - postCount) : breaches.others;
    const rows = result?.breaches ?? [];

    // Rows the caller can't read are dropped after paging, so a page can come
    // back short while later pages still hold rows: page by the count.
    const hasNextPage = (page + 1) * PER_PAGE < channelCount;
    const hidden = Math.max(0, Math.min(PER_PAGE, channelCount - (page * PER_PAGE)) - rows.length);

    const goTo = (next: number) => {
        setPage(next);
        load(next);
    };

    let intro;
    if (lockedBy) {
        intro = (
            <FormattedMessage
                {...(kind === 'limit' ? messages.introLockedLimit : messages.introLockedServerLevel)}
                values={{level, rule: formatMessage(changeChoiceLabel(lockedBy, 'channel'))}}
            />
        );
    } else {
        intro = (
            <FormattedMessage
                {...messages.intro}
                values={{level}}
            />
        );
    }

    const headerNode = (
        <>
            <FormattedMessage
                {...messages.title}
                values={{level}}
            />
            <span
                className='ChannelsWithoutValueModal__header-divider'
                aria-hidden='true'
            />
            <span className='ChannelsWithoutValueModal__header-count'>
                <FormattedMessage
                    {...messages.subtitle}
                    values={{count: channelCount}}
                />
            </span>
        </>
    );

    return (
        <GenericModal
            id='channelsAboveLevelModal'
            className='ChannelsWithoutValueModal a11y__modal'
            dataTestId='channelsAboveLevelModal'
            compassDesign={true}
            show={true}
            onHide={onExited}
            onExited={onExited}
            modalHeaderText={headerNode}
            showCloseButton={true}
            bodyPadding={true}
            bodyDivider={true}
            footerDivider={true}
            footerContent={(
                <div className='ChannelsWithoutValueModal__footer'>
                    <div className='ChannelsWithoutValueModal__pagination'>
                        <Button
                            emphasis='tertiary'
                            disabled={page === 0 || loading}
                            onClick={() => goTo(page - 1)}
                        >
                            <FormattedMessage {...messages.previous}/>
                        </Button>
                        <Button
                            emphasis='tertiary'
                            disabled={loading || !hasNextPage}
                            onClick={() => goTo(page + 1)}
                        >
                            <FormattedMessage {...messages.next}/>
                        </Button>
                    </div>
                    <Button
                        onClick={onExited}
                        data-testid='channelsAboveLevelModalClose'
                    >
                        <FormattedMessage {...messages.close}/>
                    </Button>
                </div>
            )}
        >
            {channelCount > 0 && <p>{intro}</p>}
            {postCount > 0 && (
                <p data-testid='channelsAboveLevelPosts'>
                    <FormattedMessage
                        {...(channelCount > 0 ? messages.posts : messages.postsOnly)}
                        values={{count: postCount, level}}
                    />
                </p>
            )}
            {loading && !result && <LoadingScreen/>}
            {failed && (
                <div className='ChannelsWithoutValueModal__error'>
                    <FormattedMessage {...messages.error}/>
                    <button
                        type='button'
                        onClick={() => load(page)}
                    >
                        <FormattedMessage {...messages.retry}/>
                    </button>
                </div>
            )}
            {!loading && !failed && channelCount === 0 && postCount === 0 && otherCount === 0 && (
                <div className='ChannelsWithoutValueModal__empty'>
                    <FormattedMessage
                        {...messages.empty}
                        values={{level}}
                    />
                </div>
            )}
            {!loading && !failed && channelCount === 0 && postCount === 0 && otherCount > 0 && (
                <p data-testid='channelsAboveLevelOthersOnly'>
                    <FormattedMessage
                        {...messages.othersOnly}
                        values={{count: otherCount, level}}
                    />
                </p>
            )}
            {!failed && rows.length > 0 && (
                <table className='ChannelsWithoutValueModal__table'>
                    <thead>
                        <tr>
                            <th><FormattedMessage {...messages.columnChannel}/></th>
                            <th><FormattedMessage {...messages.columnTeam}/></th>
                            <th><FormattedMessage {...messages.columnValue}/></th>
                        </tr>
                    </thead>
                    <tbody>
                        {rows.map((row) => {
                            const target = result?.targets?.[row.target_id];
                            let value: React.ReactNode = '';
                            if (typeof row.value === 'string') {
                                // A value on a deleted option is outside any limit, so it is listed too.
                                value = optionNames[row.value] ?? <em><FormattedMessage {...messages.deletedLevel}/></em>;
                            }
                            return (
                                <tr key={`${row.field_id}:${row.target_id}`}>
                                    <td>
                                        {target ? (
                                            <div className='ChannelsWithoutValueModal__channel-cell'>
                                                {target.type === 'P' ? <LockOutlineIcon size={16}/> : <GlobeIcon size={16}/>}
                                                <ExternalLink
                                                    href={`${getSiteURL()}/admin_console/user_management/channels/${row.target_id}`}
                                                    location='channels_above_level_modal'
                                                    aria-label={formatMessage(messages.openChannelAria, {channel: target.display_name})}
                                                >
                                                    <span title={target.display_name}>{target.display_name}</span>
                                                    <OpenInNewIcon size={14}/>
                                                </ExternalLink>
                                            </div>
                                        ) : (

                                            // Values outlive a permanently deleted channel, and still count.
                                            <em title={row.target_id}>
                                                <FormattedMessage {...messages.deletedChannel}/>
                                            </em>
                                        )}
                                    </td>
                                    <td>
                                        <span
                                            className='ChannelsWithoutValueModal__team-cell'
                                            title={target?.team_display_name}
                                        >
                                            {target?.team_display_name}
                                        </span>
                                    </td>
                                    <td>{value}</td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            )}
            {!loading && !failed && hidden > 0 && (
                <p data-testid='channelsAboveLevelHidden'>
                    <FormattedMessage
                        {...messages.hidden}
                        values={{count: hidden}}
                    />
                </p>
            )}
        </GenericModal>
    );
}

const messages = defineMessages({
    title: {id: 'admin.global_attributes.applies_to.channels.above_level_modal.title', defaultMessage: 'Channels above {level}'},
    subtitle: {id: 'admin.global_attributes.applies_to.channels.above_level_modal.subtitle', defaultMessage: '{count, plural, one {# channel} other {# channels}}'},
    intro: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.intro',
        defaultMessage: 'These channels are marked higher than {level}. Each one has to be lowered to {level} or below before you can save. Open a channel below to change it, or ask its channel admins to change it in the channel\'s Info panel.',
    },
    introLockedLimit: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.intro_locked_limit',
        defaultMessage: 'These channels are marked higher than {level}, and the attribute\'s Channels row is set to "{rule}", so they can\'t be lowered. To lower them, set Limit on that Channels row to "No limit" and Changing the value to "Can be changed at any time", then save. Lower each channel, then set the limit and "{rule}" again.',
    },
    introLockedServerLevel: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.intro_locked_server_level',
        defaultMessage: 'These channels are marked higher than {level}, and the attribute\'s Channels row is set to "{rule}", so they can\'t be lowered. To lower them, put the server level back to its saved value, set Changing the value on that Channels row to "Can be changed at any time", then save. Lower each channel, then set the server level and "{rule}" again.',
    },
    posts: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.posts',
        defaultMessage: '{count, plural, one {# post} other {# posts}} in channels with no value {count, plural, one {is} other {are}} above {level} too.',
    },
    postsOnly: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.posts_only',
        defaultMessage: '{count, plural, one {# post} other {# posts}} in channels with no value {count, plural, one {is} other {are}} above {level}.',
    },
    empty: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.empty',
        defaultMessage: 'No channels are above {level} any more. Save again.',
    },
    othersOnly: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.others_only',
        defaultMessage: 'No channels are above {level} any more, but {count, plural, one {# user is} other {# users are}} still above it.',
    },
    hidden: {
        id: 'admin.global_attributes.applies_to.channels.above_level_modal.hidden',
        defaultMessage: '{count, plural, one {# more channel} other {# more channels}} on this page you can\'t see.',
    },
    deletedChannel: {id: 'admin.global_attributes.applies_to.channels.above_level_modal.deleted_channel', defaultMessage: 'Deleted channel'},
    deletedLevel: {id: 'admin.global_attributes.applies_to.channels.above_level_modal.deleted_level', defaultMessage: 'Deleted level'},
    columnChannel: {id: 'admin.global_attributes.applies_to.channels.without_value.column.channel', defaultMessage: 'Channel'},
    columnTeam: {id: 'admin.global_attributes.applies_to.channels.without_value.column.team', defaultMessage: 'Team'},
    columnValue: {id: 'admin.global_attributes.applies_to.channels.above_level_modal.column.value', defaultMessage: 'Value'},
    openChannelAria: {id: 'admin.global_attributes.applies_to.channels.without_value.open_channel_aria', defaultMessage: 'Open {channel} in a new tab'},
    error: {id: 'admin.global_attributes.applies_to.channels.without_value.error', defaultMessage: 'The channel list couldn\'t be loaded.'},
    retry: {id: 'admin.global_attributes.applies_to.channels.without_value.retry', defaultMessage: 'Try again'},
    previous: {id: 'admin.global_attributes.applies_to.channels.without_value.previous', defaultMessage: 'Previous'},
    next: {id: 'admin.global_attributes.applies_to.channels.without_value.next', defaultMessage: 'Next'},
    close: {id: 'admin.global_attributes.applies_to.channels.without_value.close', defaultMessage: 'Close'},
});
