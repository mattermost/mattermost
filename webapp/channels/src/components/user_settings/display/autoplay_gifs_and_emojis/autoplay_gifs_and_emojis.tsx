// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {Radio} from '@mattermost/compass-ui/components/radio';
import type {PreferenceType} from '@mattermost/types/preferences';
import type {UserProfile} from '@mattermost/types/users';

import SettingItemMax from 'components/setting_item_max';

import {Preferences} from 'utils/constants';

export type Actions = {
    savePreferences: (userId: string, preferences: PreferenceType[]) => void;
};

export type OwnProps = {
    user: UserProfile;
    updateSection: (section: string) => void;
};

type Props = OwnProps & {
    autoplayGifsAndEmojis: string;
    actions: Actions;
};

const AutoplayGifsAndEmojis = ({user, autoplayGifsAndEmojis, updateSection, actions}: Props) => {
    const [value, setValue] = useState<string>(autoplayGifsAndEmojis);

    const handleChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
        setValue(e.currentTarget.value);
    }, []);

    const changePreference = useCallback(() => {
        if (value !== autoplayGifsAndEmojis) {
            actions.savePreferences(user.id, [{
                user_id: user.id,
                category: Preferences.CATEGORY_DISPLAY_SETTINGS,
                name: Preferences.AUTOPLAY_GIFS_AND_EMOJIS,
                value,
            }]);
        }

        updateSection('');
    }, [actions, autoplayGifsAndEmojis, updateSection, user.id, value]);

    const options = [
        {
            option: 'true',
            inputId: 'autoplayGifsAndEmojisOn',
            messageId: 'user.settings.advance.on',
            defaultMessage: 'On',
        },
        {
            option: 'false',
            inputId: 'autoplayGifsAndEmojisOff',
            messageId: 'user.settings.advance.off',
            defaultMessage: 'Off',
        },
    ];

    const input = (
        <fieldset key='autoplayGifsAndEmojisSetting'>
            <legend className='form-legend hidden-label'>
                <FormattedMessage
                    id='user.settings.display.autoplayGifsAndEmojisTitle'
                    defaultMessage='Autoplay GIFs and animated emojis'
                    description='Title of the setting in Settings > Display that turns automatic playing of GIFs and animated custom emojis on or off.'
                />
            </legend>
            <div className='settings-radio-group'>
                {options.map(({option, inputId, messageId, defaultMessage}) => (
                    <Radio
                        key={option}
                        id={inputId}
                        name='autoplayGifsAndEmojis'
                        value={option}
                        checked={value === option}
                        onChange={handleChange}
                    >
                        <FormattedMessage
                            id={messageId}
                            defaultMessage={defaultMessage}
                        />
                    </Radio>
                ))}
            </div>
            <div className='mt-5'>
                <FormattedMessage
                    id='user.settings.display.autoplayGifsAndEmojisDesc'
                    defaultMessage='When enabled, GIFs and animated emojis play automatically. When disabled, they show as still images, and you can select the play button on a GIF to play it.'
                    description='Help text for the setting in Settings > Display that turns automatic playing of GIFs and animated custom emojis on or off.'
                />
            </div>
        </fieldset>
    );

    return (
        <SettingItemMax
            title={
                <FormattedMessage
                    id='user.settings.display.autoplayGifsAndEmojisTitle'
                    defaultMessage='Autoplay GIFs and animated emojis'
                    description='Title of the setting in Settings > Display that turns automatic playing of GIFs and animated custom emojis on or off.'
                />
            }
            inputs={[input]}
            submit={changePreference}
            updateSection={updateSection}
            disableEnterSubmit={true}
        />
    );
};

export default AutoplayGifsAndEmojis;
