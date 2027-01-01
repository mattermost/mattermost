// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useCallback, useMemo, type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import type {AccessControlTestResult, AccessControlVisualAST} from '@mattermost/types/access_control';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import {CHANNEL_ATTRIBUTES_OBJECT_TYPE, SESSION_ATTRIBUTES_OBJECT_TYPE, isSessionAttributeField} from '@mattermost/types/properties_user';

import type {ActionResult} from 'mattermost-redux/types/actions';

import {CPA_FIELD_NAME_PATTERN, getUserPropertyFieldLabel} from 'utils/properties';

import AttributeSelectorMenu from './attribute_selector_menu';
import type {TargetSection} from './channel_attribute_target';
import OperatorSelectorMenu from './operator_selector_menu';
import {partyLabelMessages} from './selected_target_label';
import type {TableRow} from './value_selector_menu';
import ValueSelectorMenu from './value_selector_menu';

import CELHelpModal from '../../modals/cel_help/cel_help_modal';
import type {Party, TargetParty} from '../recipient';
import {operatorSupportsPersonTarget, parsePersonPath, personPathFor, personTargetReasonMessages, personTargetUnavailableReason, recipientChannelMixMessages, recipientFields} from '../recipient';
import {AddAttributeButton, TestButton, TestResults, HelpText, OPERATOR_CONFIG, OPERATOR_LABELS, OperatorLabel, isMultiValueOperator, isMultiselectOperator, isGraphOperator, isRankOperator, isNativeMethodOperator, isFieldAdvertisedOperator, graphOptionOwner, operatorSupportsChannelTarget, celPathFor, excludeHiddenNativeFields, isNativeField, isNativeBooleanField, hasControlledAttributeValues, allowedOperatorLabelsForField, defaultOperatorForField, isValidYoungerThanDaysValue, valuePlaceholderForOperator, RESOURCE_ATTRIBUTES_PREFIX, VISUAL_AST_ATTRIBUTE_VALUE_TYPE, SESSION_ATTRIBUTE_CEL_PREFIX, USER_ATTRIBUTE_CEL_PREFIX} from '../shared';

import './table_editor.scss';

export function celStringLiteral(val: string): string {
    return '"' + val.replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
}

export function rowToCEL(row: TableRow): string {
    const isNative = row.isNative === true;
    const isSession = row.attribute_object_type === SESSION_ATTRIBUTES_OBJECT_TYPE;

    // Session attributes live under `user.session.<name>`; native attributes
    // under `user.<name>`; everything else is a custom profile attribute at
    // `user.attributes.<name>`. A recipient's row reads the same attributes
    // under `context.other_user`.
    let attributeExpr;
    if (isSession) {
        attributeExpr = `${SESSION_ATTRIBUTE_CEL_PREFIX}${row.attribute}`;
    } else if (row.party === 'recipient') {
        attributeExpr = personPathFor(row.attribute, isNative, 'recipient');
    } else {
        attributeExpr = celPathFor(row.attribute, isNative);
    }

    // The other person's attribute on the right: a user's attribute compared
    // with the recipient's, or the other way round. "is one of" tests a scalar
    // in the other person's multiselect; the list operators are member calls.
    if (row.targetAttribute && (row.targetParty === 'recipient' || row.targetParty === 'user')) {
        const targetExpr = personPathFor(row.targetAttribute, row.targetIsNative === true, row.targetParty);
        if (row.operator === OperatorLabel.IN) {
            return `${attributeExpr} in ${targetExpr}`;
        }
        if (row.operator === OperatorLabel.HAS_ANY_OF || row.operator === OperatorLabel.HAS_ALL_OF) {
            const fn = row.operator === OperatorLabel.HAS_ALL_OF ? 'hasAllOf' : 'hasAnyOf';
            return `${attributeExpr}.${fn}(${targetExpr})`;
        }
        if (isGraphOperator(row.operator)) {
            return `${attributeExpr}.${row.operator}(${targetExpr})`;
        }
        const personConfig = OPERATOR_CONFIG[row.operator];
        if (personConfig?.type === 'comparison') {
            return `${attributeExpr} ${personConfig.celOp} ${targetExpr}`;
        }
    }

    // A fully-masked row has no visible values on the client side.  Emit a
    // placeholder "in []" expression so the backend merge can locate this
    // condition by attribute and re-inject the hidden values before persisting.
    // Without this guard the condition would be filtered out by updateExpression,
    // the empty expression would be sent to the server, and buildCELFromConditions
    // would return "true" — making the policy wide-open (security regression).
    // A graph predicate is excluded: the server pairs a stored condition with the
    // submitted one by operator and call shape, so an `in []` placeholder does not
    // match a stored `coversAll(...)` and the save is refused. The graph branch
    // below emits `coversAll([])`, which does match — an empty target list is the
    // placeholder for a predicate, exactly as an empty `in` list is for the rest.
    if (row.hasMaskedValues && row.values.length === 0 && !row.targetAttribute && !isGraphOperator(row.operator)) {
        return `${attributeExpr} in []`;
    }

    // A graph hierarchy predicate is a member call on the user's graph attribute
    // whose one argument is either a list of option names or the accessed
    // channel's graph attribute. Neither shape fits OPERATOR_CONFIG, so the
    // predicate is recognized from the operator alone, before config is read.
    // Exact membership on a graph attribute is not here: it stays on the list
    // operators below, which lower to a chain of `in` tests for literal options.
    if (isGraphOperator(row.operator)) {
        if (row.targetAttribute) {
            return `${attributeExpr}.${row.operator}(resource.attributes.${row.targetAttribute})`;
        }
        const targets = row.values.map((val: string) => celStringLiteral(val)).join(', ');
        return `${attributeExpr}.${row.operator}([${targets}])`;
    }

    const config = OPERATOR_CONFIG[row.operator];

    // Right-hand side is the accessed channel's attribute, not a literal:
    // user.attributes.X <op> resource.attributes.Y — see operatorSupportsChannelTarget.
    // The literal-value forms below still apply when the row has no
    // targetAttribute, or when the operator cannot carry one.
    if (row.targetAttribute && operatorSupportsChannelTarget(row.operator)) {
        if (config?.type === 'comparison') {
            return `${attributeExpr} ${config.celOp} resource.attributes.${row.targetAttribute}`;
        }

        // What is left is a list-vs-list comparison (multiselect or graph), stored
        // verbatim as a member-function call the engine holds as-is.
        const fn = row.operator === OperatorLabel.HAS_ALL_OF ? 'hasAllOf' : 'hasAnyOf';
        return `${attributeExpr}.${fn}(resource.attributes.${row.targetAttribute})`;
    }

    // native_method (e.g. youngerThanDays) takes an unquoted integer argument.
    // A valid non-negative integer is normalized (stripping leading zeros);
    // anything else is emitted verbatim so the invalid rule surfaces an error on
    // save rather than being silently coerced to a different value (e.g. 0).
    if (config?.type === 'native_method') {
        const raw = (row.values.length > 0 ? row.values[0] : '').trim();
        const arg = isValidYoungerThanDaysValue(raw) ? String(parseInt(raw, 10)) : raw;
        return `${attributeExpr}.${config.celOp}(${arg})`;
    }

    // Native boolean attributes compare against an unquoted true/false literal.
    if (row.isBoolean && config?.type === 'comparison') {
        const value = row.values.length > 0 ? row.values[0] : 'false';
        return `${attributeExpr} ${config.celOp} ${value}`;
    }

    if (!config) {
        if (row.attribute_type === 'multiselect') {
            return row.values.map((val: string) => `${celStringLiteral(val)} in ${attributeExpr}`).join(' && ');
        }
        const valuesStr = row.values.map((val: string) => celStringLiteral(val)).join(', ');
        return `${attributeExpr} in [${valuesStr}]`;
    }

    if (config.type === 'list') {
        if (row.operator === OperatorLabel.HAS_ANY_OF) {
            const parts = row.values.map((val: string) => `${celStringLiteral(val)} ${config.celOp} ${attributeExpr}`);
            const orExpr = parts.join(' || ');
            return parts.length > 1 ? `(${orExpr})` : orExpr;
        }
        if (row.operator === OperatorLabel.HAS_ALL_OF) {
            return row.values.map((val: string) => `${celStringLiteral(val)} ${config.celOp} ${attributeExpr}`).join(' && ');
        }

        if (row.attribute_type === 'multiselect') {
            return row.values.map((val: string) => `${celStringLiteral(val)} ${config.celOp} ${attributeExpr}`).join(' && ');
        }
        const valuesStr = row.values.map((val: string) => celStringLiteral(val)).join(', ');
        return `${attributeExpr} ${config.celOp} [${valuesStr}]`;
    }

    const value = row.values.length > 0 ? row.values[0] : '';

    if (config.type === 'comparison') {
        return `${attributeExpr} ${config.celOp} ${celStringLiteral(value)}`;
    }

    return `${attributeExpr}.${config.celOp}(${celStringLiteral(value)})`;
}

