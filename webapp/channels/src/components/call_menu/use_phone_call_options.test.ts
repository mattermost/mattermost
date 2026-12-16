// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserPropertyField} from '@mattermost/types/properties_user';

import {dsnField, phoneField} from './call_menu_test_helpers';
import {getDialablePhones} from './use_phone_call_options';

describe('getDialablePhones', () => {
    test('returns the phone attributes that have a value', () => {
        const fields = [
            dsnField,
            phoneField('mobile', 'mobile_phone', {display_name: 'Mobile'}),
            phoneField('empty', 'Empty'),
            {...phoneField('email', 'Email'), attrs: {...dsnField.attrs, value_type: 'email'}} as UserPropertyField,
        ];

        expect(getDialablePhones(fields, {dsn: ' 312-555-0174 ', mobile: '+1 555 0100', empty: '', email: 'a@b.c'})).toEqual([
            {fieldId: 'dsn', label: 'DSN', number: '312-555-0174'},
            {fieldId: 'mobile', label: 'Mobile', number: '+1 555 0100'},
        ]);
    });

    test('skips attributes the profile popover hides', () => {
        const fields = [
            phoneField('hidden', 'Hidden', {visibility: 'hidden'}),
            phoneField('source_only', 'Source only', {access_mode: 'source_only'}),
        ];

        expect(getDialablePhones(fields, {hidden: '1', source_only: '2'})).toEqual([]);
    });

    test('is empty until the values load', () => {
        expect(getDialablePhones([dsnField], undefined)).toEqual([]);
    });
});
