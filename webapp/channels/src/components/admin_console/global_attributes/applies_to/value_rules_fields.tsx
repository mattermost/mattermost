// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {MessageDescriptor} from 'react-intl';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';
import {Link} from 'react-router-dom';

import {getLicense} from 'mattermost-redux/selectors/entities/general';

import {CLASSIFICATIONS_MARKINGS_ADMIN_URL} from 'components/admin_console/classification_markings/utils';
import AlertBanner from 'components/alert_banner';
import * as Menu from 'components/menu';

import {isMinimumEnterpriseAdvancedLicense} from 'utils/license_utils';

import {ChannelsAboveLevelNotice} from './channels/channels_above_level';
import type {ChannelsAboveLevel} from './channels/channels_above_level';
import type {ChangeChoice, LimitChoice, ValueRules} from './value_rules';

import './channels/channels_resource_settings.scss';

type Resource = 'channel' | 'post';

type Props = {
    resource: Resource;
    value: ValueRules;
    onChange: (next: ValueRules) => void;

    // Whether the attribute is a rank. Both the limit and raise/lower compare ranks.
    ordered: boolean;
    disabled?: boolean;

    // Channels: whether a system field linked to the same template exists, which
    // is what the limit compares a channel with.
    serverField?: boolean;

    // Channels: the name of the server's current level, when one is set.
    serverLevelName?: string;

    // Channels: the attribute is Classification, whose server level is set on
    // Classification Markings rather than in a System row on the same page.
    classification?: boolean;

    // Channels: whether turning the limit off warns. Only where the admin is
    // removing a stored limit, or on an attribute that starts with one
    // (Classification): elsewhere no limit is the default, and the warning
    // would never go away.
    warnWithoutLimit?: boolean;

    // Channels: what a refused save of the limit would leave above the server's
    // level. Shown while the limit is still picked.
    limitBreaches?: ChannelsAboveLevel | null;

    // Posts: whether the attribute also applies to channels, which a post's
    // limit compares with.
    appliesToChannels?: boolean;

    // Posts: whether channels carry their own limit, which is what makes a post
    // in a channel with no value fall back to the server.
    channelsLimited?: boolean;

    attributeDisplayName?: string;
};

const LIMIT_CHOICES: LimitChoice[] = ['none', 'at_or_below_parent'];

// The "Changing the value" menu's label for a choice. Exported so the
// channels-above list names a lock exactly as the menu does.
export function changeChoiceLabel(choice: ChangeChoice, resource: Resource): MessageDescriptor {
    switch (choice) {
    case 'mutable':
        return messages.changeMutable;
    case 'raise_only':
        return messages.changeRaiseOnly;
    case 'lower_only':
        return messages.changeLowerOnly;
    case 'write_once':
        return messages.changeWriteOnce;
    case 'set_on_create':
        return resource === 'post' ? messages.changeSetOnCreatePost : messages.changeSetOnCreateChannel;
    default:
        return messages.setOutside;
    }
}

/**
 * The two rows that set a field's bounds and mutability: "Limit" (the parent
 * rule) and "Changing the value" (mutability plus the self rules, as one choice).
 *
 * A stored setting neither menu offers keeps showing, under a read-only label,
 * and is saved back unchanged until the admin picks something else.
 */