// A row that forms part of the expression is only valid if its value satisfies
// the operator's requirements. Today this only constrains native methods such
// as youngerThanDays, whose argument must be a non-negative integer.
export function isRowValueValid(row: TableRow): boolean {
    const config = OPERATOR_CONFIG[row.operator];
    if (config?.type === 'native_method') {
        return isValidYoungerThanDaysValue(row.values.length > 0 ? row.values[0] : '');
    }
    return true;
}

export interface TableEditorProps {
    value: string;
    onChange: (value: string) => void;
    onValidate?: (isValid: boolean) => void;
    disabled?: boolean;
    userAttributes: UserPropertyField[];
    enableUserManagedAttributes: boolean;
    onParseError: (error: string) => void;
    channelId?: string;
    teamId?: string;
    actions: {
        getVisualAST: (expr: string) => Promise<ActionResult>;

        /** Overrides the searchUsersForExpression thunk backing the built-in TestResultsModal.
         *  Receives the test modal's chosen channel id as the trailing arg. */
        searchUsers?: (expression: string, term: string, after: string, limit: number, channelId?: string) => Promise<ActionResult<AccessControlTestResult>>;
    };

    // Props for user self-exclusion detection
    isSystemAdmin?: boolean;
    validateExpressionAgainstRequester?: (expression: string) => Promise<ActionResult<{requester_matches: boolean}>>;

    /**
     * When provided, the built-in TestResultsModal is suppressed and the
     * Test access rule button forwards its click to the parent. The parent
     * is responsible for rendering its own results modal — used by the
     * permission-rule editor so its dual-lane simulation modal can replace
     * the legacy expression-only one without changing the button's layout.
     */
    onTestClick?: () => void;

    /** Force the test button into the disabled state (overrides default). */
    testButtonDisabled?: boolean;

    /** Tooltip shown when the test button is disabled, in place of the
     *  built-in reason. Useful for explaining why simulation is unavailable. */
    testButtonTooltip?: string;

    /** Optional label override for the test button. Lets the
     *  permission-rule editor render "Simulate rules" instead of the
     *  default "Test access rule" copy. */
    testButtonLabel?: React.ReactNode;

    // Callback to notify parent when masked state changes (for CEL editor integration)
    onMaskedStateChange?: (hasMasked: boolean) => void;

    /** Names of native (built-in) user attributes to omit from the attribute
     *  picker and from the Add-row default. Rows that already reference one
     *  still render with its label, operators and values. */
    hiddenPickerAttributeNames?: string[];

    /** Replaces the default help text under the table. Rendered as Markdown. */
    helpText?: string;

    /** Replaces the default message shown when the table has no rows. */
    emptyStateText?: string;

    /** Offers the recipient's attributes (context.other_user): on the left in a
     *  "Recipient" submenu, and on the right as comparison targets. Only for
     *  direct and group message permission policies. */
    enableRecipientAttributes?: boolean;

    /** Why the recipient's attributes can't be used, such as a channel
     *  permission on the policy. They are listed as not available instead. */
    recipientUnavailableReason?: string;

    /** Why channel attributes can't be used, such as a direct and group
     *  message permission on the policy. They are listed as not available. */
    channelAttributesUnavailableReason?: string;
}

