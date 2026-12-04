// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useRef, useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {Scrollbar} from '@mattermost/compass-ui/components/scrollbar';
import {SearchInput} from '@mattermost/compass-ui/components/search-input';
import {GenericModal} from '@mattermost/components';

import {addSpaceChildren} from 'mattermost-redux/actions/spaces';
import {getChannel} from 'mattermost-redux/selectors/entities/channels';
import {getSpaceSummary} from 'mattermost-redux/selectors/entities/spaces';

import {openModal} from 'actions/views/modals';
import {getAddToSpaceCreateActionPluginComponents} from 'selectors/plugins';

import * as Menu from 'components/menu';
import NewChannelModal from 'components/new_channel_modal/new_channel_modal';

import {ModalIdentifiers} from 'utils/constants';

import type {GlobalState} from 'types/store';

import CandidateRow from './candidate_row';
import {useSpaceCandidates} from './use_space_candidates';
import {getChildErrorMessage} from './utils';

import './add_to_space_modal.scss';

const messages = defineMessages({
    title: {
        id: 'add_to_space_modal.title',
        defaultMessage: 'Add to {spaceName}',
    },
    titleWithoutName: {
        id: 'add_to_space_modal.title_without_name',
        defaultMessage: 'Add to space',
    },
    searchLabel: {
        id: 'add_to_space_modal.search.label',
        defaultMessage: 'Find channels, boards and runs',
    },
    createNew: {
        id: 'add_to_space_modal.create_new',
        defaultMessage: 'Create new',
    },
    newChannel: {
        id: 'add_to_space_modal.create_new.channel',
        defaultMessage: 'New channel',
    },
    listLabel: {
        id: 'add_to_space_modal.list.label',
        defaultMessage: 'Items to add',
    },
    cancel: {
        id: 'add_to_space_modal.cancel',
        defaultMessage: 'Cancel',
    },
    add: {
        id: 'add_to_space_modal.add',
        defaultMessage: 'Add',
    },
    addCount: {
        id: 'add_to_space_modal.add_count',
        defaultMessage: 'Add {count}',
    },
    requestError: {
        id: 'add_to_space_modal.error.request',
        defaultMessage: "Couldn't add to this space. Try again.",
    },
    partialError: {
        id: 'add_to_space_modal.error.partial',
        defaultMessage: "{count, plural, one {# item couldn't be added} other {# items couldn't be added}}",
    },
    resultCount: {
        id: 'add_to_space_modal.result_count',
        defaultMessage: '{count, plural, =0 {No results} one {# result} other {# results}}',
    },
});

function CreateNewTrigger({children, ...props}: Menu.MenuButtonComponentProps) {
    return (
        <Button
            {...props}
            emphasis='tertiary'
            size='small'
            leadingIcon={<Icon glyph={<PlusIcon/>}/>}
        >
            {children}
        </Button>
    );
}

type Props = {
    spaceId: string;
    onExited: () => void;
};

