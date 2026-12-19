// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {waitFor} from '@testing-library/react';
import * as ReactRedux from 'react-redux';

import {ClientError} from '@mattermost/client';
import type {PropertyField, PropertyValue} from '@mattermost/types/properties';

import {Client4} from 'mattermost-redux/client';

import {clearPropertyFieldOptionWalks, pageAllAccessControlFieldOptions} from 'components/property_fields/graph/page_all_access_control_field_options';
import {clearGraphOptionNameCache, commitGraphOptionNames} from 'components/property_fields/graph/use_graph_option_names';

import {act, renderHookWithContext} from 'tests/react_testing_utils';

import useChannelClassificationBanner from './useChannelClassificationBanner';
import * as ClassificationHook from './useClassificationMarkings';

jest.mock('react-redux', () => ({
    __esModule: true,
    ...jest.requireActual('react-redux'),
}));

jest.mock('components/property_fields/graph/page_all_access_control_field_options', () => ({
    ...jest.requireActual('components/property_fields/graph/page_all_access_control_field_options'),
    pageAllAccessControlFieldOptions: jest.fn(),
}));

const mockPageAll = jest.mocked(pageAllAccessControlFieldOptions);

const CHANNEL_ID = 'channel1';
const GROUP_ID = 'group_access_control';

function designatedField(id: string, action: string, options: Array<{id: string; name: string; color?: string}>, sortOrder?: number, type: PropertyField['type'] = 'select'): PropertyField {
    return {
        id,
        group_id: GROUP_ID,
        name: id,
        type,
        target_id: '',
        target_type: 'system',
        object_type: 'channel',
        attrs: {
            actions: [action],
            options,
            ...(sortOrder === undefined ? {} : {sort_order: sortOrder}),
        },
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
    };
}

function value(fieldId: string, raw: unknown): PropertyValue<unknown> {
    return {
        id: `value_${fieldId}`,
        target_id: CHANNEL_ID,
        target_type: 'channel',
        group_id: GROUP_ID,
        field_id: fieldId,
        value: raw,
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
    };
}

type PartialState = Parameters<typeof renderHookWithContext>[1];

function makeState(
    fields: PropertyField[],
    values: Array<PropertyValue<unknown>>,
    bannerInfo?: {enabled?: boolean; text?: string; background_color?: string; attribute_banner_disabled?: boolean},
    flag = 'true',
    requiredFlag = 'true',
): PartialState {
    const byTargetId: Record<string, Record<string, PropertyValue<unknown>>> = {};
    for (const v of values) {
        byTargetId[v.target_id] = {...byTargetId[v.target_id], [v.field_id]: v};
    }

    return {
        entities: {
            general: {
                config: {FeatureFlagChannelAttributes: flag, FeatureFlagChannelAttributesRequired: requiredFlag},
                license: {IsLicensed: 'true', SkuShortName: 'advanced'},
            },
            channels: {
                channels: {[CHANNEL_ID]: {id: CHANNEL_ID, banner_info: bannerInfo}},
            },
            properties: {
                groups: {byId: {[GROUP_ID]: {id: GROUP_ID, name: 'access_control'}}, byName: {access_control: {id: GROUP_ID, name: 'access_control'}}},
                fields: {
                    byId: Object.fromEntries(fields.map((f) => [f.id, f])),
                    byObjectType: {channel: {[GROUP_ID]: Object.fromEntries(fields.map((f) => [f.id, f]))}},
                },
                values: {byTargetId, byFieldId: {}},
            },
        },
    } as PartialState;
}

function captureUnhandledRejections() {
    const seen: unknown[] = [];
    const onUnhandled = (reason: unknown) => {
        seen.push(reason);
    };
    process.on('unhandledRejection', onUnhandled);
    return {
        seen,
        stop: () => process.off('unhandledRejection', onUnhandled),
    };
}

function macrotask() {
    return new Promise((resolve) => {
        setTimeout(resolve, 0);
    });
}

// Classification is deliberately unavailable in these tests: the point is that a
// designated attribute drives the banner on its own, with no classification
// definition involved.
function mockNoClassification() {
    return jest.spyOn(ClassificationHook, 'default').mockReturnValue({
        available: false,
        loading: false,
        channelField: null,
        levels: [],
    });
}