// Finds the first available (non-disabled) attribute from a list of user attributes.
// An attribute is considered available if it doesn't have spaces in its NAME (the CEL identifier —
// not the display_name). New CPA fields cannot have spaces in name
// so hasSpaces only fires for grandfathered legacy fields.
// An attribute is considered "safe" (synced from LDAP/SAML, admin-managed, plugin-managed (protected), OR enableUserManagedAttributes is true).
export const findFirstAvailableAttributeFromList = (
    userAttributes: UserPropertyField[],
    enableUserManagedAttributes: boolean,
): UserPropertyField | undefined => {
    return userAttributes.find((attr) => {
        const isValidCELIdentifier = CPA_FIELD_NAME_PATTERN.test(attr.name);

        // Mirror AttributeSelectorMenu: session attributes are always
        // selectable, so a session-only attribute set must yield a usable
        // default instead of failing rule creation.
        const allowed = isSessionAttributeField(attr) || isNativeField(attr) || hasControlledAttributeValues(attr) || enableUserManagedAttributes;
        return isValidCELIdentifier && allowed;
    });
};

// Returns the operator a freshly-selected attribute of the given type should
// default to. Ranked attributes default to "is at least" (the canonical
// "Secret or above" clearance comparison); graph attributes to "has each of or
// a parent of", the hierarchy test the type exists for — the holder is at or
// above every option the rule names.
const defaultOperatorForType = (type?: string): OperatorLabel => {
    if (type === 'multiselect') {
        return OperatorLabel.HAS_ANY_OF;
    }
    if (type === 'rank') {
        return OperatorLabel.IS_AT_LEAST;
    }
    if (type === 'graph') {
        return OperatorLabel.COVERS_ALL;
    }
    return OperatorLabel.IS;
};

// Whether an operator is valid for an attribute of the given type. Mirrors the
// per-type operator sets shown by OperatorSelectorMenu.
export const isOperatorValidForType = (op: string, type?: string): boolean => {
    if (type === 'multiselect') {
        return isMultiselectOperator(op);
    }
    if (type === 'rank') {
        return isRankOperator(op) || op === OperatorLabel.IS_NOT;
    }
    if (type === 'graph') {
        // The hierarchy predicates, plus the two list operators — on a graph
        // attribute those lower to a chain of `in` tests for literal options,
        // which is the exact, hierarchy-blind membership check. Every other
        // operator is refused when the policy is saved.
        return isGraphOperator(op) || isMultiselectOperator(op);
    }
    return !isMultiselectOperator(op) && !isRankOperator(op) && !isNativeMethodOperator(op) && !isGraphOperator(op) && !isFieldAdvertisedOperator(op);
};

// Parses a CEL (Common Expression Language) string into a structured array of TableRow objects.
// This allows the expression to be displayed and edited in a user-friendly table format.
export const parseExpression = (visualAST: AccessControlVisualAST): TableRow[] => {
    const tableRows: TableRow[] = [];

    if (!visualAST) {
        return tableRows;
    }

    for (const node of visualAST.conditions) {
        let attr: string;
        let attributeObjectType = 'user';
        let isNative = false;
        let party: Party = 'user';

        // Extracts the attribute name, removing the CEL namespace prefix. The
        // two-segment forms (user.attributes.<name>, user.session.<name>) are
        // matched before the single-segment native form (user.<name>). The left
        // side is always the requesting user's attribute; a resource.attributes.*
        // reference only appears on the right (captured below as targetAttribute).
        const recipientPath = parsePersonPath(node.attribute);
        if (recipientPath?.party === 'recipient') {
            // The other participant of a direct or group message.
            attr = recipientPath.name;
            isNative = recipientPath.isNative;
            party = 'recipient';
        } else if (node.attribute.startsWith(USER_ATTRIBUTE_CEL_PREFIX)) {
            attr = node.attribute.slice(USER_ATTRIBUTE_CEL_PREFIX.length);
        } else if (node.attribute.startsWith(SESSION_ATTRIBUTE_CEL_PREFIX)) {
            attr = node.attribute.slice(SESSION_ATTRIBUTE_CEL_PREFIX.length);
            attributeObjectType = SESSION_ATTRIBUTES_OBJECT_TYPE;
        } else if (node.attribute.startsWith('user.') && !node.attribute.slice(5).includes('.')) {
            // Native attributes are single-segment (e.g. user.email); a
            // remaining dot means an unknown multi-segment namespace.
            attr = node.attribute.slice(5); // Length of 'user.'
            isNative = true;
        } else {
            throw new Error(`Unknown attribute: ${node.attribute}`);
        }

        let op = OPERATOR_LABELS[node.operator];
        if (!op) {
            // Fallback for unknown operators, defaulting to 'is' logic
            op = OperatorLabel.IS;
        }

        // OPERATOR_LABELS maps '==' to the generic "is". On a ranked attribute the
        // same operator reads as "is exactly" so it round-trips to the ranked menu.
        if (node.attribute_type === 'rank' && op === OperatorLabel.IS) {
            op = OperatorLabel.IS_EXACTLY;
        }

        // A value_type of "attribute" whose RHS is a resource.attributes.*
        // selector means the condition compares the user attribute to the
        // accessed channel's attribute. Capture the target field; values are
        // unused in that case.
        //
        // Otherwise the visual AST carries typed values: native booleans arrive
        // as JS booleans and youngerThanDays arguments as numbers. Normalize to
        // the string form the table rows store, and remember booleans so
        // rowToCEL re-emits them unquoted.
        let targetAttribute: string | undefined;
        let targetParty: TargetParty | undefined;
        let targetIsNative = false;
        let isBoolean = false;
        let values: string[];
        const personTarget = node.value_type === VISUAL_AST_ATTRIBUTE_VALUE_TYPE && typeof node.value === 'string' ? parsePersonPath(node.value) : undefined;
        if (node.value_type === VISUAL_AST_ATTRIBUTE_VALUE_TYPE &&
            typeof node.value === 'string' &&
            node.value.startsWith(RESOURCE_ATTRIBUTES_PREFIX)) {
            targetAttribute = node.value.slice(RESOURCE_ATTRIBUTES_PREFIX.length);
            values = [];
        } else if (personTarget) {
            // The other person's attribute: the recipient's on a user's row,
            // or the user's on a recipient's.
            targetAttribute = personTarget.name;
            targetParty = personTarget.party;
            targetIsNative = personTarget.isNative;
            values = [];
        } else if (Array.isArray(node.value)) {
            values = node.value.map((v) => String(v));
        } else if (typeof node.value === 'boolean') {
            isBoolean = true;
            values = [String(node.value)];
        } else if (node.value !== null && node.value !== undefined) {
            values = [String(node.value)];
        } else {
            values = [];
        }

        const tableRow: TableRow = {
            attribute: attr,
            attribute_object_type: attributeObjectType,
            operator: op,
            values,
            attribute_type: node.attribute_type,
            hasMaskedValues: node.has_masked_values === true,
        };

        // Only set the native/target flags when they apply so custom-profile-
        // attribute rows keep their original shape.
        if (isNative) {
            tableRow.isNative = true;
        }
        if (isBoolean) {
            tableRow.isBoolean = true;
        }
        if (targetAttribute) {
            tableRow.targetAttribute = targetAttribute;
        }
        if (party === 'recipient') {
            tableRow.party = 'recipient';
        }
        if (targetParty) {
            tableRow.targetParty = targetParty;
        }
        if (targetIsNative) {
            tableRow.targetIsNative = true;
        }

        tableRows.push(tableRow);
    }

    return tableRows;
};

