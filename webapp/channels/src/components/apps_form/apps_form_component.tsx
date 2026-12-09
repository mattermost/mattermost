// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import moment from 'moment-timezone';
import React from 'react';
import {Modal, Fade} from 'react-bootstrap';
import {defineMessage, FormattedMessage, injectIntl} from 'react-intl';
import type {WrappedComponentProps} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import type {
    AppCallResponse,
    AppField,
    AppForm,
    AppFormValues,
    AppSelectOption,
    FormResponseData,
    AppLookupResponse,
    AppFormValue,
} from '@mattermost/types/apps';
import type {DialogElement} from '@mattermost/types/integrations';

import {AppCallResponseTypes, AppFieldLayouts, AppFieldTypes} from 'mattermost-redux/constants/apps';
import {checkDialogElementForError, checkIfErrorsMatchElements} from 'mattermost-redux/utils/integration_utils';

import Markdown from 'components/markdown';
import SpinnerButton from 'components/spinner_button';
import ModalSuggestionList from 'components/suggestion/modal_suggestion_list';
import SuggestionList from 'components/suggestion/suggestion_list';
import LoadingSpinner from 'components/widgets/loading/loading_spinner';
import {encodeMatrixValue, parseMatrixValue} from 'components/widgets/settings/checkbox_matrix_setting';

import {filterEmptyOptions} from 'utils/apps';
import {momentToString, stringToMoment, resolveRelativeDate} from 'utils/date_utils';
import {flattenCollapsible} from 'utils/dialog_conversion';

import type {DoAppCallResult} from 'types/apps';

import AppsFormField from './apps_form_field';
import AppsFormGrid from './apps_form_grid';
import AppsFormHeader from './apps_form_header';
import CollapsibleSection from './collapsible_section';

import './apps_form_component.scss';

// Default time interval for DateTime fields in minutes
const DEFAULT_TIME_INTERVAL_MINUTES = 60;

export type AppsFormProps = {
    form: AppForm;

    // Channel this form belongs to, used by action buttons so their request targets the
    // form's channel rather than whichever channel the user is currently viewing.
    channelId?: string;
    timezone?: string;
    isEmbedded?: boolean;

    // When this changes and the form has refresh_on_return set, the form is re-fetched
    // from its source with the current values.
    refreshNonce?: number;

    // Hides the modal (and its backdrop) without unmounting it, e.g. while a child
    // dialog is open on top, so dialogs don't visually stack and state is kept.
    hidden?: boolean;
    onExited: () => void;
    onHide?: () => void;
    actions: {
        submit: (submission: {values: AppFormValues}) => Promise<DoAppCallResult<FormResponseData>>;
        performLookupCall: (field: AppField, values: AppFormValues, userInput: string) => Promise<DoAppCallResult<AppLookupResponse>>;
        refreshOnSelect: (field: AppField, values: AppFormValues) => Promise<DoAppCallResult<FormResponseData>>;
        refreshForm?: (values: AppFormValues) => Promise<DoAppCallResult<FormResponseData>>;
    };
};

export type Props = AppsFormProps & WrappedComponentProps<'intl'>;

export type State = {
    show: boolean;
    values: AppFormValues;
    formError: string | null;
    fieldErrors: {[name: string]: React.ReactNode};
    loading: boolean;
    submitting: string | null;
    form: AppForm;
    isInteracting: boolean;

    // Names of fields with an upload in progress. Submit is blocked while non-empty.
    // Tracked per-field (not a single boolean) so concurrent uploads in different file
    // fields don't clobber each other's pending state.
    uploadingFields: Set<string>;
};

// Helper function to validate date format and warn if datetime format is used
const validateDateFieldValue = (fieldName: string, valueType: string, value: string): {warning: string; datePortion: string} | null => {
    if (!value) {
        return null;
    }

    // First handle relative dates
    const resolved = resolveRelativeDate(value);

    // Check if the resolved value is a datetime format being used for a date field
    if (resolved.includes('T') && resolved.match(/^\d{4}-\d{2}-\d{2}T/)) {
        // Extract date portion to show what will actually be used
        const datePortion = resolved.split('T')[0];
        return {
            warning: `Field "${fieldName}": ${valueType} received datetime format "${resolved}", only date portion "${datePortion}" will be used. Consider using date format instead`,
            datePortion,
        };
    }

    return null;
};