const ValueRulesFields = ({
    resource,
    value,
    onChange,
    ordered,
    disabled,
    serverField = false,
    serverLevelName,
    classification = false,
    warnWithoutLimit = false,
    limitBreaches,
    appliesToChannels = false,
    channelsLimited = false,
    attributeDisplayName,
}: Props) => {
    const {formatMessage} = useIntl();

    // Without Enterprise Advanced the server enforces no rule, and refuses
    // adding or changing one, so the rows only report what is stored.
    const licensed = isMinimumEnterpriseAdvancedLicense(useSelector(getLicense));
    const locked = disabled || !licensed;

    const limitOffered = ordered && (resource === 'channel' ? serverField : appliesToChannels);

    // A stored limit stays visible where it isn't offered, so it can be removed.
    const showLimit = limitOffered || value.limit !== 'none';

    const changeChoices: ChangeChoice[] = ['mutable'];
    if (ordered || value.change === 'raise_only' || value.change === 'lower_only') {
        changeChoices.push('raise_only', 'lower_only');
    }
    changeChoices.push('write_once', 'set_on_create');

    const limitLabel = (choice: LimitChoice): MessageDescriptor => {
        switch (choice) {
        case 'none':
            return messages.limitNone;
        case 'at_or_below_parent':
            return resource === 'channel' ? messages.limitBelowServer : messages.limitBelowChannel;
        default:
            return messages.setOutside;
        }
    };

    const changeLabel = (choice: ChangeChoice) => changeChoiceLabel(choice, resource);

    const changeHint = (): MessageDescriptor | undefined => {
        switch (value.change) {
        case 'raise_only':
            return messages.hintRaiseOnly;
        case 'lower_only':
            return messages.hintLowerOnly;
        case 'write_once':
            return resource === 'channel' ? messages.hintWriteOnceChannel : messages.hintWriteOncePost;
        case 'set_on_create':
            return resource === 'channel' ? messages.hintSetOnCreateChannel : messages.hintSetOnCreatePost;
        case 'custom':
            return messages.hintSetOutside;
        default:
            return undefined;
        }
    };

    const attributeName = attributeDisplayName?.trim().toLowerCase();

    let limitHint: React.ReactNode = null;
    let limitNotice: React.ReactNode = null;
    if (resource === 'channel' && limitOffered && value.limit === 'at_or_below_parent') {
        if (limitBreaches) {
            limitNotice = (
                <ChannelsAboveLevelNotice
                    breaches={limitBreaches}
                    kind='limit'
                />
            );
        } else if (serverLevelName) {
            limitHint = (
                <FormattedMessage
                    {...(classification ? messages.hintChannelLimit : messages.hintChannelLimitSystem)}
                    values={{level: serverLevelName}}
                />
            );
        } else {
            limitNotice = (
                <AlertBanner
                    id='channelLimitNoServerLevel'
                    mode='warning'
                    title={<FormattedMessage {...(classification ? messages.noServerLevelTitle : messages.noServerLevelTitleSystem)}/>}
                    message={classification ? (
                        <FormattedMessage
                            {...messages.noServerLevelMessage}
                            values={{link: (
                                <Link to={CLASSIFICATIONS_MARKINGS_ADMIN_URL}>
                                    <FormattedMessage {...messages.markingsPageName}/>
                                </Link>
                            )}}
                        />
                    ) : <FormattedMessage {...messages.noServerLevelMessageSystem}/>}
                />
            );
        }
    }
    if (resource === 'post' && value.limit === 'at_or_below_parent') {
        if (attributeName) {
            limitHint = (
                <FormattedMessage
                    {...(channelsLimited ? messages.hintPostLimitServer : messages.hintPostLimitNone)}
                    values={{name: attributeName}}
                />
            );
        } else {
            limitHint = <FormattedMessage {...(channelsLimited ? messages.hintPostLimitServerUnnamed : messages.hintPostLimitNoneUnnamed)}/>;
        }
    }

    if (resource === 'channel' && limitOffered && value.limit === 'none' && !locked && warnWithoutLimit) {
        limitNotice = (
            <AlertBanner
                id='channelLimitRemoved'
                mode='warning'
                title={<FormattedMessage {...messages.limitRemovedTitle}/>}
                message={serverLevelName ? (
                    <FormattedMessage
                        {...messages.limitRemovedMessage}
                        values={{level: serverLevelName}}
                    />
                ) : <FormattedMessage {...messages.limitRemovedMessageNoLevel}/>}
            />
        );
    }

    const licenseHint = licensed ? null : <FormattedMessage {...messages.licenseHint}/>;
    const hint = changeHint();
    const changeHintNode = hint ? <FormattedMessage {...hint}/> : null;

    return (
        <>
            {showLimit && (
                <div className='ChannelsResourceSettings__field'>
                    <span className='ChannelsResourceSettings__label'>
                        <FormattedMessage {...messages.limitLabel}/>
                    </span>
                    <div className='ChannelsResourceSettings__control'>
                        <Menu.Container
                            menuButton={{
                                id: `${resource}ValueLimitButton`,
                                class: 'ChannelsResourceSettings__selectButton',
                                disabled: locked,
                                'aria-label': formatMessage(messages.limitAriaLabel, {value: formatMessage(limitLabel(value.limit))}),
                                children: (
                                    <>
                                        <FormattedMessage {...limitLabel(value.limit)}/>
                                        <i className='icon icon-chevron-down'/>
                                    </>
                                ),
                                dataTestId: `${resource}ValueLimitButton`,
                            }}
                            menu={{
                                id: `${resource}ValueLimitMenu`,
                                'aria-label': formatMessage(messages.limitLabel),
                            }}
                        >
                            {LIMIT_CHOICES.map((choice) => (
                                <Menu.Item
                                    id={`${resource}ValueLimit-${choice}`}
                                    key={choice}
                                    role='menuitemradio'
                                    aria-checked={choice === value.limit}
                                    forceCloseOnSelect={true}
                                    onClick={() => onChange({...value, limit: choice})}
                                    labels={<FormattedMessage {...limitLabel(choice)}/>}
                                />
                            ))}
                        </Menu.Container>
                        {(licenseHint ?? limitHint) && (
                            <p className='ChannelsResourceSettings__help'>
                                {licenseHint ?? limitHint}
                            </p>
                        )}
                        {limitNotice}
                    </div>
                </div>
            )}

            <div className='ChannelsResourceSettings__field'>
                <span className='ChannelsResourceSettings__label'>
                    <FormattedMessage {...messages.changeLabel}/>
                </span>
                <div className='ChannelsResourceSettings__control'>
                    <Menu.Container
                        menuButton={{
                            id: `${resource}ValueChangeButton`,
                            class: 'ChannelsResourceSettings__selectButton',
                            disabled: locked,
                            'aria-label': formatMessage(messages.changeAriaLabel, {value: formatMessage(changeLabel(value.change))}),
                            children: (
                                <>
                                    <FormattedMessage {...changeLabel(value.change)}/>
                                    <i className='icon icon-chevron-down'/>
                                </>
                            ),
                            dataTestId: `${resource}ValueChangeButton`,
                        }}
                        menu={{
                            id: `${resource}ValueChangeMenu`,
                            'aria-label': formatMessage(messages.changeLabel),
                        }}
                    >
                        {changeChoices.map((choice) => (
                            <Menu.Item
                                id={`${resource}ValueChange-${choice}`}
                                key={choice}
                                role='menuitemradio'
                                aria-checked={choice === value.change}
                                forceCloseOnSelect={true}
                                onClick={() => onChange({...value, change: choice})}
                                labels={<FormattedMessage {...changeLabel(choice)}/>}
                            />
                        ))}
                    </Menu.Container>
                    {(licenseHint ?? changeHintNode) && (
                        <p className='ChannelsResourceSettings__help'>
                            {licenseHint ?? changeHintNode}
                        </p>
                    )}
                </div>
            </div>
        </>
    );
};

