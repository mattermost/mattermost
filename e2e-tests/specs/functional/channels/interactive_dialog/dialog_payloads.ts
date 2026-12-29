// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Payloads of the interactive dialogs built from plain elements (text, select, radio, bool). Each builder mirrors the
// dialog the webhook sidecar sends, so a spec can compare the rendered dialog against the expected definition.

import {createDialog, createElement, STANDARD_ICON} from './dialog_builders';

const DIALOG_CONFIGS: any = {
    full: {
        callback_id: 'somecallbackid',
        title: 'Title for Full Dialog Test',
        icon_url: STANDARD_ICON,
        elements: [
            createElement('text', {
                display_name: 'Display Name',
                name: 'realname',
                default: 'default text',
                placeholder: 'placeholder',
                help_text: 'This a regular input in an interactive dialog triggered by a test integration.',
            }),
            createElement('text', {
                display_name: 'Email',
                name: 'someemail',
                subtype: 'email',
                placeholder: 'placeholder@bladekick.com',
                help_text: 'This a regular email input in an interactive dialog triggered by a test integration.',
            }),
            createElement('text', {display_name: 'Number', name: 'somenumber', subtype: 'number'}),
            createElement('text', {
                display_name: 'Password',
                name: 'somepassword',
                subtype: 'password',
                default: 'p@ssW0rd',
                placeholder: 'placeholder',
                help_text: 'This a password input in an interactive dialog triggered by a test integration.',
                optional: true,
            }),
            createElement('textarea', {
                display_name: 'Display Name Long Text Area',
                name: 'realnametextarea',
                placeholder: 'placeholder',
                optional: true,
                min_length: 5,
                max_length: 100,
            }),
            createElement('select', {
                display_name: 'User Selector',
                name: 'someuserselector',
                placeholder: 'Select a user...',
                data_source: 'users',
            }),
            createElement('select', {
                display_name: 'Channel Selector',
                name: 'somechannelselector',
                placeholder: 'Select a channel...',
                help_text: 'Choose a channel from the list.',
                data_source: 'channels',
                optional: true,
            }),
            createElement('select', {
                display_name: 'Option Selector',
                name: 'someoptionselector',
                placeholder: 'Select an option...',
                options: [
                    {text: 'Option1', value: 'opt1'},
                    {text: 'Option2', value: 'opt2'},
                    {text: 'Option3', value: 'opt3'},
                ],
            }),
            createElement('radio', {
                display_name: 'Radio Option Selector',
                name: 'someradiooptions',
                help_text: '',
                options: [
                    {text: 'Engineering', value: 'engineering'},
                    {text: 'Sales', value: 'sales'},
                ],
            }),
            createElement('bool', {
                display_name: 'Boolean Selector',
                name: 'boolean_input',
                placeholder: 'Was this modal helpful?',
                default: 'True',
                optional: true,
                help_text: 'This is the help text',
            }),
        ],
        dialog_props: {state: 'somestate'},
    },

    simple: {
        callback_id: 'somecallbackid',
        title: 'Title for Dialog Test without elements',
        icon_url: STANDARD_ICON,
        submit_label: 'Submit Test',
        dialog_props: {state: 'somestate'},
    },

    userAndChannel: {
        callback_id: 'somecallbackid',
        title: 'Title for Dialog Test with user and channel element',
        icon_url: STANDARD_ICON,
        submit_label: 'Submit Test',
        elements: [
            createElement('select', {
                display_name: 'User Selector',
                name: 'someuserselector',
                placeholder: 'Select a user...',
                data_source: 'users',
            }),
            createElement('select', {
                display_name: 'Channel Selector',
                name: 'somechannelselector',
                placeholder: 'Select a channel...',
                help_text: 'Choose a channel from the list.',
                data_source: 'channels',
                optional: true,
            }),
        ],
        dialog_props: {state: 'somestate'},
    },

    boolean: {
        callback_id: 'somecallbackid',
        title: 'Title for Dialog Test with boolean element',
        icon_url: STANDARD_ICON,
        submit_label: 'Submit Test',
        elements: [
            createElement('bool', {
                display_name: 'Boolean Selector',
                name: 'boolean_input',
                placeholder: 'Was this modal helpful?',
                default: 'True',
                optional: true,
                help_text: 'This is the help text',
            }),
        ],
        dialog_props: {state: 'somestate'},
    },
};

export function getFullDialog(triggerId: any, webhookBaseUrl: any) {
    return createDialog(triggerId, webhookBaseUrl, DIALOG_CONFIGS.full);
}

export function getSimpleDialog(triggerId: any, webhookBaseUrl: any) {
    return createDialog(triggerId, webhookBaseUrl, DIALOG_CONFIGS.simple);
}

export function getUserAndChannelDialog(triggerId: any, webhookBaseUrl: any) {
    return createDialog(triggerId, webhookBaseUrl, DIALOG_CONFIGS.userAndChannel);
}

export function getBooleanDialog(triggerId: any, webhookBaseUrl: any) {
    return createDialog(triggerId, webhookBaseUrl, DIALOG_CONFIGS.boolean);
}