const validateAppField = (field: AppField): string[] => {
    const errors: string[] = [];

    // Resolve effective datetime values
    const effectiveTimeInterval = field.datetime_config?.time_interval;
    const effectiveMinDate = field.datetime_config?.min_date;
    const effectiveMaxDate = field.datetime_config?.max_date;

    // Validate time_interval for datetime fields (no mutation)
    if (field.type === AppFieldTypes.DATETIME && effectiveTimeInterval !== undefined) {
        if (typeof effectiveTimeInterval !== 'number' || effectiveTimeInterval <= 0 || effectiveTimeInterval > 1440) {
            errors.push(`Field "${field.name}": time_interval must be a positive number between 1 and 1440 minutes`);
        } else if (1440 % effectiveTimeInterval !== 0) {
            errors.push(
                `Field "${field.name}": time_interval must be a divisor of 1440 (24 hours * 60 minutes) to create valid time intervals, got ${effectiveTimeInterval}`,
            );
        }
    }

    // Validate min_date and max_date for date/datetime fields (no mutation)
    if (field.type === AppFieldTypes.DATE || field.type === AppFieldTypes.DATETIME) {
        if (effectiveMinDate) {
            const result = validateDateFieldValue(field.name, 'min_date', effectiveMinDate);
            if (result) {
                errors.push(result.warning);
            }

            const moment = stringToMoment(effectiveMinDate);
            if (!moment) {
                errors.push(`Field "${field.name}": min_date "${effectiveMinDate}" is not a valid date format`);
            }
        }

        if (effectiveMaxDate) {
            const result = validateDateFieldValue(field.name, 'max_date', effectiveMaxDate);
            if (result) {
                errors.push(result.warning);
            }
            const moment = stringToMoment(effectiveMaxDate);
            if (!moment) {
                errors.push(`Field "${field.name}": max_date "${effectiveMaxDate}" is not a valid date format`);
            }
        }

        // Validate that min_date < max_date if both are present
        if (effectiveMinDate && effectiveMaxDate) {
            const minMoment = stringToMoment(effectiveMinDate);
            const maxMoment = stringToMoment(effectiveMaxDate);

            if (minMoment && maxMoment && minMoment.isAfter(maxMoment)) {
                errors.push(`Field "${field.name}": min_date cannot be after max_date`);
            }
        }

        // Validate default value format for date fields (no mutation)
        if (field.type === AppFieldTypes.DATE && field.value && typeof field.value === 'string') {
            const result = validateDateFieldValue(field.name, 'default value', field.value);
            if (result) {
                errors.push(result.warning);
            }
        }
    }

    return errors;
};

// Helper function to get safe date value without mutating original
const getSafeDateValue = (dateString: string): string => {
    const resolved = resolveRelativeDate(dateString);
    if (resolved.includes('T') && resolved.match(/^\d{4}-\d{2}-\d{2}T/)) {
        return resolved.split('T')[0]; // Extract date portion
    }
    return resolved;
};

// Create sanitized copy of field for safe usage
const createSanitizedField = (field: AppField): AppField => {
    const sanitized = {...field};

    // Resolve effective datetime values
    const effectiveInterval = field.datetime_config?.time_interval;
    const effectiveMin = field.datetime_config?.min_date;
    const effectiveMax = field.datetime_config?.max_date;

    // Sanitize time_interval for datetime fields
    if (field.type === AppFieldTypes.DATETIME && effectiveInterval !== undefined) {
        const interval = effectiveInterval;
        const sanitizedInterval =
            typeof interval !== 'number' || interval <= 0 || interval > 1440 || 1440 % interval !== 0 ? DEFAULT_TIME_INTERVAL_MINUTES : interval;
        if (sanitized.datetime_config) {
            sanitized.datetime_config = {...sanitized.datetime_config, time_interval: sanitizedInterval};
        }
    }

    // Sanitize date values for date fields only — datetime fields need the full pattern preserved
    if (field.type === AppFieldTypes.DATE) {
        if (effectiveMin) {
            const safeMin = getSafeDateValue(effectiveMin);
            if (sanitized.datetime_config) {
                sanitized.datetime_config = {...sanitized.datetime_config, min_date: safeMin};
            }
        }
        if (effectiveMax) {
            const safeMax = getSafeDateValue(effectiveMax);
            if (sanitized.datetime_config) {
                sanitized.datetime_config = {...sanitized.datetime_config, max_date: safeMax};
            }
        }
        if (field.type === AppFieldTypes.DATE && field.value && typeof field.value === 'string') {
            sanitized.value = getSafeDateValue(field.value);
        }
    }

    return sanitized;
};