const messages = defineMessages({
    limitLabel: {id: 'admin.global_attributes.applies_to.value_rules.limit.label', defaultMessage: 'Limit'},
    limitAriaLabel: {id: 'admin.global_attributes.applies_to.value_rules.limit.aria_label', defaultMessage: 'Limit, currently {value}'},
    limitNone: {id: 'admin.global_attributes.applies_to.value_rules.limit.none', defaultMessage: 'No limit'},
    limitBelowServer: {id: 'admin.global_attributes.applies_to.value_rules.limit.below_server', defaultMessage: 'Can\'t be higher than the server'},
    limitBelowChannel: {id: 'admin.global_attributes.applies_to.value_rules.limit.below_channel', defaultMessage: 'Can\'t be higher than its channel'},
    changeLabel: {id: 'admin.global_attributes.applies_to.channels.change_policy.label', defaultMessage: 'Changing the value'},
    changeAriaLabel: {id: 'admin.global_attributes.applies_to.channels.change_policy.aria_label', defaultMessage: 'Changing the value, currently {value}'},
    changeMutable: {id: 'admin.global_attributes.applies_to.channels.change_policy.any', defaultMessage: 'Can be changed at any time'},
    changeRaiseOnly: {id: 'admin.global_attributes.applies_to.value_rules.change.raise_only', defaultMessage: 'Can only be raised'},
    changeLowerOnly: {id: 'admin.global_attributes.applies_to.value_rules.change.lower_only', defaultMessage: 'Can only be lowered'},
    changeWriteOnce: {id: 'admin.global_attributes.applies_to.value_rules.change.write_once', defaultMessage: 'Locked after it\'s first set'},
    changeSetOnCreatePost: {
        id: 'admin.global_attributes.applies_to.value_rules.change.set_on_create_post',
        defaultMessage: 'Set when posting',
        description: 'Option in the "Changing the value" menu for a post attribute in System Console > Attributes; the value can be set only when the message is posted, and never changed or added later.',
    },
    changeSetOnCreateChannel: {id: 'admin.global_attributes.applies_to.value_rules.change.set_on_create_channel', defaultMessage: 'Set when the channel is created'},
    setOutside: {id: 'admin.global_attributes.applies_to.value_rules.set_outside', defaultMessage: 'Set outside System Console'},
    hintRaiseOnly: {id: 'admin.global_attributes.applies_to.value_rules.hint.raise_only', defaultMessage: 'Once set, it can\'t be lowered or cleared.'},
    hintLowerOnly: {id: 'admin.global_attributes.applies_to.value_rules.hint.lower_only', defaultMessage: 'Once set, it can\'t be raised or cleared.'},
    hintWriteOnceChannel: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.write_once_channel',
        defaultMessage: 'Whoever sets it first decides. After that, nobody can change or clear it. A channel created without a value can still be given one, once.',
    },
    hintWriteOncePost: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.write_once_post',
        defaultMessage: 'Whoever sets it first decides. After that, nobody can change or clear it.',
    },
    hintSetOnCreateChannel: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.set_on_create_channel',
        defaultMessage: 'Only the person creating the channel can set it. A channel created without a value can\'t be given one later, unless the attribute is required and the channel is unarchived.',
        description: 'Hint under the "Changing the value" menu in System Console > Attributes, shown when set-on-create is selected for a channel attribute. "Unarchived" means restored from the archive, when a missing required value can be filled in.',
    },
    hintSetOnCreatePost: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.set_on_create_post',
        defaultMessage: 'Only the person creating the post can set it. A post created without a value can\'t be given one later.',
        description: 'Hint under the "Changing the value" menu in System Console > Attributes, shown when set-on-create is selected for a post attribute.',
    },
    hintSetOutside: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.set_outside',
        defaultMessage: 'This rule was set outside System Console. Saving keeps it unless you pick another option.',
    },
    hintChannelLimit: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.channel_limit',
        defaultMessage: 'A channel can\'t be set above the server level, {level}. The server level is set on Classification Markings.',
    },
    hintChannelLimitSystem: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.channel_limit_system',
        defaultMessage: 'A channel can\'t be set above the server level, {level}. The server level is set in the System row.',
    },
    hintPostLimitServer: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.post_limit_server',
        defaultMessage: 'A post can\'t be set above its channel. In a channel with no {name}, posts can\'t be higher than the server.',
    },
    hintPostLimitNone: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.post_limit_none',
        defaultMessage: 'A post can\'t be set above its channel. In a channel with no {name}, posts have no limit.',
    },
    hintPostLimitServerUnnamed: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.post_limit_server_unnamed',
        defaultMessage: 'A post can\'t be set above its channel. In a channel with no value for this attribute, posts can\'t be higher than the server.',
        description: 'Hint under the "Limit" menu on an attribute\'s Posts row in System Console > Attributes, when channels are capped by the server-wide value and the attribute has no name yet.',
    },
    hintPostLimitNoneUnnamed: {
        id: 'admin.global_attributes.applies_to.value_rules.hint.post_limit_none_unnamed',
        defaultMessage: 'A post can\'t be set above its channel. In a channel with no value for this attribute, posts have no limit.',
        description: 'Hint under the "Limit" menu on an attribute\'s Posts row in System Console > Attributes, when channels have no limit of their own and the attribute has no name yet.',
    },
    noServerLevelTitle: {id: 'admin.global_attributes.applies_to.value_rules.no_server_level.title', defaultMessage: 'This server has no classification level'},
    noServerLevelMessage: {
        id: 'admin.global_attributes.applies_to.value_rules.no_server_level.message',
        defaultMessage: 'The limit has nothing to compare against, so any level can be picked. Set the server classification level on {link}.',
    },
    noServerLevelTitleSystem: {id: 'admin.global_attributes.applies_to.value_rules.no_server_level.title_system', defaultMessage: 'This server has no level set'},
    noServerLevelMessageSystem: {
        id: 'admin.global_attributes.applies_to.value_rules.no_server_level.message_system',
        defaultMessage: 'The limit has nothing to compare against, so any level can be picked. Set the server level in the System row.',
    },
    markingsPageName: {id: 'admin.global_attributes.classification.markings_page_name', defaultMessage: 'Classification Markings'},
    limitRemovedTitle: {id: 'admin.global_attributes.applies_to.value_rules.limit_removed.title', defaultMessage: 'Channels can be marked above the server level'},
    limitRemovedMessage: {
        id: 'admin.global_attributes.applies_to.value_rules.limit_removed.message',
        defaultMessage: 'Without this limit, a channel can be marked higher than {level}, the highest level set for this server.',
    },
    limitRemovedMessageNoLevel: {
        id: 'admin.global_attributes.applies_to.value_rules.limit_removed.message_no_level',
        defaultMessage: 'Without this limit, a channel can be marked higher than the server level.',
    },
    licenseHint: {id: 'admin.global_attributes.applies_to.value_rules.license_hint', defaultMessage: 'Changing this needs an Enterprise Advanced license.'},
});

export default ValueRulesFields;
