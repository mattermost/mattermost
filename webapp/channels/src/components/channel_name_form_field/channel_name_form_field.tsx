// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState, type JSX} from 'react';
import type {IntlShape} from 'react-intl';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Team} from '@mattermost/types/teams';

import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';

import {isAnonymousURLEnabled} from 'selectors/config';

import type {CustomMessageInputType} from 'components/widgets/inputs/input/input';
import Input from 'components/widgets/inputs/input/input';
import URLInput from 'components/widgets/inputs/url_input/url_input';

import Constants from 'utils/constants';
import {cleanUpUrlable, getSiteURL, validateChannelUrl} from 'utils/url';
import {generateSlug} from 'utils/utils';

export type Props = {
    value: string;
    name: string;
    placeholder: string;

    /** Defaults to "Channel name". */
    label?: string;
    onDisplayNameChange: (name: string) => void;
    onURLChange: (url: string) => void;
    currentUrl?: string;
    autoFocus?: boolean;
    onErrorStateChange?: (isError: boolean, errorMessage?: string) => void;
    team?: Team;
    urlError?: string;
    readOnly?: boolean;
    isEditingExistingChannel?: boolean;

    // Words the labels, errors and URL as a space, which lives at /{team}/spaces/{name}.
    isSpace?: boolean;

    // The server rejects URL changes on the default channel, so it is shown read-only.
    isDefaultChannel?: boolean;
};

import './channel_name_form_field.scss';

function validateDisplayName(intl: IntlShape, displayNameParam: string, isSpace?: boolean) {
    const errors: string[] = [];

    const displayName = displayNameParam.trim();

    if (displayName.length < Constants.MIN_CHANNELNAME_LENGTH) {
        errors.push(isSpace ? intl.formatMessage({id: 'space_modal.name.longer', defaultMessage: 'Space names must have at least 1 character.'}) : intl.formatMessage({id: 'channel_modal.name.longer', defaultMessage: 'Channel names must have at least 1 character.'}));
    }

    if (displayName.length > Constants.MAX_CHANNELNAME_LENGTH) {
        errors.push(isSpace ? intl.formatMessage({id: 'space_modal.name.shorter', defaultMessage: 'Space names must have maximum 64 characters.'}) : intl.formatMessage({id: 'channel_modal.name.shorter', defaultMessage: 'Channel names must have maximum 64 characters.'}));
    }

    return errors;
}