const initFormValues = (form: AppForm, timezone?: string): AppFormValues => {
    const values: AppFormValues = {};
    if (form && form.fields) {
        // Seed from leaf fields only; collapsible containers have no value.
        const leafFields = flattenFields(form.fields);

        // Validate all fields first and log any validation errors (no mutations)
        const allErrors: string[] = [];
        leafFields.forEach((f) => {
            const fieldErrors = validateAppField(f);
            allErrors.push(...fieldErrors);
        });

        if (allErrors.length > 0) {
            // These validations are not enforced, logging only.
            // eslint-disable-next-line no-console
            console.warn('AppForm field validation errors:', allErrors);
        }

        // Work with sanitized copies for safe usage
        leafFields.forEach((originalField) => {
            if (originalField.type === AppFieldTypes.ACTION_BUTTON || originalField.type === AppFieldTypes.PREVIEW) {
                return;
            }
            const field = createSanitizedField(originalField);

            let defaultValue: AppFormValue = null;
            if (field.type === AppFieldTypes.BOOL) {
                defaultValue = false;
            } else if (field.type === AppFieldTypes.DATETIME && field.is_required && !field.value) {
                // Set default to current time for required datetime fields
                const currentTime = timezone ? moment.tz(timezone) : moment();

                // Use sanitized time_interval (guaranteed to be valid)
                const timePickerInterval = field.datetime_config?.time_interval ?? DEFAULT_TIME_INTERVAL_MINUTES;

                // Round up to next time interval
                const minutesMod = currentTime.minutes() % timePickerInterval;
                let defaultMoment =
                    minutesMod === 0
                        ? currentTime.clone().seconds(0).milliseconds(0)
                        : currentTime
                              .clone()
                              .add(timePickerInterval - minutesMod, 'minutes')
                              .seconds(0)
                              .milliseconds(0);

                // Clamp default to min_date/max_date bounds
                const effectiveMin = field.datetime_config?.min_date;
                const effectiveMax = field.datetime_config?.max_date;
                const minMoment = effectiveMin ? stringToMoment(effectiveMin, timezone) : null;
                const maxMoment = effectiveMax ? stringToMoment(effectiveMax, timezone) : null;
                if (minMoment && defaultMoment.isBefore(minMoment)) {
                    defaultMoment = minMoment.clone();
                }
                if (maxMoment && defaultMoment.isAfter(maxMoment)) {
                    defaultMoment = maxMoment.clone();
                }

                defaultValue = momentToString(defaultMoment, true);
            }

            values[field.name] = field.value || defaultValue;
        });
    }

    return values;
};

// Returns the value the user entered for a field, adapted to the refreshed version of
// that field, or undefined when it no longer fits: the field changed type, or the
// options the user picked were removed. Matrix selections are filtered against the
// refreshed rows and columns instead of options.
const keepUserValue = (field: AppField, previousField: AppField | undefined, value: AppFormValue): AppFormValue | undefined => {
    if (previousField && previousField.type !== field.type) {
        return undefined;
    }

    const optionValues = new Set((field.options || []).map((option) => option.value));
    const hasOption = (v: string | AppSelectOption) => optionValues.has(typeof v === 'string' ? v : v.value);

    switch (field.type) {
        case AppFieldTypes.STATIC_SELECT:
        case AppFieldTypes.RADIO:
        case AppFieldTypes.CHECKBOX_GROUP:
            if (Array.isArray(value)) {
                return (value as Array<string | AppSelectOption>).filter(hasOption) as AppFormValue;
            }
            if (typeof value === 'string' || (value && typeof value === 'object')) {
                return hasOption(value) ? value : undefined;
            }
            return value;
        case AppFieldTypes.CHECKBOX_MATRIX: {
            const rowValues = new Set((field.matrix_config?.rows || []).map((row) => row.value));
            const columnValues = new Set((field.matrix_config?.columns || []).map((column) => column.value));
            const singlePerRow = field.matrix_config?.row_selection === 'single';
            const kept = new Map<string, Set<string>>();
            const entries = (value as unknown[]).filter((entry): entry is string => typeof entry === 'string');
            parseMatrixValue(entries).forEach((columns, rowValue) => {
                if (!rowValues.has(rowValue)) {
                    return;
                }
                const keptColumns = Array.from(columns).filter((column) => columnValues.has(column));

                // A single-select row can't hold several columns, and picking one would be a
                // guess, so drop the row.
                if (singlePerRow && keptColumns.length > 1) {
                    return;
                }
                kept.set(rowValue, new Set(keptColumns));
            });
            return encodeMatrixValue(kept);
        }
        default:
            return value;
    }
};

const hiddenStyle: React.CSSProperties = {display: 'none'};

