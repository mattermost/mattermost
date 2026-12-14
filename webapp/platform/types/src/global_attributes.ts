// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyField} from './properties';
import type {PropertyFieldOwner} from './properties_user';

// Mirrors model/global_attribute_listing.go.

export type GlobalAttributeResourceType = 'user' | 'channel' | 'post';
export type GlobalAttributeSourceKind = 'plugin' | 'external' | 'managed';
export type GlobalAttributeSource = 'managed' | 'plugin' | 'ldap' | 'saml' | 'openid';

export type GlobalAttributeListingSearch = {
    term?: string;
    source?: GlobalAttributeSource;
    resource_type?: GlobalAttributeResourceType;
};

export type GlobalAttributeNameConflict = {
    field: PropertyField;
    owner_template?: PropertyField;
    exact: boolean;
};

export type GlobalAttributeListingRow = {
    field: PropertyField;
    applies_to: Array<GlobalAttributeResourceType | 'system'>;
    owners: PropertyFieldOwner[];
    source_kind: GlobalAttributeSourceKind;
    sync_sources: Array<'ldap' | 'saml' | 'openid'>;
    is_classification: boolean;
    name_conflict?: GlobalAttributeNameConflict;
};

export type GlobalAttributeListing = {
    rows: GlobalAttributeListingRow[];
};
