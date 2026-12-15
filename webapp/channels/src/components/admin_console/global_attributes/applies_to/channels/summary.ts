// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {IntlShape, MessageDescriptor} from 'react-intl';
import {defineMessages} from 'react-intl';

import {DISPLAY_BANNER_TOP, DISPLAY_LABEL_HEADER, DISPLAY_LABEL_INFO} from 'mattermost-redux/constants/properties';

import type {ChannelChangePolicy, ChannelDisplayLocation, ChannelResourceConfig} from './types';
import {CHANNEL_DISPLAY_LOCATION_OPTIONS} from './types';

import type {ValueRules} from '../value_rules';

export const locationMessages = defineMessages({
    [DISPLAY_LABEL_HEADER]: {id: 'admin.global_attributes.applies_to.channels.location.header', defaultMessage: 'Header'},
    [DISPLAY_BANNER_TOP]: {id: 'admin.global_attributes.applies_to.channels.location.banner', defaultMessage: 'Banner'},
    [DISPLAY_LABEL_INFO]: {id: 'admin.global_attributes.applies_to.channels.location.info', defaultMessage: 'Channel Info'},
});

export const changePolicyMessages = defineMessages({
    any: {id: 'admin.global_attributes.applies_to.channels.change_policy.any', defaultMessage: 'Can be changed at any time'},
    raise_only: {id: 'admin.global_attributes.applies_to.channels.change_policy.raise_only', defaultMessage: 'Can only be raised, never lowered'},
    lower_only: {id: 'admin.global_attributes.applies_to.channels.change_policy.lower_only', defaultMessage: 'Can only be lowered, never raised'},
    never: {id: 'admin.global_attributes.applies_to.channels.change_policy.never', defaultMessage: 'Cannot be changed once set'},
});

export function changePolicyLabelFor(policy: ChannelChangePolicy): MessageDescriptor {
    return changePolicyMessages[policy] ?? changePolicyMessages.any;
}

const summaryChangePolicyMessages = defineMessages({
    raise_only: {id: 'admin.global_attributes.applies_to.channels.summary.raise_only', defaultMessage: 'Raise only'},
    lower_only: {id: 'admin.global_attributes.applies_to.channels.summary.lower_only', defaultMessage: 'Lower only'},
    never: {id: 'admin.global_attributes.applies_to.channels.summary.never', defaultMessage: 'Locked once set'},
});

const summaryRulesMessages = defineMessages({
    limited: {id: 'admin.global_attributes.applies_to.channels.summary.limited', defaultMessage: 'Capped by the server'},
    setOnCreate: {id: 'admin.global_attributes.applies_to.channels.summary.set_on_create', defaultMessage: 'Set when created'},
    custom: {id: 'admin.global_attributes.applies_to.channels.summary.custom', defaultMessage: 'Rules set outside System Console'},
});

function rulesSegments(rules: ValueRules, intl: IntlShape): string[] {
    if (rules.limit === 'custom' || rules.change === 'custom') {
        return [intl.formatMessage(summaryRulesMessages.custom)];
    }

    const segments: string[] = [];
    if (rules.limit === 'at_or_below_parent') {
        segments.push(intl.formatMessage(summaryRulesMessages.limited));
    }
    switch (rules.change) {
    case 'raise_only':
    case 'lower_only':
        segments.push(intl.formatMessage(summaryChangePolicyMessages[rules.change]));
        break;
    case 'write_once':
        segments.push(intl.formatMessage(summaryChangePolicyMessages.never));
        break;
    case 'set_on_create':
        segments.push(intl.formatMessage(summaryRulesMessages.setOnCreate));
        break;
    }
    return segments;
}

const messages = defineMessages({
    required: {id: 'admin.global_attributes.applies_to.channels.summary.required', defaultMessage: 'Required'},
    optional: {id: 'admin.global_attributes.applies_to.channels.summary.optional', defaultMessage: 'Optional'},
    display: {id: 'admin.global_attributes.applies_to.channels.summary.display', defaultMessage: 'Display: {locations}'},
    infoOnly: {id: 'admin.global_attributes.applies_to.channels.summary.hidden', defaultMessage: 'Channel Info only'},
    locationsJoin: {id: 'admin.global_attributes.applies_to.channels.summary.locations_join', defaultMessage: '{locations} + {location}'},
    segmentsJoin: {id: 'admin.global_attributes.applies_to.channels.summary.segments_join', defaultMessage: '{summary} · {segment}'},
});

export function displayLocationLabel(location: ChannelDisplayLocation, intl: IntlShape): string {
    return intl.formatMessage(locationMessages[location]);
}

/**
 * The collapsed one-liner, e.g. "Optional · Display: Header + Banner".
 * Assembled from short conditional segments rather than one message with four
 * optional slots, which translators cannot work with.
 */
export function summarizeChannelResource(config: ChannelResourceConfig, intl: IntlShape, rulesEnabled: boolean): string {
    const segments: string[] = [
        intl.formatMessage(config.required ? messages.required : messages.optional),
    ];

    // Channel Info is always available, so it is omitted from the Display: list —
    // including when it is the only stored action (UI-hidden checkbox).
    const visibleLocations = config.displayLocations.filter((location) => (
        (CHANNEL_DISPLAY_LOCATION_OPTIONS as readonly string[]).includes(location)
    ));

    if (visibleLocations.length > 0) {
        const locations = visibleLocations.
            map((location) => displayLocationLabel(location, intl)).
            reduce((joined, location) => intl.formatMessage(messages.locationsJoin, {locations: joined, location}));
        segments.push(intl.formatMessage(messages.display, {locations}));
    } else {
        segments.push(intl.formatMessage(messages.infoOnly));
    }

    if (rulesEnabled) {
        segments.push(...rulesSegments(config.rules, intl));
    } else {
        const policySegment = summaryChangePolicyMessages[config.changePolicy as keyof typeof summaryChangePolicyMessages];
        if (policySegment) {
            segments.push(intl.formatMessage(policySegment));
        }
    }

    return segments.reduce((summary, segment) => intl.formatMessage(messages.segmentsJoin, {summary, segment}));
}