export class AppsForm extends React.PureComponent<Props, State> {
    // Cache sanitized fields to preserve object identity across renders.
    // Without this, createSanitizedField() returns a new object every render,
    // causing AppsFormSelectField to remount its AsyncSelect (via refreshNonce),
    // which re-triggers dynamic select lookups on every keystroke in any field.
    private sanitizedFieldCache = new Map<AppField, AppField>();
    private flattenedFields: AppField[];

    // Latest value the user entered for each field, re-applied after refreshForm so
    // a refreshed form keeps user input (including edits made while the refresh was
    // in flight) but still picks up new server values for fields the user never touched.
    private userValues: AppFormValues = {};
    private refreshSeq = 0;
    private unmounted = false;

    constructor(props: Props) {
        super(props);

        const {form, timezone} = props;
        const values = initFormValues(form, timezone);

        this.flattenedFields = flattenFields(form.fields);

        this.state = {
            loading: false,
            show: true,
            values,
            formError: null,
            fieldErrors: {},
            submitting: null,
            form,
            isInteracting: false,
            uploadingFields: new Set(),
        };
    }

    static getDerivedStateFromProps(nextProps: Props, prevState: State) {
        if (nextProps.form !== prevState.form) {
            const values = {
                ...prevState.values,
                ...initFormValues(nextProps.form, nextProps.timezone),
            };

            return {
                values,
                form: nextProps.form,
            };
        }

        return null;
    }

    componentDidUpdate(prevProps: Props) {
        if (prevProps.form !== this.props.form) {
            this.sanitizedFieldCache.clear();
            this.flattenedFields = flattenFields(this.props.form.fields);
        }

        // form is the container's current form, so a discarded refresh response can't
        // turn this on or off.
        if (this.props.refreshNonce && prevProps.refreshNonce !== this.props.refreshNonce && this.props.form.refresh_on_return) {
            this.refreshForm();
        }
    }

    componentWillUnmount() {
        this.unmounted = true;
    }

    // Element ids are left off while this dialog is hidden under a child dialog, so ids
    // such as appsModalLabel (used by aria-labelledby) resolve to the visible dialog.
    elementId = (id: string) => (this.props.hidden ? undefined : id);

    refreshForm = async () => {
        if (!this.props.actions.refreshForm) {
            return;
        }

        const seq = ++this.refreshSeq;
        const isCurrent = () => !this.unmounted && seq === this.refreshSeq;

        // The container may swap in the refreshed form before this resolves, so keep the
        // current fields to compare against.
        const previousFields = new Map(this.flattenedFields.map((field) => [field.name, field]));

        this.setState({loading: true, formError: null});
        let res: DoAppCallResult<FormResponseData>;
        try {
            res = await this.props.actions.refreshForm(this.state.values);
        } catch (error) {
            if (isCurrent()) {
                this.setState({loading: false, formError: error instanceof Error ? error.message : String(error)});
            }
            return;
        }

        // A newer refresh was started, or the dialog closed while this one was in flight.
        if (!isCurrent()) {
            return;
        }
        this.setState({loading: false});

        // The refreshed form resets fields to their server values; re-apply what the
        // user entered for fields that still exist. Setting form here too keeps
        // getDerivedStateFromProps from re-applying defaults over these values.
        const refreshedForm = res.data?.type === AppCallResponseTypes.FORM ? res.data.form : undefined;
        if (refreshedForm) {
            const values = initFormValues(refreshedForm, this.props.timezone);
            const refreshedFields = flattenFields(refreshedForm.fields);

            // Forget values for fields the refresh removed, so they are not restored if a
            // later refresh brings the field back.
            const refreshedNames = new Set(refreshedFields.map((field) => field.name));
            for (const name of Object.keys(this.userValues)) {
                if (!refreshedNames.has(name)) {
                    delete this.userValues[name];
                }
            }

            refreshedFields.forEach((field) => {
                if (!(field.name in this.userValues) || field.type === AppFieldTypes.ACTION_BUTTON) {
                    return;
                }
                const kept = keepUserValue(field, previousFields.get(field.name), this.userValues[field.name]);

                // Store what was kept, so a selection dropped here is not restored if a
                // later refresh brings its option, row or column back.
                if (kept === undefined) {
                    delete this.userValues[field.name];
                } else {
                    values[field.name] = kept;
                    this.userValues[field.name] = kept;
                }
            });
            this.setState({form: refreshedForm, values});
        }

        if (res.error) {
            const elements = fieldsAsElements(this.flattenedFields);
            this.updateErrors(elements, res.error.data?.errors, res.error.text);
        }
    };