// TableEditor provides a user-friendly table interface for constructing and editing
// CEL (Common Expression Language) expressions based on user attributes.
// It parses incoming CEL expressions into rows and reconstructs the expression upon changes.
// The biggest limitation is that all expressions are ANDed together, so it's not possible to
// have OR logic.
function TableEditor({
    value,
    onChange,
    onValidate,
    disabled = false,
    userAttributes,
    enableUserManagedAttributes,
    onParseError,
    channelId,
    teamId,
    actions,
    isSystemAdmin = false,
    validateExpressionAgainstRequester,
    onTestClick,
    testButtonDisabled = false,
    testButtonTooltip,
    testButtonLabel,
    onMaskedStateChange,
    hiddenPickerAttributeNames,
    helpText,
    emptyStateText,
    enableRecipientAttributes = false,
    recipientUnavailableReason,
    channelAttributesUnavailableReason,
}: TableEditorProps): JSX.Element {
    const {formatMessage} = useIntl();

    const [rows, setRows] = useState<TableRow[]>([]);
    const [showTestResults, setShowTestResults] = useState(false);
    const [showHelpModal, setShowHelpModal] = useState(false);
    const [autoOpenAttributeMenuForRow, setAutoOpenAttributeMenuForRow] = useState<number | null>(null);

    // State for user self-exclusion detection (only applies to non-system-admins)
    const [userWouldBeExcluded, setUserWouldBeExcluded] = useState(false);

    // Derived state: whether any row has masked values
    const hasMaskedRows = useMemo(() => rows.some((r) => r.hasMaskedValues), [rows]);

    // The autocomplete returns both the requesting user's attributes and the
    // accessed channel's (resource) attributes, tagged by object_type. The left
    // picker only ever offers user attributes; channel attributes are offered
    // as comparison targets on the right side (resource.attributes.*).
    const {userFields, resourceAttributes} = useMemo(() => {
        const uf: UserPropertyField[] = [];
        const ra: UserPropertyField[] = [];
        for (const f of userAttributes) {
            if (f.object_type === CHANNEL_ATTRIBUTES_OBJECT_TYPE) {
                ra.push(f);
            } else {
                uf.push(f);
            }
        }
        return {userFields: uf, resourceAttributes: ra};
    }, [userAttributes]);

    // Attributes the picker may offer. Rows on a hidden attribute still resolve
    // against the full userFields (see fieldForRow).
    const pickerFields = useMemo(
        () => excludeHiddenNativeFields(userFields, hiddenPickerAttributeNames),
        [userFields, hiddenPickerAttributeNames],
    );

    // The field definition behind a row. Resolved by name AND namespace: a CPA
    // and a session attribute can share a name, so object_type disambiguates.
    // The left picker only offers user attributes, so this resolves against
    // userFields (channel fields are right-hand-side targets only). Undefined
    // when the rule names an attribute that no longer exists.
    const fieldForRow = useCallback((row: TableRow): UserPropertyField | undefined => {
        return userFields.find((attr) => attr.name === row.attribute && (attr.object_type || 'user') === (row.attribute_object_type || 'user'));
    }, [userFields]);

    // A row's live attribute type. The type stored on the row is a snapshot —
    // from the server visual AST at parse time, or the field type when the row
    // was added — and can be stale or, for an exact-membership condition,
    // deliberately imprecise: the server reports such a row as multiselect
    // whatever field it is on, because it reads no field types.
    const attributeTypeForRow = useCallback((row: TableRow): string | undefined => {
        return fieldForRow(row)?.type || row.attribute_type || undefined;
    }, [fieldForRow]);

    // Channel attributes the given user attribute may be compared against.
    // Same field type is required; for option-based types (select/multiselect/
    // rank) the two must also share an option scale, enforced structurally by
    // linking to the same template field (equal, non-null linked_field_id).
    // Graph attributes share an option pool under a looser rule — see
    // graphOptionOwner. Non-comparable pairs are also rejected server-side at
    // save/check.
    const comparableChannelFields = useCallback((userField?: UserPropertyField): UserPropertyField[] => {
        if (!userField) {
            return [];
        }
        const optionBased = userField.type === 'select' || userField.type === 'multiselect' || userField.type === 'rank';
        return resourceAttributes.filter((cf) => {
            if (cf.type !== userField.type) {
                return false;
            }
            if (userField.type === 'graph') {
                return graphOptionOwner(cf) === graphOptionOwner(userField);
            }
            if (optionBased) {
                return Boolean(userField.linked_field_id) && userField.linked_field_id === cf.linked_field_id;
            }
            return true;
        });
    }, [resourceAttributes]);

    // A policy reads either the recipient or the accessed channel, never both:
    // a conversation has no channel attributes, and a channel has no recipient.
    // So once a row uses one, the other is offered as not available.
    const rowsUseRecipient = rows.some((r) => r.party === 'recipient' || r.targetParty === 'recipient');
    const rowsUseChannel = rows.some((r) => r.targetAttribute && (r.targetParty ?? 'channel') === 'channel');
    const recipientReason = recipientUnavailableReason ?? (rowsUseChannel ? formatMessage(recipientChannelMixMessages.recipientUnavailable) : undefined);
    const channelReason = channelAttributesUnavailableReason ?? (enableRecipientAttributes && rowsUseRecipient ? formatMessage(recipientChannelMixMessages.channelUnavailable) : undefined);

    // The person attributes a row may compare against, allowed for use in
    // policies (as the left picker allows them). The recipient is any user, so
    // built-ins hidden from this policy's own picker (a Bot accounts policy
    // hides some) still apply to them.
    const usablePersonField = useCallback((attr: UserPropertyField) => {
        return CPA_FIELD_NAME_PATTERN.test(attr.name) && (isNativeField(attr) || hasControlledAttributeValues(attr) || enableUserManagedAttributes);
    }, [enableUserManagedAttributes]);
    const recipientPickerFields = useMemo(() => recipientFields(userFields), [userFields]);
    const recipientTargetFields = useMemo(() => recipientPickerFields.filter(usablePersonField), [recipientPickerFields, usablePersonField]);
    const userTargetFields = useMemo(() => recipientFields(pickerFields).filter(usablePersonField), [pickerFields, usablePersonField]);

    // The right-hand-side sections for a row: the channel's attributes and the
    // recipient's on a user's row, the user's on a recipient's row.
    const targetSectionsFor = useCallback((row: TableRow, field?: UserPropertyField): TargetSection[] => {
        const sections: TargetSection[] = [];
        if (!field || row.hasMaskedValues) {
            return sections;
        }
        const isRecipientRow = row.party === 'recipient';

        if (!isRecipientRow && operatorSupportsChannelTarget(row.operator)) {
            const channelFields = comparableChannelFields(field);
            sections.push(channelReason ? {
                party: 'channel',
                available: [],
                unavailable: channelFields.map((f) => ({field: f, reason: channelReason})),
            } : {party: 'channel', available: channelFields, unavailable: []});
        }

        const isSessionRow = row.attribute_object_type === SESSION_ATTRIBUTES_OBJECT_TYPE;
        if (enableRecipientAttributes && !isSessionRow && operatorSupportsPersonTarget(row.operator)) {
            const party: Party = isRecipientRow ? 'user' : 'recipient';
            const section: TargetSection = {party, available: [], unavailable: []};
            for (const candidate of isRecipientRow ? userTargetFields : recipientTargetFields) {
                const reasonKey = personTargetUnavailableReason(field, candidate, row.operator);
                if (!isRecipientRow && recipientReason) {
                    section.unavailable.push({field: candidate, reason: recipientReason});
                } else if (reasonKey) {
                    section.unavailable.push({field: candidate, reason: formatMessage(personTargetReasonMessages[reasonKey])});
                } else {
                    section.available.push(candidate);
                }
            }
            sections.push(section);
        }
        return sections;
    }, [comparableChannelFields, recipientTargetFields, userTargetFields, enableRecipientAttributes, channelReason, recipientReason, formatMessage]);

    // Prevents getVisualAST re-parse when expression change is from internal row editing.
    const isInternalChange = React.useRef(false);

    useEffect(() => {
        if (isInternalChange.current) {
            isInternalChange.current = false;
            return undefined;
        }

        if (!value || value.trim() === '') {
            setRows([]);
            return undefined;
        }

        // Guard against out-of-order resolution: if `value` changes again (or the
        // component unmounts) before this getVisualAST resolves, ignore the stale
        // result so a previous parse can't overwrite the current rows (which would
        // surface as a row showing another attribute's values/operators).
        let cancelled = false;

        actions.getVisualAST(value).then((result) => {
            if (cancelled) {
                return;
            }
            if (result.error) {
                setRows([]);

                // Only call onParseError for actual parsing errors, not permission errors
                if (!result.error.message?.includes('403') && !result.error.message?.includes('Forbidden')) {
                    onParseError(result.error.message);
                }
                return;
            }

            setRows(parseExpression(result.data));
        }).catch((err) => {
            if (cancelled) {
                return;
            }
            setRows([]);
            if (onValidate) {
                onValidate(false);
            }

            // Only call onParseError for actual parsing errors, not permission errors
            if (!err.message?.includes('403') && !err.message?.includes('Forbidden')) {
                onParseError(err.message);
            }
        });

        return () => {
            cancelled = true;
        };
    }, [value]);

    useEffect(() => {
        const checkUserSelfExclusion = async () => {
            if (isSystemAdmin || !value.trim() || !validateExpressionAgainstRequester) {
                setUserWouldBeExcluded(false);
                return;
            }

            try {
                const result = await validateExpressionAgainstRequester(value);

                setUserWouldBeExcluded(!result.data?.requester_matches);
            } catch {
                setUserWouldBeExcluded(false);
            }
        };

        checkUserSelfExclusion();
    }, [value, isSystemAdmin, validateExpressionAgainstRequester]);

    useEffect(() => {
        onMaskedStateChange?.(hasMaskedRows);
    }, [hasMaskedRows, onMaskedStateChange]);

    const updateExpression = useCallback((newRows: TableRow[]) => {
        // Include masked rows with no visible values: rowToCEL will emit an "in []"
        // placeholder so the backend merge can restore the hidden values on save.
        // A resource-target row is complete without literal values.
        const rowsThatCanFormExpressions = newRows.filter((row) => row.attribute && (row.values.length > 0 || row.hasMaskedValues || row.targetAttribute));

        const expr = rowsThatCanFormExpressions.map((row) => rowToCEL(row)).join(' && ');

        // A youngerThanDays row with a non-integer value emits invalid CEL; flag
        // the whole expression invalid so the rule can't be saved with a value
        // that would otherwise be silently coerced.
        const allValuesValid = rowsThatCanFormExpressions.every(isRowValueValid);

        isInternalChange.current = true;
        onChange(expr);
        if (onValidate) {
            onValidate((expr === '' || rowsThatCanFormExpressions.length > 0) && allValuesValid);
        }
    }, [onChange, onValidate]);

    const findFirstAvailableAttribute = useCallback(() => {
        return findFirstAvailableAttributeFromList(pickerFields, enableUserManagedAttributes);
    }, [pickerFields, enableUserManagedAttributes]);

    const addRow = useCallback(() => {
        if (userFields.length === 0) {
            onParseError('No user attributes available. Please ensure ABAC is properly configured and you have the necessary permissions.');
            return;
        }

        const firstAvailableAttribute = findFirstAvailableAttribute();
        if (!firstAvailableAttribute) {
            onParseError('No available user attributes found for rule creation.');
            return;
        }

        // Every mutator below computes the next rows from `rows` and runs its side
        // effects (updateExpression, which calls onChange/onValidate and flips the
        // isInternalChange ref) outside setRows. React may invoke a state updater
        // more than once, so a side effect inside one can fire onChange twice and
        // desync that ref into a spurious getVisualAST reparse.
        const newRow: TableRow = {
            attribute: firstAvailableAttribute.name,
            attribute_object_type: firstAvailableAttribute.object_type,
            operator: allowedOperatorLabelsForField(firstAvailableAttribute) ? defaultOperatorForField(firstAvailableAttribute) : defaultOperatorForType(firstAvailableAttribute.type),
            values: [],
            attribute_type: firstAvailableAttribute.type || '',
            hasMaskedValues: false,
            isNative: isNativeField(firstAvailableAttribute),
            isBoolean: isNativeBooleanField(firstAvailableAttribute),
        };
        const newRows = [...rows, newRow];
        setRows(newRows);
        setAutoOpenAttributeMenuForRow(newRows.length - 1);
        updateExpression(newRows);
    }, [userFields, updateExpression, findFirstAvailableAttribute, rows]);

    const removeRow = useCallback((index: number) => {
        const newRows = rows.toSpliced(index, 1);
        setRows(newRows);
        updateExpression(newRows);
    }, [rows, updateExpression]);

    const requestRemoveRow = useCallback((index: number) => {
        // Masked rows have their remove button disabled — the row is read-only
        // because the server would 403 on a delete that strips hidden values.
        removeRow(index);
    }, [removeRow]);

    const updateRowAttribute = useCallback((index: number, attributeId: string, party: Party = 'user') => {
        // Resolve by unique id, not name: a CPA attribute and a session
        // attribute can share a name, and only the id pins down the correct
        // namespace (object_type) for CEL generation.
        const newAttributeObj = userAttributes.find((attr) => attr.id === attributeId);
        const newAttribute = newAttributeObj?.name || '';
        const newObjectType = newAttributeObj?.object_type || 'user';

        const newRows = [...rows];
        const current = newRows[index];

        // A custom attribute can share its name with a built-in field (e.g. email),
        // so whether the field is built-in is part of its identity too.
        const attributeChanged = current.attribute !== newAttribute ||
            (current.attribute_object_type || 'user') !== newObjectType ||
            (current.isNative === true) !== isNativeField(newAttributeObj);
        const partyChanged = (current.party ?? 'user') !== party;
        newRows[index] = {...current, attribute: newAttribute, party: party === 'recipient' ? 'recipient' : undefined};

        if (partyChanged && !attributeChanged) {
            // Same attribute on the other person: its values and operator still
            // apply. A target was chosen relative to the old party (the channel
            // or the other person), so drop it. Regenerate the expression now,
            // or Save would submit the old party's rule.
            const hadTarget = Boolean(current.targetAttribute);
            newRows[index].targetAttribute = undefined;
            newRows[index].targetParty = undefined;
            newRows[index].targetIsNative = undefined;
            setRows(newRows);
            updateExpression(newRows);

            // A row that compared only against a target is now empty: keep
            // Save disabled until a value or a new target is picked.
            if (hadTarget && current.values.length === 0 && !current.hasMaskedValues) {
                onValidate?.(false);
            }
            return;
        }

        if (attributeChanged || partyChanged) {
            newRows[index].values = [];

            // A target is type-specific to the old attribute; drop it.
            newRows[index].targetAttribute = undefined;
            newRows[index].targetParty = undefined;
            newRows[index].targetIsNative = undefined;

            const newType = newAttributeObj?.type || '';
            newRows[index].attribute_type = newType;
            newRows[index].attribute_object_type = newObjectType;
            newRows[index].isNative = isNativeField(newAttributeObj);
            newRows[index].isBoolean = isNativeBooleanField(newAttributeObj);

            // Reset the operator to a valid default when the current one isn't
            // offered for the new attribute. Native attributes advertise an
            // explicit operator set (e.g. native createat only allows "younger
            // than"); everything else validates against the attribute type
            // (rank, multiselect, …).
            const allowedOperators = allowedOperatorLabelsForField(newAttributeObj);
            if (allowedOperators) {
                if (!allowedOperators.includes(newRows[index].operator)) {
                    newRows[index].operator = defaultOperatorForField(newAttributeObj);
                }
            } else if (!isOperatorValidForType(current.operator, newType)) {
                newRows[index].operator = defaultOperatorForType(newType);
            }

            // Values were cleared, so the row has no rule yet. Regenerate the
            // expression now, or Save would submit the old attribute's rule
            // while the table shows the new one. Keep Save disabled until a
            // value or a target is picked.
            setRows(newRows);
            updateExpression(newRows);
            onValidate?.(false);
            return;
        }
        setRows(newRows);
        updateExpression(newRows);
    }, [updateExpression, onValidate, userAttributes, rows]);

    // The other person's attribute a row compares against, if any.
    const personTargetFieldForRow = useCallback((row: TableRow): UserPropertyField | undefined => {
        if (!row.targetAttribute || (row.targetParty ?? 'channel') === 'channel') {
            return undefined;
        }
        return userFields.find((f) => f.name === row.targetAttribute && isNativeField(f) === Boolean(row.targetIsNative) && !isSessionAttributeField(f));
    }, [userFields]);

    // Whether the row's comparison survives a switch to `operator`. Only rows
    // that compare against another attribute are narrowed.
    const keepsTarget = useCallback((row: TableRow, operator: string): boolean => {
        if (!row.targetAttribute) {
            return true;
        }
        if ((row.targetParty ?? 'channel') === 'channel') {
            return operatorSupportsChannelTarget(operator);
        }
        const field = fieldForRow(row);
        const target = personTargetFieldForRow(row);
        return Boolean(field && target) && !personTargetUnavailableReason(field!, target!, operator);
    }, [fieldForRow, personTargetFieldForRow]);

    const updateRowOperator = useCallback((index: number, newOperator: string) => {
        const oldOperator = rows[index].operator;
        let newValues = [...rows[index].values];

        const wasMulti = isMultiValueOperator(oldOperator);
        const isMulti = isMultiValueOperator(newOperator);

        if (isMulti && !wasMulti) {
            newValues = newValues.map((v) => v.trim()).filter((v) => v !== '');
        } else if (!isMulti && wasMulti) {
            if (newValues.length > 1) {
                newValues = [newValues[0]];
            }
        }

        const newRows = [...rows];
        newRows[index] = {
            ...rows[index],
            operator: newOperator,
            values: newValues,
        };

        // Drop the target when the new operator cannot carry it (e.g. "starts
        // with") — otherwise it would survive invisibly and be emitted in a
        // form the server refuses. A person target must also still be
        // comparable under the new operator.
        const current = newRows[index];
        if (!keepsTarget(current, newOperator)) {
            newRows[index] = {...current, targetAttribute: undefined, targetParty: undefined, targetIsNative: undefined};
        }

        setRows(newRows);
        updateExpression(newRows);
    }, [updateExpression, rows, keepsTarget]);

    const updateRowValues = useCallback((index: number, values: string[]) => {
        const newRows = [...rows];

        // Literal value(s) and a channel-attribute target are mutually
        // exclusive: picking a value in the consolidated dropdown drops any
        // target the row was comparing against.
        const row = newRows[index];
        newRows[index] = {...row, values, targetAttribute: undefined, targetParty: undefined, targetIsNative: undefined};

        // A row loaded as an attribute-to-attribute comparison carries no boolean
        // flag, so a native boolean literal would be quoted as a string.
        const field = userAttributes.find((attr) => attr.name === row.attribute && (attr.object_type || 'user') === (row.attribute_object_type || 'user'));
        if (!row.isBoolean && isNativeBooleanField(field)) {
            newRows[index].isBoolean = true;
        }
        setRows(newRows);
        updateExpression(newRows);
    }, [updateExpression, rows, userAttributes]);

    // Switch the row's right-hand side to another attribute: the accessed
    // channel's (resource.attributes.*) or the other person's. Literal values
    // are cleared — the two are mutually exclusive.
    const updateRowTarget = useCallback((index: number, targetParty: TargetParty, target: UserPropertyField) => {
        const newRows = [...rows];
        newRows[index] = {
            ...newRows[index],
            targetAttribute: target.name,
            targetParty: targetParty === 'channel' ? undefined : targetParty,
            targetIsNative: targetParty !== 'channel' && isNativeField(target) ? true : undefined,
            values: [],
        };
        setRows(newRows);
        updateExpression(newRows);
    }, [updateExpression, rows]);

    return (
        <div
            className='table-editor'
            data-testid='table-editor'
        >
            <table className='table-editor__table'>
                <thead>
                    <tr className='table-editor__header-row'>
                        <th className='table-editor__column-header'>
                            <FormattedMessage
                                id='admin.access_control.table_editor.attribute'
                                defaultMessage='Attribute'
                            />
                        </th>
                        <th className='table-editor__column-header'>
                            <FormattedMessage
                                id='admin.access_control.table_editor.operator'
                                defaultMessage='Operator'
                            />
                        </th>
                        <th className='table-editor__column-header'>
                            <span className='table-editor__column-header-value'>
                                <FormattedMessage
                                    id='admin.access_control.table_editor.values'
                                    defaultMessage='Values'
                                />
                            </span>
                        </th>
                        <th className='table-editor__column-header-actions'/>
                    </tr>
                </thead>
                <tbody>
                    {rows.length === 0 ? (
                        <tr>
                            <td
                                colSpan={4}
                                className='table-editor__blank-state'
                            >
                                <span>
                                    {emptyStateText ?? formatMessage({
                                        id: 'admin.access_control.table_editor.blank_state',
                                        defaultMessage: 'Select a user attribute and values to create a rule',
                                    })}
                                </span>
                            </td>
                        </tr>
                    ) : (
                        rows.map((row, index) => {
                            const field = fieldForRow(row);
                            const isYoungerThan = row.operator === OperatorLabel.YOUNGER_THAN;
                            const youngerThanValue = row.values.length > 0 ? row.values[0] : '';
                            const youngerThanInvalid = isYoungerThan && youngerThanValue.trim() !== '' && !isValidYoungerThanDaysValue(youngerThanValue);
                            const valuePlaceholder = valuePlaceholderForOperator(row.operator);

                            // The attributes this row may be compared against
                            // (offered as the right-hand side alongside literal
                            // values), and those that can't be, with why.
                            const targetSections = targetSectionsFor(row, field);
                            const cellDisabled = disabled || row.hasMaskedValues;

                            // Named the way the attribute cell shows it, so each
                            // remove button says which rule it removes.
                            const attributeName = field ? getUserPropertyFieldLabel(field) : row.attribute;
                            const isSessionRow = row.attribute_object_type === SESSION_ATTRIBUTES_OBJECT_TYPE;
                            let rowParty: Party | undefined;
                            if (row.party === 'recipient') {
                                rowParty = 'recipient';
                            } else if (enableRecipientAttributes && !isSessionRow) {
                                rowParty = 'user';
                            }
                            const rowLabel = rowParty ? formatMessage(partyLabelMessages[rowParty], {name: attributeName}) : attributeName;

                            // A comparison narrows the operator menu only when both
                            // sides resolve; a deleted attribute leaves the menu whole.
                            const narrowsOperators = Boolean(row.targetAttribute) && ((row.targetParty ?? 'channel') === 'channel' || Boolean(field && personTargetFieldForRow(row)));
                            return (
                                <tr
                                    key={index}
                                    className='table-editor__row'
                                >
                                    <td className='table-editor__cell'>
                                        <AttributeSelectorMenu
                                            currentAttribute={row.attribute}
                                            currentAttributeObjectType={row.attribute_object_type}
                                            availableAttributes={userFields}
                                            selectableAttributes={pickerFields}
                                            disabled={cellDisabled}
                                            onChange={(attributeId, party) => updateRowAttribute(index, attributeId, party)}
                                            menuId={`attribute-selector-menu-${index}`}
                                            buttonId={`attribute-selector-button-${index}`}
                                            autoOpen={index === autoOpenAttributeMenuForRow}
                                            onMenuOpened={() => setAutoOpenAttributeMenuForRow(null)}
                                            enableUserManagedAttributes={enableUserManagedAttributes}
                                            currentParty={row.party}
                                            recipientAttributes={enableRecipientAttributes ? recipientPickerFields : undefined}
                                            recipientUnavailableReason={recipientReason}
                                            showUserParty={enableRecipientAttributes}
                                        />
                                    </td>
                                    <td className='table-editor__cell'>
                                        <OperatorSelectorMenu
                                            currentOperator={row.operator}
                                            disabled={cellDisabled}
                                            onChange={(operator) => updateRowOperator(index, operator)}

                                            // The live type, not the row's stored snapshot: a saved
                                            // rank rule whose server AST labeled the attribute
                                            // 'select' would otherwise show the default operator set
                                            // instead of the ranked one.
                                            attributeType={attributeTypeForRow(row)}
                                            allowedOperators={allowedOperatorLabelsForField(field)}
                                            comparesAttribute={Boolean(row.targetAttribute)}
                                            isOperatorAllowed={narrowsOperators ? (operator) => keepsTarget(row, operator) : undefined}
                                            party={row.party === 'recipient' ? 'recipient' : 'user'}
                                        />
                                    </td>
                                    <td className='table-editor__cell'>
                                        <div className='table-editor__value-cell'>
                                            <ValueSelectorMenu
                                                row={row}
                                                disabled={cellDisabled}
                                                updateValues={(values: string[]) => updateRowValues(index, values)}
                                                options={row.attribute ? field?.attrs?.options || [] : []}
                                                placeholder={valuePlaceholder ? formatMessage(valuePlaceholder) : undefined}
                                                targetSections={targetSections}
                                                onSelectTarget={(party: TargetParty, target: UserPropertyField) => updateRowTarget(index, party, target)}
                                                field={field}
                                                rowIndex={index}
                                            />
                                            {youngerThanInvalid && (
                                                <div className='table-editor__value-error'>
                                                    <FormattedMessage
                                                        id='admin.access_control.table_editor.value.days_invalid'
                                                        defaultMessage='Enter a whole number of days (e.g. 30).'
                                                    />
                                                </div>
                                            )}
                                        </div>

                                    </td>
                                    <td className='table-editor__cell-actions'>
                                        <button
                                            type='button'
                                            className='table-editor__row-remove'
                                            onClick={() => requestRemoveRow(index)}
                                            disabled={cellDisabled}
                                            aria-label={formatMessage({id: 'admin.access_control.table_editor.remove_rule', defaultMessage: 'Remove rule on {attribute}', description: 'Accessibility label (not visible) for the trash-icon button that deletes a rule row in the access-rule table editor. {attribute} is the row\'s attribute as shown, for example "Recipient: Program".'}, {attribute: rowLabel})}
                                        >
                                            <i className='icon icon-trash-can-outline'/>
                                        </button>
                                    </td>
                                </tr>
                            );
                        })
                    )}
                </tbody>
                <tfoot>
                    <tr>
                        <td
                            colSpan={4}
                            className='table-editor__add-button-container'
                        >
                            <AddAttributeButton
                                onClick={addRow}
                                disabled={disabled || pickerFields.length === 0}
                            />
                        </td>
                    </tr>
                </tfoot>
            </table>

            <div className='table-editor__actions-row'>
                <HelpText
                    message={helpText ?? formatMessage({
                        id: 'admin.access_control.table_editor.help_text',
                        defaultMessage: 'Each row is a single condition that must be met for a user to comply with the policy. All rules are combined with logical AND operator (`&&`).',
                    })}
                />
                <div className='access-control-test-controls'>
                    <TestButton
                        onClick={onTestClick ?? (() => setShowTestResults(true))}
                        disabled={testButtonDisabled || disabled || (!onTestClick && !value) || userWouldBeExcluded || hasMaskedRows}
                        disabledTooltip={testButtonTooltip ?? (userWouldBeExcluded ? formatMessage({
                            id: 'admin.access_control.table_editor.user_excluded_tooltip',
                            defaultMessage: 'You cannot test access rules that would exclude you from the channel',
                        }) : undefined)}
                        label={testButtonLabel}
                    />
                </div>
            </div>

            {/* Built-in expression-only modal. Suppressed when the parent
              * provided an `onTestClick` override (used by the permission-rule
              * editor, which renders its own dual-lane simulation modal). With
              * no channelId, a resource.attributes.* rule gets a channel-picker
              * step inside the modal before the members list. */}
            {!onTestClick && showTestResults && (
                <TestResults
                    expression={value}
                    channelId={channelId}
                    teamId={teamId}
                    isStacked={true}
                    onExited={() => setShowTestResults(false)}
                    searchUsers={actions.searchUsers}
                />
            )}
            {showHelpModal && (
                <CELHelpModal
                    onExited={() => setShowHelpModal(false)}
                />
            )}
        </div>
    );
}

export default TableEditor;
