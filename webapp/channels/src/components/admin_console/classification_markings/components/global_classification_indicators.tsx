// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';

import BooleanSetting from 'components/admin_console/boolean_setting';
import Setting from 'components/admin_console/setting';
import DropdownInput from 'components/dropdown_input';
import type {ValueType} from 'components/dropdown_input';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import {
    ColorSwatch,
    GlobalBannerSectionSetting,
    LevelOptionLabel,
    PresetDropdownWrapper,
} from '../classification_markings_styled';
import type {GlobalBannerConfig} from '../utils';
import {classificationPresetDropdownStyles} from '../utils/preset_dropdown_styles';
import type {ClassificationLevel} from '../utils/presets';

const msg = defineMessages({
    sectionTitle: {id: 'admin.classification_markings.global_banner.section_title', defaultMessage: 'Global Classification Indicators'},
    sectionDescription: {id: 'admin.classification_markings.global_banner.section_description', defaultMessage: 'Set the server classification level and configure the global classification banner.'},
    enableTitle: {id: 'admin.classification_markings.global_banner.enable.title', defaultMessage: 'Global Classification Banner'},
    enableDescription: {id: 'admin.classification_markings.global_banner.enable.description', defaultMessage: 'Displays the server classification level in a banner on every page.'},
    placementTitle: {id: 'admin.classification_markings.global_banner.placement.title', defaultMessage: 'Banner visibility'},
    placementTop: {id: 'admin.classification_markings.global_banner.placement.top', defaultMessage: 'Top only'},
    placementTopAndBottom: {id: 'admin.classification_markings.global_banner.placement.top_and_bottom', defaultMessage: 'Top and bottom'},
    levelTitle: {id: 'admin.classification_markings.global_banner.level.title', defaultMessage: 'Server classification level'},
    levelDescription: {id: 'admin.classification_markings.global_banner.level.description', defaultMessage: 'The classification of this server. When Channels has a limit set, channels can\'t be marked above this level. The global banner, when on, shows this level\'s name and color.'},
    levelDescriptionCapped: {
        id: 'admin.classification_markings.global_banner.level.description_capped',
        defaultMessage: 'The classification of this server. Channels can\'t be marked above this level. The global banner, when on, shows this level\'s name and color.',
    },
    levelDescriptionUncapped: {
        id: 'admin.classification_markings.global_banner.level.description_uncapped',
        defaultMessage: 'The classification of this server. Channels can be marked above it: to stop that, set a Limit on Channels in the Classification attribute. The global banner, when on, shows this level\'s name and color.',
    },
    levelNone: {id: 'admin.classification_markings.global_banner.level.none', defaultMessage: 'None'},
    levelMissingError: {id: 'admin.classification_markings.global_banner.level.missing_error', defaultMessage: 'The previously selected level no longer exists. Select a level from the current classification levels.'},
});

type LevelDropdownOption = ValueType & {color: string};

type GlobalClassificationIndicatorsProps = {
    levels: ClassificationLevel[];
    globalBanner: GlobalBannerConfig;
    disabled?: boolean;
    onChange: (updates: Partial<GlobalBannerConfig>) => void;

    // Whether the Channels limit caps channels at this level. Undefined while
    // value rules are off, when the help text can't tell.
    channelsCapped?: boolean;

    // Shown under the level, such as the channels a refused level is below.
    levelNotice?: React.ReactNode;
};