    updateErrors = (elements: DialogElement[], fieldErrors?: {[x: string]: string}, formError?: string): boolean => {
        let hasErrors = false;
        const state = {} as State;

        if (formError) {
            hasErrors = true;
            state.formError = formError;
        }

        if (fieldErrors && Object.keys(fieldErrors).length >= 0) {
            hasErrors = true;
            if (checkIfErrorsMatchElements(fieldErrors, elements)) {
                state.fieldErrors = {};
                for (const [key, value] of Object.entries(fieldErrors)) {
                    state.fieldErrors[key] = <Markdown message={value} />;
                }
            } else if (!state.formError) {
                const field = Object.keys(fieldErrors)[0];
                state.formError = this.props.intl.formatMessage(
                    {
                        id: 'apps.error.responses.unknown_field_error',
                        defaultMessage: 'Received an error for an unknown field. Field name: `{field}`. Error:\n{error}',
                    },
                    {
                        field,
                        error: fieldErrors[field],
                    },
                );
            }
        }

        if (hasErrors) {
            this.setState(state);
        }

        return hasErrors;
    };

    handleSubmit = async (e: React.FormEvent, submitName?: string, value?: string) => {
        e.preventDefault();

        // Block submission while any field has an upload in progress. Submitting now
        // would race the upload's onChange and send the form before the uploaded file
        // IDs have propagated into the values. The submit button is also disabled in
        // this state; this guard covers Enter-key submits.
        if (this.state.uploadingFields.size > 0) {
            return;
        }

        // Copy so the clicked button's value is sent with this submit only and isn't
        // left in state for later submits or refreshes.
        const values = {...this.state.values};
        if (submitName && value !== undefined) {
            values[submitName] = value;
        }

        const fieldErrors: {[name: string]: React.ReactNode} = {};

        const elements = fieldsAsElements(this.flattenedFields);
        elements?.forEach((element) => {
            const error = checkDialogElementForError(
                // TODO: make sure all required values are present in `element`
                element,
                values[element.name],
            );
            if (error) {
                fieldErrors[element.name] = (
                    <FormattedMessage
                        id={error.id}
                        defaultMessage={error.defaultMessage}
                        values={error.values}
                    />
                );
            }
        });

        this.setState({fieldErrors});
        if (Object.keys(fieldErrors).length !== 0) {
            const formError = this.props.intl.formatMessage({
                id: 'apps.error.form.required_fields_empty',
                defaultMessage: 'Please fix all field errors',
            });

            this.setState({formError});
            return;
        }

        const submission = {
            values,
        };

        let submitting = 'submit';
        if (submitName && value !== undefined) {
            submitting = value;
        }

        this.setState({submitting, formError: null});
        const res = await this.props.actions.submit(submission);
        this.setState({submitting: null});

        if (res.error) {
            const errorResponse = res.error;
            const errorMessage = errorResponse.text;
            const hasErrors = this.updateErrors(elements, errorResponse.data?.errors, errorMessage);
            if (!hasErrors) {
                this.handleHide(false);
            }
            return;
        }

        const callResponse = res.data as AppCallResponse<FormResponseData>;

        let hasErrors = false;
        let updatedForm = false;
        switch (callResponse.type) {
            case AppCallResponseTypes.FORM:
                updatedForm = true;

                // The submitted values belong to the previous form; don't re-apply them
                // on a later refresh.
                this.userValues = {};
                break;
            case AppCallResponseTypes.OK:
            case AppCallResponseTypes.NAVIGATE:
                break;
            default:
                hasErrors = true;
                this.updateErrors(
                    [],
                    undefined,
                    this.props.intl.formatMessage(
                        {
                            id: 'apps.error.responses.unknown_type',
                            defaultMessage: 'App response type not supported. Response type: {type}.',
                        },
                        {
                            type: callResponse.type,
                        },
                    ),
                );
        }

        if (!hasErrors && !updatedForm) {
            this.handleHide(true);
        }
    };

