// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch} from 'react-redux';

import {CloseIcon} from '@mattermost/compass-icons/components';
import type {UserProfile} from '@mattermost/types/users';

import {searchProfiles} from 'mattermost-redux/actions/users';
import type {ActionResult} from 'mattermost-redux/types/actions';
import {displayUsername} from 'mattermost-redux/utils/user_utils';

import './recipients_picker.scss';

// A group message has at most 8 members, so up to 7 others.
export const MAX_RECIPIENTS = 7;

const SEARCH_DEBOUNCE_MS = 200;
const SEARCH_LIMIT = 8;

type Props = {
    selected: UserProfile[];
    onChange: (users: UserProfile[]) => void;
};

/**
 * Picks the other participants of the conversation a direct and group message
 * policy is simulated in: the users its rules see as context.other_user. One
 * recipient simulates a direct message, several a group message, where every
 * one of them must pass.
 */
export default function RecipientsPicker({selected, onChange}: Props) {
    const dispatch = useDispatch();
    const {formatMessage} = useIntl();
    const [term, setTerm] = useState('');
    const [results, setResults] = useState<UserProfile[]>([]);

    const full = selected.length >= MAX_RECIPIENTS;

    useEffect(() => {
        if (!term.trim() || full) {
            setResults([]);
            return undefined;
        }
        let cancelled = false;
        const handle = window.setTimeout(async () => {
            const action = await dispatch(searchProfiles(term.trim(), {limit: SEARCH_LIMIT}));
            if (!cancelled) {
                setResults((action as ActionResult<UserProfile[]>).data ?? []);
            }
        }, SEARCH_DEBOUNCE_MS);
        return () => {
            cancelled = true;
            window.clearTimeout(handle);
        };
    }, [term, full, dispatch]);

    const add = (user: UserProfile) => {
        onChange([...selected, user]);
        setTerm('');
        setResults([]);
    };

    const remove = (userId: string) => onChange(selected.filter((u) => u.id !== userId));

    const selectedIds = new Set(selected.map((u) => u.id));
    const options = results.filter((u) => !selectedIds.has(u.id));

    return (
        <div
            className='RecipientsPicker'
            data-testid='simulate-access-recipients'
        >
            <div className='RecipientsPicker__label'>
                <FormattedMessage
                    id='admin.access_control.simulate_access.recipients.label'
                    defaultMessage='Recipients'
                />
                <span className='RecipientsPicker__hint'>
                    <FormattedMessage
                        id='admin.access_control.simulate_access.recipients.hint'
                        defaultMessage='The other people in the conversation. Add one for a direct message, or up to {max} for a group message.'
                        values={{max: MAX_RECIPIENTS}}
                    />
                </span>
            </div>
            <div className='RecipientsPicker__field'>
                {selected.map((user) => (
                    <span
                        key={user.id}
                        className='RecipientsPicker__chip'
                    >
                        {displayUsername(user, 'username')}
                        <button
                            type='button'
                            className='RecipientsPicker__remove'
                            onClick={() => remove(user.id)}
                            aria-label={formatMessage({
                                id: 'admin.access_control.simulate_access.recipients.remove',
                                defaultMessage: 'Remove {name}',
                            }, {name: user.username})}
                        >
                            <CloseIcon size={12}/>
                        </button>
                    </span>
                ))}
                {!full && (
                    <input
                        type='text'
                        className='RecipientsPicker__input'
                        value={term}
                        onChange={(e) => setTerm(e.target.value)}
                        placeholder={formatMessage({
                            id: 'admin.access_control.simulate_access.recipients.placeholder',
                            defaultMessage: 'Search for recipients',
                        })}
                        aria-label={formatMessage({
                            id: 'admin.access_control.simulate_access.recipients.aria',
                            defaultMessage: 'Search for recipients to simulate with',
                        })}
                        data-testid='simulate-access-recipients-search'
                    />
                )}
            </div>
            {options.length > 0 && (
                <ul
                    className='RecipientsPicker__results'
                    role='listbox'
                    aria-label={formatMessage({
                        id: 'admin.access_control.simulate_access.recipients.results',
                        defaultMessage: 'Matching users',
                    })}
                >
                    {options.map((user) => (
                        <li
                            key={user.id}
                            role='option'
                            aria-selected={false}
                        >
                            <button
                                type='button'
                                className='RecipientsPicker__option'
                                onClick={() => add(user)}
                            >
                                {displayUsername(user, 'full_name')}
                                <span className='RecipientsPicker__username'>{`@${user.username}`}</span>
                            </button>
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