// Component for input fields for editing channel display name
// along with stuff to edit its URL.
const ChannelNameFormField = (props: Props): JSX.Element => {
    const intl = useIntl();
    const {formatMessage} = intl;
    const useAnonymousURLs = useSelector(isAnonymousURLEnabled);

    // Track if the field has been interacted with
    const [hasInteracted, setHasInteracted] = useState(false);
    const [displayNameError, setDisplayNameError] = useState<string>('');
    const urlModified = useRef<boolean>(false);
    const [url, setURL] = useState<string>(props.currentUrl || '');
    const [urlError, setURLError] = useState<string>('');
    const [inputCustomMessage, setInputCustomMessage] = useState<CustomMessageInputType | null>(null);

    const currentTeamName = useSelector(getCurrentTeam)?.name;
    const teamName = props.team ? props.team.name : currentTeamName;

    const handleOnDisplayNameChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        e.preventDefault();
        const {target: {value: updatedDisplayName}} = e;

        // Mark as interacted when user types
        if (!hasInteracted && updatedDisplayName.trim() !== '') {
            setHasInteracted(true);
        }

        // Only validate if the user has interacted with the field
        if (hasInteracted) {
            const displayNameErrors = validateDisplayName(intl, updatedDisplayName, props.isSpace);

            if (displayNameErrors.length) {
                setDisplayNameError(displayNameErrors[displayNameErrors.length - 1]);
                setInputCustomMessage({
                    type: 'error',
                    value: displayNameErrors[displayNameErrors.length - 1],
                });
            } else {
                setDisplayNameError('');
                setInputCustomMessage(null);
            }
        }

        props.onDisplayNameChange(updatedDisplayName);

        if (!urlModified.current && !props.isEditingExistingChannel) {
            // Only auto-generate URL for new channels, not when editing existing ones
            const cleanURL = cleanUpUrlable(updatedDisplayName);
            setURL(cleanURL);
            setURLError('');
            props.onURLChange(cleanURL);
        }
    }, [props.onDisplayNameChange, props.onURLChange, props.isSpace, hasInteracted, intl]);

    const handleOnDisplayNameBlur = useCallback(() => {
        // Always mark as interacted on blur
        setHasInteracted(true);

        // Validate on blur - always show errors on blur regardless of interaction state
        const displayNameErrors = validateDisplayName(intl, props.value, props.isSpace);
        setDisplayNameError(displayNameErrors.length ? displayNameErrors[displayNameErrors.length - 1] : '');

        if (displayNameErrors.length) {
            setInputCustomMessage({
                type: 'error',
                value: displayNameErrors[displayNameErrors.length - 1],
            });
        } else {
            setInputCustomMessage(null);
        }

        // Handle URL generation if needed
        if (props.value && !url) {
            const url = generateSlug();
            setURL(url);
            props.onURLChange(url);
        }
    }, [props.onURLChange, props.value, props.isSpace, url, intl]);

    const handleOnURLChange = useCallback((e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) => {
        e.preventDefault();
        const {target: {value: url}} = e;

        const cleanURL = url.toLowerCase().replace(/\s/g, '-');
        const urlErrors = validateChannelUrl(cleanURL, intl) as string[];

        setURLError(urlErrors.length ? urlErrors[urlErrors.length - 1] : '');
        setURL(cleanURL);
        urlModified.current = true;
        props.onURLChange(cleanURL);
    }, [props.onURLChange]);

    // Add a URL blur handler to validate the URL when the user moves away from the field
    const handleOnURLBlur = useCallback(() => {
        // Only validate if the URL has been modified
        if (urlModified.current) {
            const urlErrors = validateChannelUrl(url, intl);
            let lastError = '';
            if (urlErrors.length && typeof urlErrors[urlErrors.length - 1] === 'string') {
                // Safe to assert as string because we're always providing intl to validateChannelUrl and have extra type safe check
                lastError = urlErrors[urlErrors.length - 1] as string;
            }
            setURLError(lastError);
        }
    }, [url, intl]);

    useEffect(() => {
        // Only report URL errors if the URL has been explicitly modified and validated
        // This prevents showing errors during typing
        if (props.onErrorStateChange) {
            if (displayNameError) {
                props.onErrorStateChange(true, displayNameError);
            } else if (urlModified.current && urlError) {
                props.onErrorStateChange(true, urlError);
            } else {
                props.onErrorStateChange(false, '');
            }
        }
    }, [displayNameError, urlError]);

    // Effect to set URL from props if it's modified (used in modals for reset button event which sets the value outside the onChange event)
    useEffect(() => {
        if (props.currentUrl) {
            setURL(props.currentUrl);
        }
    }, [props.currentUrl]);

    const showURLEditor = props.isEditingExistingChannel || !useAnonymousURLs;

    return (
        <>
            <Input
                type='text'
                autoComplete='off'
                autoFocus={props.autoFocus !== false}
                required={true}
                name={props.name}
                containerClassName={`${props.name}-container`}
                inputClassName={`${props.name}-input channel-name-input-field`}
                label={props.label ?? (props.isSpace ? formatMessage({id: 'space_modal.name.label', defaultMessage: 'Space name'}) : formatMessage({id: 'channel_modal.name.label', defaultMessage: 'Channel name'}))}
                placeholder={props.placeholder}
                limit={Constants.MAX_CHANNELNAME_LENGTH}

                // Only pass minLength after the user has interacted with the field
                minLength={hasInteracted ? Constants.MIN_CHANNELNAME_LENGTH : undefined}
                value={props.value}
                customMessage={inputCustomMessage}
                onChange={handleOnDisplayNameChange}
                onBlur={handleOnDisplayNameBlur}
                disabled={props.readOnly}
            />
            {
                showURLEditor &&
                <URLInput
                    className='new-channel-modal__url'
                    base={getSiteURL()}
                    path={`${teamName}/${props.isSpace ? 'spaces' : 'channels'}`}
                    pathInfo={url}
                    limit={Constants.MAX_CHANNELNAME_LENGTH}
                    shortenLength={Constants.DEFAULT_CHANNELURL_SHORTEN_LENGTH}
                    error={urlError || props.urlError}
                    readOnly={props.readOnly || props.isDefaultChannel}
                    helpText={props.isDefaultChannel ? formatMessage({
                        id: 'channel_name_form_field.default_channel_url',
                        defaultMessage: 'The URL of the default channel cannot be changed.',
                    }) : undefined}
                    onChange={handleOnURLChange}
                    onBlur={handleOnURLBlur}
                />
            }
        </>
    );
};

export default ChannelNameFormField;