    performLookup = async (name: string, userInput: string): Promise<AppSelectOption[]> => {
        const intl = this.props.intl;
        const field = this.flattenedFields.find((f) => f.name === name);
        if (!field) {
            return [];
        }

        const res = await this.props.actions.performLookupCall(field, this.state.values, userInput);
        if (res.error) {
            const errorResponse = res.error;
            const errMsg =
                errorResponse.text ||
                intl.formatMessage({
                    id: 'apps.error.unknown',
                    defaultMessage: 'Unknown error occurred.',
                });
            this.setState({
                fieldErrors: {
                    ...this.state.fieldErrors,
                    [field.name]: errMsg,
                },
            });
            return [];
        }

        const callResp = res.data!;
        switch (callResp.type) {
            case AppCallResponseTypes.OK: {
                let items = callResp.data?.items || [];
                items = items?.filter(filterEmptyOptions);
                return items;
            }
            case AppCallResponseTypes.FORM:
            case AppCallResponseTypes.NAVIGATE: {
                const errMsg = intl.formatMessage(
                    {
                        id: 'apps.error.responses.unexpected_type',
                        defaultMessage: 'App response type was not expected. Response type: {type}',
                    },
                    {
                        type: callResp.type,
                    },
                );
                this.setState({
                    fieldErrors: {
                        ...this.state.fieldErrors,
                        [field.name]: errMsg,
                    },
                });
                return [];
            }
            default: {
                const errMsg = intl.formatMessage(
                    {
                        id: 'apps.error.responses.unknown_type',
                        defaultMessage: 'App response type not supported. Response type: {type}.',
                    },
                    {
                        type: callResp.type,
                    },
                );
                this.setState({
                    fieldErrors: {
                        ...this.state.fieldErrors,
                        [field.name]: errMsg,
                    },
                });
                return [];
            }
        }
    };

    onHide = () => {
        this.props.onHide?.();
        this.handleHide(false);
    };

    handleHide = (submitted = false) => {
        const {form} = this.props;

        if (!submitted && form.submit_on_cancel) {
            // const dialog = {
            //     url,
            //     callback_id: callbackId,
            //     state,
            //     cancelled: true,
            // };

            // this.props.actions.submit(dialog);
        }

        this.setState({show: false});
    };

    onChange = (name: string, value: any) => {
        const field = this.flattenedFields.find((f) => f.name === name);
        if (!field) {
            return;
        }

        const values = {...this.state.values, [name]: value};
        this.userValues[name] = value;

        if (field.refresh) {
            this.setState({loading: true});
            this.props.actions.refreshOnSelect(field, values).then((res) => {
                this.setState({loading: false});
                if (res.error) {
                    const errorResponse = res.error;
                    const errorMsg = errorResponse.text;
                    const errors = errorResponse.data?.errors;
                    const elements = fieldsAsElements(this.flattenedFields);
                    this.updateErrors(elements, errors, errorMsg);
                    return;
                }

                const callResponse = res.data!;
                switch (callResponse.type) {
                    case AppCallResponseTypes.FORM:
                        // The refreshed form replaced the values the user entered (see
                        // getDerivedStateFromProps); don't re-apply them on a later refresh.
                        this.userValues = {};
                        return;
                    case AppCallResponseTypes.OK:
                    case AppCallResponseTypes.NAVIGATE:
                        this.updateErrors(
                            [],
                            undefined,
                            this.props.intl.formatMessage(
                                {
                                    id: 'apps.error.responses.unexpected_type',
                                    defaultMessage: 'App response type was not expected. Response type: {type}',
                                },
                                {
                                    type: callResponse.type,
                                },
                            ),
                        );
                        return;
                    default:
                        this.updateErrors(
                            [],
                            undefined,
                            this.props.intl.formatMessage(
                                {
                                    id: 'apps.error.responses.unknown_type',
                                    defaultMessage: 'App response type not supported. Response type: {type}.',
                                },
                                {
                                    type: callResponse.type,
                                },
                            ),
                        );
                }
            });
        }

        this.setState({values});
    };

    setIsInteracting = (isInteracting: boolean) => {
        this.setState({isInteracting});
    };

    // Track per-field upload state. Returning null from the updater when membership is
    // unchanged avoids a re-render (and a feedback loop with the field's effect).
    setFieldUploading = (fieldName: string, uploading: boolean) => {
        this.setState((prev) => {
            if (uploading === prev.uploadingFields.has(fieldName)) {
                return null;
            }
            const uploadingFields = new Set(prev.uploadingFields);
            if (uploading) {
                uploadingFields.add(fieldName);
            } else {
                uploadingFields.delete(fieldName);
            }
            return {uploadingFields};
        });
    };

    hasDateTimeFields = (): boolean => {
        return flattenFields(this.props.form.fields).some((field) => field.type === AppFieldTypes.DATE || field.type === AppFieldTypes.DATETIME);
    };