export default function AddToSpaceModal({spaceId, onExited}: Props) {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const bodyRef = useRef<HTMLDivElement>(null);

    const spaceName = useSelector((state: GlobalState) => getChannel(state, spaceId)?.display_name || getSpaceSummary(state, spaceId)?.display_name || '');

    const teamId = useSelector((state: GlobalState) => getChannel(state, spaceId)?.team_id || getSpaceSummary(state, spaceId)?.team_id || '');
    const createActions = useSelector(getAddToSpaceCreateActionPluginComponents);

    const [show, setShow] = useState(true);
    const [searchTerm, setSearchTerm] = useState('');
    const [selected, setSelected] = useState<Set<string>>(() => new Set());
    const [rowErrors, setRowErrors] = useState<Record<string, string>>({});
    const [errorText, setErrorText] = useState('');
    const [isSubmitting, setIsSubmitting] = useState(false);

    const {candidates, memberCounts, isSearching} = useSpaceCandidates(spaceId, searchTerm);

    const selectedIds = useMemo(() => {
        const disabledIds = new Set(candidates.filter((candidate) => candidate.disabledReason).map((candidate) => candidate.channel.id));
        return [...selected].filter((id) => !disabledIds.has(id));
    }, [candidates, selected]);

    const handleHide = useCallback(() => {
        setShow(false);
    }, []);

    const handleToggle = useCallback((channelId: string, checked: boolean) => {
        setSelected((previous) => {
            const next = new Set(previous);
            if (checked) {
                next.add(channelId);
            } else {
                next.delete(channelId);
            }
            return next;
        });
        setRowErrors((previous) => {
            if (!previous[channelId]) {
                return previous;
            }
            const next = {...previous};
            delete next[channelId];
            return next;
        });
        setErrorText('');
    }, []);

    const handleSearchChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setSearchTerm(e.target.value);
    }, []);

    const handleSearchClear = useCallback(() => {
        setSearchTerm('');
    }, []);

    const handleNewChannel = useCallback(() => {
        dispatch(openModal({
            modalId: ModalIdentifiers.NEW_CHANNEL_MODAL,
            dialogType: NewChannelModal,
            dialogProps: {spaceId},
        }));
    }, [dispatch, spaceId]);

    const handleAdd = useCallback(async () => {
        if (selectedIds.length === 0 || isSubmitting) {
            return;
        }

        setIsSubmitting(true);
        setErrorText('');
        const {data: results} = await dispatch(addSpaceChildren(spaceId, selectedIds));
        setIsSubmitting(false);

        if (!results) {
            setErrorText(formatMessage(messages.requestError));
            return;
        }

        const resultsById = new Map(results.map((result) => [result.channel_id, result]));
        const errors: Record<string, string> = {};
        const failedIds: string[] = [];
        for (const id of selectedIds) {
            const result = resultsById.get(id);

            // A channel the response doesn't mention was not added either.
            if (!result || result.error) {
                failedIds.push(id);
                errors[id] = formatMessage(getChildErrorMessage(result?.error ?? ''));
            }
        }

        if (failedIds.length === 0) {
            handleHide();
            return;
        }

        setSelected(new Set(failedIds));
        setRowErrors(errors);
        setErrorText(formatMessage(messages.partialError, {count: failedIds.length}));
    }, [dispatch, formatMessage, handleHide, isSubmitting, selectedIds, spaceId]);

    const getMenuContainer = useCallback(() => bodyRef.current?.closest('.GenericModal__wrapper') ?? document.body, []);

    const title = spaceName ? formatMessage(messages.title, {spaceName}) : formatMessage(messages.titleWithoutName);
    const addLabel = selectedIds.length > 0 ? formatMessage(messages.addCount, {count: selectedIds.length}) : formatMessage(messages.add);

    return (
        <GenericModal
            id='add-to-space-modal'
            className='AddToSpaceModal'
            show={show}
            compassDesign={true}
            modalHeaderText={title}
            confirmButtonText={addLabel}
            cancelButtonText={formatMessage(messages.cancel)}
            isConfirmDisabled={selectedIds.length === 0 || isSubmitting}
            isConfirmLoading={isSubmitting}
            autoCloseOnConfirmButton={false}
            handleConfirm={handleAdd}
            handleCancel={handleHide}
            onExited={onExited}
            onHide={handleHide}
            errorText={errorText ? <span role='alert'>{errorText}</span> : undefined}
        >
            <div
                className='AddToSpaceModal__body'
                ref={bodyRef}
            >
                <p className='AddToSpaceModal__intro'>
                    <FormattedMessage
                        id='add_to_space_modal.intro'
                        defaultMessage="Adding something doesn't change who can open it. People in this space who can't open an item won't see it here."
                    />
                </p>
                <SearchInput
                    size='medium'
                    label={formatMessage(messages.searchLabel)}
                    value={searchTerm}
                    onChange={handleSearchChange}
                    onClear={handleSearchClear}
                    autoComplete='off'
                />
                <div className='AddToSpaceModal__listSection'>
                    <div className='AddToSpaceModal__toolbar'>
                        <Menu.Container
                            menuButton={{
                                id: 'add-to-space-create-new',
                                as: CreateNewTrigger,
                                children: formatMessage(messages.createNew),
                            }}
                            menu={{
                                id: 'add-to-space-create-new-menu',
                                'aria-label': formatMessage(messages.createNew),
                                container: getMenuContainer,
                                compass: true,
                            }}
                        >
                            <Menu.Item
                                id='add-to-space-new-channel'
                                labels={<span>{formatMessage(messages.newChannel)}</span>}
                                onClick={handleNewChannel}
                            />
                            {createActions.map((item) => (
                                <Menu.Item
                                    id={`${item.id}_addtospacecreateaction`}
                                    key={`${item.id}_addtospacecreateaction`}
                                    onClick={() => item.action(spaceId, teamId)}
                                    leadingElement={item.icon}
                                    labels={<span>{item.text}</span>}
                                />
                            ))}
                        </Menu.Container>
                    </div>
                    <span
                        className='sr-only'
                        role='status'
                    >
                        {isSearching ? '' : formatMessage(messages.resultCount, {count: candidates.length})}
                    </span>
                    <Scrollbar
                        className='AddToSpaceModal__scroll'
                        size='wide'
                        alwaysVisible={true}
                    >
                        {candidates.length === 0 ? (
                            <p className='AddToSpaceModal__empty'>
                                {isSearching ? null : (
                                    <FormattedMessage
                                        id='add_to_space_modal.empty'
                                        defaultMessage='No channels, boards or runs found'
                                    />
                                )}
                            </p>
                        ) : (
                            <ul
                                className='AddToSpaceModal__list'
                                aria-label={formatMessage(messages.listLabel)}
                            >
                                {candidates.map(({channel, disabledReason}) => (
                                    <CandidateRow
                                        key={channel.id}
                                        channel={channel}
                                        disabledReason={disabledReason}
                                        memberCount={memberCounts[channel.id]}
                                        selected={selected.has(channel.id) && !disabledReason}
                                        error={rowErrors[channel.id]}
                                        isSubmitting={isSubmitting}
                                        onToggle={handleToggle}
                                    />
                                ))}
                            </ul>
                        )}
                    </Scrollbar>
                </div>
            </div>
        </GenericModal>
    );
}
