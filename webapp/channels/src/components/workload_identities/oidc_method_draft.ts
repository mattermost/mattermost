// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useRef, useState} from 'react';

import {ApiError, post} from './api';
import type {Issuer, Preview, TemplateInfo} from './types';

export interface OidcMethodDraft {
    issuerId: string;
    params: Record<string, string>;
    audienceMode: 'default' | 'custom';
    audiences: string[];
    audienceMatch: 'exact' | 'pattern';
}

export const EMPTY_OIDC_DRAFT: OidcMethodDraft = {
    issuerId: '',
    params: {},
    audienceMode: 'default',
    audiences: [],
    audienceMatch: 'exact',
};

export function oidcDraftToBody(d: OidcMethodDraft): Record<string, unknown> {
    const body: Record<string, unknown> = {
        issuer_id: d.issuerId,
        template_params: d.params,
    };
    if (d.audienceMode === 'custom') {
        body.audiences = d.audiences;
        body.audience_match = d.audienceMatch;
    }
    return body;
}

export function isOidcDraftComplete(
    d: OidcMethodDraft,
    enabledIssuers: Issuer[],
    templates: TemplateInfo[],
): boolean {
    const issuer = enabledIssuers.find((i) => i.id === d.issuerId);
    if (!issuer) {
        return false;
    }
    const template = templates.find((x) => x.id === issuer.template);
    if (template?.fields.some((f) => f.required && !(d.params[f.key] || '').trim())) {
        return false;
    }
    if (d.audienceMode === 'custom' && d.audiences.length === 0) {
        return false;
    }
    return true;
}

export interface PreviewError {
    message: string;
    field?: string;
}

export function useMethodPreview(
    draft: OidcMethodDraft,
    enabledIssuers: Issuer[],
    identityId = '',
): {preview: Preview | null; error: PreviewError | null} {
    const [preview, setPreview] = useState<Preview | null>(null);
    const [error, setError] = useState<PreviewError | null>(null);
    const seqRef = useRef(0);

    const issuer = enabledIssuers.find((i) => i.id === draft.issuerId);

    useEffect(() => {
        if (!issuer) {
            setPreview(null);
            setError(null);
            return undefined;
        }
        const seq = ++seqRef.current;
        const timer = window.setTimeout(async () => {
            try {
                const res = await post<Preview>('/method-preview', {
                    ...oidcDraftToBody(draft),
                    identity_id: identityId,
                });
                if (seqRef.current === seq) {
                    setPreview(res);
                    setError(null);
                }
            } catch (err) {
                if (seqRef.current === seq) {
                    setPreview(null);
                    if (err instanceof ApiError) {
                        setError({message: err.message, field: err.field});
                    } else {
                        setError({message: (err as Error).message});
                    }
                }
            }
        }, 200);
        return () => window.clearTimeout(timer);
    }, [issuer, draft, identityId]);

    return {preview, error};
}