    renderModal() {
        const {fields, header, size} = this.props.form;
        const loading = Boolean(this.state.loading);
        const bodyClass = loading ? 'apps-form-modal-body-loading' : 'apps-form-modal-body-loaded';
        const bodyClassNames = 'apps-form-modal-body-common ' + bodyClass;

        // Width tier. An absent size keeps the historical width, so every
        // dialog that predates the field renders exactly as before. The form is
        // replaced wholesale on a refresh, so an integration that changes size
        // in a refresh response resizes the modal that is already open.
        //
        // Both wide tiers get a class of their own rather than borrowing
        // .modal-lg, whose width is set globally for every consumer in the app
        // and at a breakpoint that would leave medium silently equal to small
        // below 992px.
        let sizeClass = '';
        if (size === 'medium') {
            sizeClass = ' apps-form-modal--medium';
        } else if (size === 'large') {
            sizeClass = ' apps-form-modal--large';
        }

        // apps-form-modal-dialog is what the width styles hang off. It is here
        // rather than reusing a11y__modal because that class is on nearly a
        // hundred modals across the app, none of which should pick up a width
        // transition from this form. It is not apps-form-modal, which is
        // already on the outer .modal and is counted once per open dialog.
        const dialogClassName = 'a11y__modal about-modal apps-form-modal-dialog' + sizeClass;
        const hasDateTimeFields = this.hasDateTimeFields();

        return (
            <Modal
                id={this.elementId('appsModal')}
                className='apps-form-modal'
                dialogClassName={dialogClassName}
                enforceFocus={!hasDateTimeFields}
                show={this.state.show}
                style={this.props.hidden ? hiddenStyle : undefined}
                backdropStyle={this.props.hidden ? hiddenStyle : undefined}
                onHide={this.onHide}
                onExited={this.props.onExited}
                backdrop='static'
                role='none'
                aria-labelledby={this.elementId('appsModalLabel')}
            >
                <form
                    onSubmit={this.handleSubmit}
                    autoComplete={'off'}
                >
                    <Modal.Header
                        closeButton={true}
                        style={{borderBottom: flattenFields(fields).length ? '' : '0px'}}
                    >
                        <Modal.Title
                            componentClass='h1'
                            id={this.elementId('appsModalLabel')}
                        >
                            {this.renderHeader()}
                        </Modal.Title>
                    </Modal.Header>
                    {(fields || header) && (
                        <Modal.Body>
                            <Fade in={loading}>
                                <div className={bodyClassNames}>
                                    <LoadingSpinner size='24' />
                                </div>
                            </Fade>
                            {this.renderBody()}
                        </Modal.Body>
                    )}
                    <Modal.Footer>{this.renderFooter()}</Modal.Footer>
                </form>
            </Modal>
        );
    }

    renderEmbedded() {
        const {fields, header} = this.props.form;

        return (
            <form onSubmit={this.handleSubmit}>
                <div>{this.renderHeader()}</div>
                {(fields || header) && <div>{this.renderBody()}</div>}
                <div>{this.renderFooter()}</div>
            </form>
        );
    }

    renderHeader() {
        const {title, icon} = this.props.form;

        let iconComponent;
        if (icon) {
            iconComponent = (
                <img
                    id={this.elementId('appsModalIconUrl')}
                    alt={'modal title icon'}
                    className='more-modal__image'
                    style={{marginRight: '12px'}}
                    width='36'
                    height='36'
                    src={icon}
                />
            );
        }

        return (
            <>
                {iconComponent}
                {title}
            </>
        );
    }

    // Collapsible children go through this helper so they share state.values/fieldErrors.
    // depth tracks the collapsible nesting level (0 = top level) for indentation.
    renderField = (originalField: AppField, autoFocus: boolean, depth = 0) => {
        const {isEmbedded} = this.props;

        if (originalField.type === AppFieldTypes.COLLAPSIBLE) {
            const config = originalField.collapsible_config;
            const label = originalField.label || originalField.name;

            // A grid container is still an ordinary collapsible: it keeps its
            // heading, its caret and its border, and only the arrangement of
            // its children changes. Laying the grid out inside the same section
            // the stacked renderer uses is what keeps `collapsed`, `borderless`
            // and `display_name` meaning the same thing whichever layout an
            // integration picks.
            const children =
                config?.layout === AppFieldLayouts.GRID ? (
                    <AppsFormGrid
                        field={originalField}
                        label={label}
                        excludeName={this.props.form.submit_buttons}
                        renderCell={(cell, cellAutoFocus) => this.renderField(cell, autoFocus && cellAutoFocus, depth + 1)}
                    />
                ) : (
                    (config?.fields || [])
                        .filter((f) => f.name !== this.props.form.submit_buttons)
                        .map((child, i) => this.renderField(child, autoFocus && i === 0, depth + 1))
                );

            return (
                <CollapsibleSection
                    key={originalField.name}
                    label={label}
                    expanded={config?.expanded ?? true}
                    bordered={config?.bordered ?? true}
                    depth={depth}
                >
                    {children}
                </CollapsibleSection>
            );
        }

        // Use cached sanitized field to preserve object identity across renders.
        // This prevents AsyncSelect remounts that trigger spurious lookup calls.
        let field = this.sanitizedFieldCache.get(originalField);
        if (!field) {
            field = createSanitizedField(originalField);
            this.sanitizedFieldCache.set(originalField, field);
        }

        return (
            <AppsFormField
                field={field}
                key={field.name}
                autoFocus={autoFocus}
                channelId={this.props.channelId}
                name={field.name}
                errorText={this.state.fieldErrors[field.name]}
                value={this.state.values[field.name]}
                performLookup={this.performLookup}
                onChange={this.onChange}
                setIsInteracting={this.setIsInteracting}
                setFieldUploading={this.setFieldUploading}
                listComponent={isEmbedded ? SuggestionList : ModalSuggestionList}
            />
        );
    };