describe('useChannelClassificationBanner — generic designated attributes', () => {
    const dispatchMock = jest.fn().mockResolvedValue({data: []});

    beforeEach(() => {
        dispatchMock.mockClear();
        jest.spyOn(ReactRedux, 'useDispatch').mockImplementation(() => dispatchMock);
        jest.spyOn(Client4, 'getPropertyValues').mockResolvedValue([]);
        mockNoClassification();
        clearPropertyFieldOptionWalks();
        clearGraphOptionNameCache();
        mockPageAll.mockResolvedValue([]);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('resolves a banner from an attribute that is not classification', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA', color: '#1e325c'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'opt1')]),
        );

        expect(result.current.hasClassification).toBe(true);
        expect(result.current.bannerText).toBe('AURORA');
        expect(result.current.classificationBanner).toEqual({
            enabled: true,
            text: 'AURORA',
            background_color: '#1e325c',
        });
    });

    test('a per-channel manual banner text overrides the resolved value name', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA', color: '#1e325c'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'opt1')], {enabled: true, text: 'Operation Aurora — handle with care'}),
        );

        expect(result.current.bannerText).toBe('Operation Aurora — handle with care');
    });

    test('a persisted attribute banner opt-out suppresses even authored text', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'opt1')], {enabled: false, text: '{{program}}', attribute_banner_disabled: true}),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.bannerText).toBeUndefined();
    });

    test('an authored empty template suppresses designated values without an opt-out', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'opt1')], {enabled: false, text: ''}),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.bannerText).toBeUndefined();
    });

    // The composer previewed the resolved text while every member saw the raw
    // template, because rendering happened only in the preview.
    test('resolves attribute tokens in the manual banner text', () => {
        const marking = designatedField('marking', 'display_banner_top', [{id: 'opt1', name: 'RESTRICTED'}], 0);
        const program = designatedField('program', 'display_label_info', [{id: 'opt2', name: 'AURORA'}], 1);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState(
                [marking, program],
                [value('marking', 'opt1'), value('program', 'opt2')],
                {enabled: true, text: '{{marking}} · {{program}}'},
            ),
        );

        expect(result.current.bannerText).toBe('RESTRICTED · AURORA');
    });

    test('leaves a manual banner text with no tokens byte-identical', () => {
        const marking = designatedField('marking', 'display_banner_top', [{id: 'opt1', name: 'RESTRICTED'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([marking], [value('marking', 'opt1')], {enabled: true, text: '**TOP SECRET**'}),
        );

        expect(result.current.bannerText).toBe('**TOP SECRET**');
    });

    test('reports the designated position', () => {
        const bottom = designatedField('program', 'display_banner_bottom', [{id: 'opt1', name: 'AURORA'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([bottom], [value('program', 'opt1')]),
        );

        expect(result.current.position).toBe('display_banner_bottom');
    });

    test('defaults to the top position when nothing is designated', () => {
        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([], []),
        );

        expect(result.current.position).toBe('display_banner_top');
    });

    test('a failed attribute field request does not surface as an unhandled rejection', async () => {
        jest.mocked(ReactRedux.useDispatch).mockRestore();
        const getPropertyFields = jest.spyOn(Client4, 'getPropertyFields').mockRejectedValue(new ClientError(Client4.getUrl(), {
            message: 'Channel attributes require an Enterprise Advanced license.',
            server_error_id: 'api.property.channel_attributes.license.app_error',
            status_code: 501,
            url: '/api/v4/properties/groups/access_control/channel/fields',
        }));
        const rejections = captureUnhandledRejections();

        try {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([], []),
            );

            await waitFor(() => expect(getPropertyFields).toHaveBeenCalledTimes(1));
            await macrotask();

            expect(rejections.seen).toEqual([]);
            expect(getPropertyFields).toHaveBeenCalledTimes(1);
            expect(result.current.hasClassification).toBe(false);
        } finally {
            rejections.stop();
        }
    });

    test('joins attributes in sort_order and takes position from the lowest', () => {
        const second = designatedField('zulu', 'display_banner_top', [{id: 'opt_z', name: 'ZULU'}], 2);
        const first = designatedField('alpha', 'display_banner_bottom', [{id: 'opt_a', name: 'ALPHA'}], 1);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([second, first], [value('zulu', 'opt_z'), value('alpha', 'opt_a')]),
        );

        expect(result.current.bannerText).toBe('ALPHA · ZULU');
        expect(result.current.position).toBe('display_banner_bottom');
    });

    test('renders no banner when the stored option no longer exists', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'deleted_option')]),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.classificationBanner).toBeUndefined();
    });

    test('drops a stale option id from a mixed valid/stale multiselect rather than rendering it raw', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}], undefined, 'multiselect');

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', ['opt1', 'deleted_option'])]),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.classificationBanner).toBeUndefined();
    });

    test('renders no banner when every option in a multiselect is stale', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}], undefined, 'multiselect');

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', ['deleted_a', 'deleted_b'])]),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.classificationBanner).toBeUndefined();
    });

    test('renders no banner when a stale option is stored on a rank field', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}], undefined, 'rank');

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'deleted_option')]),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.classificationBanner).toBeUndefined();
    });

    test('ignores an attribute with a value but no banner designation', () => {
        const labelOnly = designatedField('program', 'display_label_header', [{id: 'opt1', name: 'AURORA'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([labelOnly], [value('program', 'opt1')]),
        );

        expect(result.current.hasClassification).toBe(false);
    });

    test('resolves nothing when the channel attributes flag is off', () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}]);

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], [value('program', 'opt1')], undefined, 'false'),
        );

        expect(result.current.hasClassification).toBe(false);
    });

    test('loads channel values even with classification unavailable, so labels are populated', async () => {
        const field = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA'}]);
        const fetchSpy = jest.spyOn(Client4, 'getPropertyValues').mockResolvedValue([]);

        renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([field], []),
        );

        await Promise.resolve();
        expect(fetchSpy).toHaveBeenCalledWith('access_control', 'channel', CHANNEL_ID);
    });

    test('still fetches when a later designated field is missing its value, even though the first is cached', async () => {
        const first = designatedField('alpha', 'display_banner_top', [{id: 'opt_a', name: 'ALPHA'}], 1);
        const second = designatedField('zulu', 'display_banner_top', [{id: 'opt_z', name: 'ZULU'}], 2);
        const fetchSpy = jest.spyOn(Client4, 'getPropertyValues').mockResolvedValue([]);

        renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([first, second], [value('alpha', 'opt_a')]),
        );

        await Promise.resolve();
        expect(fetchSpy).toHaveBeenCalledWith('access_control', 'channel', CHANNEL_ID);
    });

    test('renders no banner while any id of a designated graph value is unnamed', () => {
        const graph = designatedField('program', 'display_banner_top', [], undefined, 'graph');
        commitGraphOptionNames('program', {a: 'ALPHA'});

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([graph], [value('program', ['a', 'b'])]),
        );

        expect(result.current.hasClassification).toBe(false);
        expect(result.current.bannerText).toBeUndefined();
    });

    test('a fully named graph value contributes its names comma-joined', () => {
        const graph = designatedField('program', 'display_banner_top', [], undefined, 'graph');
        commitGraphOptionNames('program', {a: 'ALPHA', b: 'BETA'});

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([graph], [value('program', ['a', 'b'])]),
        );

        expect(result.current.hasClassification).toBe(true);
        expect(result.current.bannerText).toBe('ALPHA, BETA');
    });

    test('a designated select still banners on its own when a designated graph value is unnamed', async () => {
        const marking = designatedField('marking', 'display_banner_top', [{id: 'opt1', name: 'RESTRICTED'}], 1);
        const graph = designatedField('program', 'display_banner_top', [], 2, 'graph');

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState([marking, graph], [value('marking', 'opt1'), value('program', ['a'])]),
        );

        // The unnamed id kicks off a name walk; let it settle before asserting.
        await act(async () => {
            await Promise.resolve();
        });

        expect(result.current.hasClassification).toBe(true);
        expect(result.current.bannerText).toBe('RESTRICTED');
    });

    test('collapses an unnamed graph token in the banner template rather than rendering the raw id', async () => {
        const marking = designatedField('marking', 'display_banner_top', [{id: 'opt1', name: 'RESTRICTED'}], 1);
        const graph = designatedField('program', 'display_banner_top', [], 2, 'graph');

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState(
                [marking, graph],
                [value('marking', 'opt1'), value('program', ['a'])],
                {enabled: true, text: '{{marking}} · {{program}}'},
            ),
        );

        // The unnamed id kicks off a name walk; let it settle before asserting.
        await act(async () => {
            await Promise.resolve();
        });

        expect(result.current.bannerText).toBe('RESTRICTED');
        expect(result.current.bannerText).not.toContain('a');
    });

    test('substitutes a fully named graph value in the banner template', () => {
        const marking = designatedField('marking', 'display_banner_top', [{id: 'opt1', name: 'RESTRICTED'}], 1);
        const graph = designatedField('program', 'display_banner_top', [], 2, 'graph');
        commitGraphOptionNames('program', {a: 'ALPHA'});

        const {result} = renderHookWithContext(
            () => useChannelClassificationBanner(CHANNEL_ID),
            makeState(
                [marking, graph],
                [value('marking', 'opt1'), value('program', ['a'])],
                {enabled: true, text: '{{marking}} · {{program}}'},
            ),
        );

        expect(result.current.bannerText).toBe('RESTRICTED · ALPHA');
    });

    describe('classification colour', () => {
        const classificationField = () => designatedField('classification', 'display_banner_top', [{id: 'secret', name: 'SECRET', color: '#c8102e'}], 0);
        const programField = () => designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA', color: '#1e325c'}], 1);

        test('uses the classification colour while its token is in the banner text', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState(
                    [classificationField(), programField()],
                    [value('classification', 'secret'), value('program', 'opt1')],
                    {enabled: true, text: '{{classification}} · {{program}}', background_color: '#00ff00'},
                ),
            );

            expect(result.current.classificationBanner?.background_color).toBe('#c8102e');
        });

        test('uses the classification colour on a channel that never authored banner text', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([classificationField()], [value('classification', 'secret')]),
            );

            expect(result.current.classificationBanner?.background_color).toBe('#c8102e');
        });

        test('hands the colour back to the channel once the classification token is removed', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState(
                    [classificationField(), programField()],
                    [value('classification', 'secret'), value('program', 'opt1')],
                    {enabled: true, text: '{{program}}', background_color: '#00ff00'},
                ),
            );

            expect(result.current.bannerText).toBe('AURORA');
            expect(result.current.classificationBanner?.background_color).toBe('#00ff00');
        });
    });

    describe('banner toggle', () => {
        const programField = (attrs: Record<string, unknown> = {}) => {
            const f = designatedField('program', 'display_banner_top', [{id: 'opt1', name: 'AURORA', color: '#1e325c'}]);
            return {...f, attrs: {...f.attrs, ...attrs}};
        };

        test('keeps an authored banner when legacy banner info reports disabled', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField()], [value('program', 'opt1')], {enabled: false, text: '{{program}}', background_color: '#00ff00'}),
            );

            expect(result.current.bannerText).toBe('AURORA');
        });

        test('still shows the designated default on a channel that never authored a banner', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField()], [value('program', 'opt1')], {enabled: false, background_color: '#00ff00'}),
            );

            expect(result.current.bannerText).toBe('AURORA');
        });

        test('keeps the banner when a required attribute mandates it', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField({required: true})], [value('program', 'opt1')], {enabled: false, text: '{{program}}', background_color: '#00ff00'}),
            );

            expect(result.current.bannerText).toBe('AURORA');
        });

        test('a required attribute overrides an opt-out saved before it became required', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField({required: true})], [value('program', 'opt1')], {enabled: false, text: '{{program}}', attribute_banner_disabled: true}),
            );

            expect(result.current.hasClassification).toBe(true);
            expect(result.current.classificationBanner).toEqual({
                enabled: true,
                text: 'AURORA',
                background_color: '#1e325c',
            });
        });

        test('a required attribute shows its value over an opt-out that saved no text', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField({required: true})], [value('program', 'opt1')], {enabled: false, text: '', attribute_banner_disabled: true}),
            );

            expect(result.current.hasClassification).toBe(true);
            expect(result.current.bannerText).toBe('AURORA');
        });

        test('a required attribute leaves the opt-out in place while required enforcement is off', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField({required: true})], [value('program', 'opt1')], {enabled: false, text: '{{program}}', attribute_banner_disabled: true}, 'true', 'false'),
            );

            expect(result.current.hasClassification).toBe(false);
            expect(result.current.bannerText).toBeUndefined();
        });

        test('a legacy string required value leaves the opt-out in place', () => {
            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField({required: 'false'})], [value('program', 'opt1')], {enabled: false, text: '{{program}}', attribute_banner_disabled: true}),
            );

            expect(result.current.hasClassification).toBe(false);
            expect(result.current.bannerText).toBeUndefined();
        });

        test('a required attribute that is not on the banner leaves the opt-out in place', () => {
            const label = designatedField('tier', 'display_label_header', [{id: 'opt2', name: 'GOLD'}]);
            const requiredLabel = {...label, attrs: {...label.attrs, required: true}};

            const {result} = renderHookWithContext(
                () => useChannelClassificationBanner(CHANNEL_ID),
                makeState([programField(), requiredLabel], [value('program', 'opt1'), value('tier', 'opt2')], {enabled: false, text: '{{program}}', attribute_banner_disabled: true}),
            );

            expect(result.current.hasClassification).toBe(false);
            expect(result.current.bannerText).toBeUndefined();
        });
    });
});