export default function GlobalClassificationIndicators({levels, globalBanner, disabled, onChange, channelsCapped, levelNotice}: GlobalClassificationIndicatorsProps) {
    const {formatMessage} = useIntl();

    // "None" clears the level, offered only while the banner is off: a shown banner needs a level.
    const levelOptions = useMemo((): LevelDropdownOption[] => {
        const options = levels.
            filter((l) => l.name.trim() !== '').
            map((l) => ({value: l.id, label: l.name.trim(), color: l.color}));
        return globalBanner.enabled ? options : [{value: '', label: formatMessage(msg.levelNone), color: ''}, ...options];
    }, [levels, globalBanner.enabled, formatMessage]);

    const selectedLevelOption = useMemo(() => {
        return levelOptions.find((o) => o.value === globalBanner.level_id);
    }, [levelOptions, globalBanner.level_id]);

    // A level that is set but no longer in the levels list (e.g. deleted) gets a visible error,
    // banner on or off: the level still caps channels under a Channels limit.
    const levelMissing = Boolean(globalBanner.level_id && !selectedLevelOption);
    const levelError = levelMissing ? formatMessage(msg.levelMissingError) : undefined;

    const formatLevelOptionLabel = useCallback((option: ValueType) => {
        const levelOption = option as LevelDropdownOption;
        return (
            <LevelOptionLabel>
                {levelOption.color && <ColorSwatch style={{backgroundColor: levelOption.color}}/>}
                <span>{levelOption.label}</span>
            </LevelOptionLabel>
        );
    }, []);

    const handleLevelChange = useCallback((selected: ValueType | null) => {
        const levelOption = selected as LevelDropdownOption | null;
        onChange({
            level_id: levelOption?.value ?? '',
        });
    }, [onChange]);

    const handleEnableChange = useCallback((_id: string, value: boolean) => {
        onChange({enabled: value});
    }, [onChange]);

    const handlePlacementChange = useCallback((_id: string, value: boolean) => {
        onChange({placement: value ? 'top' : 'top_and_bottom'});
    }, [onChange]);

    return (
        <AdminPanel
            id='global_classification_indicators'
            title={msg.sectionTitle}
            subtitle={msg.sectionDescription}
        >
            <form
                className='form-horizontal'
                onSubmit={(e) => e.preventDefault()}
            >
                <GlobalBannerSectionSetting>
                    <Setting
                        inputId='DropdownInput_globalBannerLevel'
                        label={<FormattedMessage {...msg.levelTitle}/>}
                        helpText={<FormattedMessage {...levelDescription(channelsCapped)}/>}
                        setByEnv={false}
                    >
                        <PresetDropdownWrapper>
                            <DropdownInput
                                className='classificationPresetDropdownFieldset'
                                name='globalBannerLevel'
                                testId='globalBannerLevel'
                                options={levelOptions}
                                value={selectedLevelOption}
                                onChange={handleLevelChange}
                                isDisabled={disabled}
                                isClearable={false}
                                menuPortalTarget={document.body}
                                styles={classificationPresetDropdownStyles}
                                formatOptionLabel={formatLevelOptionLabel}
                                error={levelError}
                            />
                        </PresetDropdownWrapper>
                        {levelNotice}
                    </Setting>
                </GlobalBannerSectionSetting>
                <GlobalBannerSectionSetting>
                    <BooleanSetting
                        id='globalBannerEnabled'
                        label={<FormattedMessage {...msg.enableTitle}/>}
                        value={globalBanner.enabled}
                        onChange={handleEnableChange}
                        disabled={disabled}
                        setByEnv={false}
                        helpText={<FormattedMessage {...msg.enableDescription}/>}
                        trueText={(
                            <FormattedMessage
                                id='admin.classification_markings.global_banner.enable.true'
                                defaultMessage='True'
                            />
                        )}
                        falseText={(
                            <FormattedMessage
                                id='admin.classification_markings.global_banner.enable.false'
                                defaultMessage='False'
                            />
                        )}
                    />
                </GlobalBannerSectionSetting>
                {globalBanner.enabled && (
                    <GlobalBannerSectionSetting>
                        <BooleanSetting
                            id='globalBannerPlacement'
                            label={<FormattedMessage {...msg.placementTitle}/>}
                            value={globalBanner.placement === 'top'}
                            onChange={handlePlacementChange}
                            disabled={disabled}
                            setByEnv={false}
                            helpText={''}
                            trueText={<FormattedMessage {...msg.placementTop}/>}
                            falseText={<FormattedMessage {...msg.placementTopAndBottom}/>}
                        />
                    </GlobalBannerSectionSetting>
                )}
            </form>
        </AdminPanel>
    );
}

function levelDescription(channelsCapped: boolean | undefined) {
    if (channelsCapped === undefined) {
        return msg.levelDescription;
    }
    return channelsCapped ? msg.levelDescriptionCapped : msg.levelDescriptionUncapped;
}