    renderElements() {
        const {form} = this.props;

        const {fields} = form;
        if (!fields) {
            return null;
        }

        return fields
            .filter((f) => f.name !== form.submit_buttons)
            .map((field, index) => {
                return this.renderField(field, index === 0);
            });
    }

    renderBody() {
        const {fields, header} = this.props.form;

        return (
            (fields || header) && (
                <>
                    {header && <AppsFormHeader value={header} />}
                    {this.renderElements()}
                </>
            )
        );
    }

    renderFooter() {
        const {fields, submit_label: submitLabel} = this.props.form;

        const submitText: React.ReactNode = submitLabel || (
            <FormattedMessage
                id='interactive_dialog.submit'
                defaultMessage='Submit'
            />
        );

        let submitButtons = [
            <SpinnerButton
                id={this.elementId('appsModalSubmit')}
                key='submit'
                type='submit'
                autoFocus={flattenFields(fields).length === 0}
                spinning={Boolean(this.state.submitting)}
                disabled={this.state.uploadingFields.size > 0}
                spinningText={defineMessage({
                    id: 'interactive_dialog.submitting',
                    defaultMessage: 'Submitting...',
                })}
            >
                {submitText}
            </SpinnerButton>,
        ];

        if (this.props.form.submit_buttons) {
            const field = flattenFields(fields).find((f) => f.name === this.props.form.submit_buttons);
            if (field) {
                const buttons = field.options?.map((o) => (
                    <SpinnerButton
                        id={this.elementId('appsModalSubmit' + o.value)}
                        key={o.value}
                        type='submit'
                        spinning={this.state.submitting === o.value}
                        disabled={this.state.uploadingFields.size > 0}
                        spinningText={o.label}
                        onClick={(e: React.MouseEvent) => this.handleSubmit(e, field.name, o.value)}
                    >
                        {o.label}
                    </SpinnerButton>
                ));
                if (buttons) {
                    submitButtons = buttons;
                }
            }
        }

        return (
            <div className='apps-form-footer'>
                {this.state.formError && (
                    <div className='apps-form-footer__error'>
                        <div className='error-text'>
                            <Markdown message={this.state.formError} />
                        </div>
                    </div>
                )}
                <div className='apps-form-footer__buttons'>
                    <Button
                        id={this.elementId('appsModalCancel')}
                        type='button'
                        emphasis='tertiary'
                        onClick={this.onHide}
                    >
                        <FormattedMessage
                            id='interactive_dialog.cancel'
                            defaultMessage='Cancel'
                        />
                    </Button>
                    {submitButtons}
                </div>
            </div>
        );
    }

    render() {
        return this.props.isEmbedded ? this.renderEmbedded() : this.renderModal();
    }
}

// Returns all leaf fields, expanding collapsible sections.
function flattenFields(fields?: AppField[]): AppField[] {
    return flattenCollapsible(
        fields || [],
        (field) => field.type === AppFieldTypes.COLLAPSIBLE,
        (field) => field.collapsible_config?.fields,
    );
}

function fieldsAsElements(fields?: AppField[]): DialogElement[] {
    return fields
        ?.filter((f) => f.type !== AppFieldTypes.ACTION_BUTTON)
        .map((f) => ({
            name: f.name,
            type: f.type,
            subtype: f.subtype,
            optional: !f.is_required,
            datetime_config: f.datetime_config,
            options: f.options?.map((opt) => ({text: opt.label, value: opt.value})),
            matrix_config: f.matrix_config
                ? {
                      rows: f.matrix_config.rows?.map((row) => ({text: row.label, value: row.value})),
                      columns: f.matrix_config.columns?.map((col) => ({text: col.label, value: col.value})),
                      row_selection: f.matrix_config.row_selection,
                  }
                : undefined,
            label_position: f.label_position,
        })) as DialogElement[];
}

export default injectIntl(AppsForm);
