// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Editor as CoreEditor, Extensions, JSONContent} from '@tiptap/core';
import {Extension} from '@tiptap/core';
import {CodeBlockLowlight} from '@tiptap/extension-code-block-lowlight';
import Link from '@tiptap/extension-link';
import Placeholder from '@tiptap/extension-placeholder';
import {Table} from '@tiptap/extension-table';
import {TableCell} from '@tiptap/extension-table-cell';
import {TableHeader} from '@tiptap/extension-table-header';
import {TableRow} from '@tiptap/extension-table-row';
import {Markdown} from '@tiptap/markdown';
import type {Node as PMNode} from '@tiptap/pm/model';
import {splitListItem} from '@tiptap/pm/schema-list';
import {Plugin, PluginKey, Selection, TextSelection} from '@tiptap/pm/state';
import {Decoration, DecorationSet} from '@tiptap/pm/view';
import {EditorContent, useEditor} from '@tiptap/react';
import type {Editor} from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import emojiRegex from 'emoji-regex';
import isPlainObject from 'lodash/isPlainObject';
import {common, createLowlight} from 'lowlight';
import React, {forwardRef, useCallback, useEffect, useImperativeHandle, useLayoutEffect, useRef, useState} from 'react';
import {flushSync} from 'react-dom';
import {useDispatch, useSelector} from 'react-redux';

import {getConfig} from 'mattermost-redux/selectors/entities/general';

import {editLatestPost} from 'actions/views/create_comment';

import {useDebounce} from 'hooks/useDebounce';
import {useLatest} from 'hooks/useLatest';
import {formatQuote} from 'utils/quote';
import {canHighlight} from 'utils/syntax_highlighting';

import WysiwygImage from './wysiwyg_image';
import {insertMarkdown, parseMarkdownContent, plainTextContent, serializeToMarkdown} from './wysiwyg_markdown';
import WysiwygMention from './wysiwyg_mention';
import WysiwygSuggestionList from './wysiwyg_suggestion_list';

import './wysiwyg_editor.scss';

const commonLowlight = createLowlight(common);

// Posts only colour code blocks that name a language.
const lowlight = {...commonLowlight, highlightAuto: (code: string) => commonLowlight.highlight('plaintext', code)};

const VSCODE_LANGUAGES: Record<string, string> = {
    javascriptreact: 'javascript',
    typescriptreact: 'typescript',
    shellscript: 'bash',
    jsonc: 'json',
};

const getVSCodeLanguage = (data?: string): string | undefined => {
    let mode: string | undefined;
    try {
        mode = JSON.parse(data || '{}').mode;
    } catch {
        return undefined;
    }
    const language = mode && mode !== 'markdown' ? (VSCODE_LANGUAGES[mode] ?? mode) : undefined;
    return language && canHighlight(language) ? language : undefined;
};

const MARKDOWN_PASTE_PATTERNS =
    /(?:^```|^~~~|^#{1,6}\s|^[*-]\s|^\d+\.\s|^>\s|\*\*\S.*?\S\*\*|\b__\S.*?\S__\b|~~\S.*?\S~~|`[^`\n]+`|^\|.*\|$|\[[^\]]+\]\([^)]+\))/m;

function buildEmojiDecorations(doc: PMNode): DecorationSet {
    const decorations: Decoration[] = [];
    const allEmojiMatcher = emojiRegex();
    const docText = doc.textContent;
    const isAllEmoji = docText.trim().length > 0 && docText.replace(allEmojiMatcher, '').trim().length === 0;
    const className = isAllEmoji ? 'WysiwygEditor__emoji WysiwygEditor__emoji--jumbo' : 'WysiwygEditor__emoji';

    doc.descendants((node, pos) => {
        if (!node.isText || !node.text) {
            return;
        }
        const matcher = emojiRegex();
        let match;
        // eslint-disable-next-line no-cond-assign
        while ((match = matcher.exec(node.text)) !== null) {
            const from = pos + match.index;
            const to = from + match[0].length;
            decorations.push(Decoration.inline(from, to, {class: className}));
        }
    });
    return DecorationSet.create(doc, decorations);
}

function buildOrderedListDecorations(doc: PMNode): DecorationSet {
    const decorations: Decoration[] = [];

    doc.descendants((node, pos) => {
        if (node.type.name !== 'orderedList') {
            return;
        }
        const start = node.attrs.start ?? 1;
        const digits = (start + node.childCount - 1).toString().length;
        decorations.push(
            Decoration.node(pos, pos + node.nodeSize, {
                style: `counter-reset: list ${start - 1}; padding-left: ${digits + 1.5}ch`,
            }),
        );
    });

    return DecorationSet.create(doc, decorations);
}

const OrderedListMarkerWidth = Extension.create({
    name: 'orderedListMarkerWidth',
    addProseMirrorPlugins() {
        const key = new PluginKey('orderedListMarkerWidth');
        return [
            new Plugin({
                key,
                state: {
                    init: (_, {doc}) => buildOrderedListDecorations(doc),
                    apply: (tr, old) => (tr.docChanged ? buildOrderedListDecorations(tr.doc) : old),
                },
                props: {
                    decorations(state) {
                        return key.getState(state);
                    },
                },
            }),
        ];
    },
});

const EmojiDecorations = Extension.create({
    name: 'emojiDecorations',
    addProseMirrorPlugins() {
        const key = new PluginKey('emojiDecorations');
        return [
            new Plugin({
                key,
                state: {
                    init: (_, {doc}) => buildEmojiDecorations(doc),
                    apply: (tr, old) => (tr.docChanged ? buildEmojiDecorations(tr.doc) : old),
                },
                props: {
                    decorations(state) {
                        return key.getState(state);
                    },
                },
            }),
        ];
    },
});

const SERIALIZE_DEBOUNCE_MS = 100;

export type WysiwygEditorHandle = {
    getEditor: () => Editor | null;
    insertText: (text: string) => void;

    // Appends the Markdown as a blockquote at the end of the document, followed by an
    // empty paragraph that receives the caret.
    appendQuote: (markdown: string) => void;

    // Parity with the legacy `Textbox` ref so focus/upload hooks can drive
    // either composer.
    focus: () => void;
    blur: () => void;
    getInputBox: () => HTMLElement | null;

    // True when the initial `value` failed to load in json mode. See
    // PublishedWysiwygEditorHandle for the autosave-gating contract.
    hasContentError: () => boolean;
};

type Props = {
    value: string;
    onChange: (content: string) => void;
    onSubmit: () => void;
    onFocus?: () => void;
    onBlur?: () => void;
    placeholder?: string;
    channelId: string;
    rootId?: string;
    disabled?: boolean;
    readOnly?: boolean;
    id?: string;
    useCtrlSend?: boolean;
    sendCodeBlockOnCtrlEnter?: boolean;
    onKeyDown?: (e: React.KeyboardEvent<HTMLDivElement>) => void;
    contentType?: 'markdown' | 'json';
    extensions?: Extensions;
    onContentError?: (error: Error) => void;
};

const EMPTY_JSON_DOC = {type: 'doc', content: [{type: 'paragraph'}]} as const;

const moveCursorToEnd = (editor: CoreEditor) => {
    editor.commands.command(({tr}) => {
        tr.setSelection(Selection.atEnd(tr.doc));
        return true;
    });
};

const parseJsonModeContent = (value: string): {content: string | Record<string, unknown>; error: Error | null} => {
    if (!value) {
        return {content: EMPTY_JSON_DOC, error: null};
    }
    try {
        const parsed = JSON.parse(value);
        if (isPlainObject(parsed)) {
            return {content: parsed as Record<string, unknown>, error: null};
        }
        return {content: EMPTY_JSON_DOC, error: new Error('Invalid JSON content: expected an object doc')};
    } catch (err) {
        return {content: EMPTY_JSON_DOC, error: err instanceof Error ? err : new Error('Invalid JSON content')};
    }
};

const WysiwygEditor = forwardRef<WysiwygEditorHandle, Props>(
    (
        {
            value,
            onChange,
            onSubmit,
            onFocus,
            onBlur,
            placeholder: placeholderText,
            channelId,
            rootId,
            disabled = false,
            readOnly = false,
            id,
            useCtrlSend = false,
            sendCodeBlockOnCtrlEnter = false,
            onKeyDown,
            contentType = 'markdown',
            extensions: extraExtensions,
            onContentError,
        },
        ref,
    ) => {
        // Frozen: the Tiptap schema is fixed at construction, so a mid-flight prop
        // swap would desync the paste and update handlers from the actual editor.
        const jsonMode = useRef(contentType === 'json').current;
        const dispatch = useDispatch();
        const hasImageProxy = useSelector(getConfig).HasImageProxy === 'true';
        const channelIdRef = useLatest(channelId);
        const rootIdRef = useLatest(rootId);

        const onSubmitRef = useLatest(onSubmit);
        const onFocusRef = useLatest(onFocus);
        const onBlurRef = useLatest(onBlur);
        const disabledRef = useLatest(disabled);
        const readOnlyRef = useLatest(readOnly);
        const useCtrlSendRef = useLatest(useCtrlSend);
        const sendCodeBlockOnCtrlEnterRef = useLatest(sendCodeBlockOnCtrlEnter);
        const placeholderRef = useLatest(placeholderText ?? '');
        const onKeyDownRef = useLatest(onKeyDown);

        const editorRef = useRef<Editor | null>(null);

        // What the editor holds as far as the consumer knows, so the value it echoes back isn't reloaded.
        const syncedRef = useRef({value, channelId, rootId});

        // The latest onChange for the channel or thread the content belongs to, so a report doesn't undo
        // draft changes made since the typing. It moves to a new location only once pending typing is reported.
        const onChangeRef = useRef(onChange);
        useLayoutEffect(() => {
            if (syncedRef.current.channelId === channelId && syncedRef.current.rootId === rootId) {
                onChangeRef.current = onChange;
            }
        });

        const pendingChangeRef = useRef<(() => void) | null>(null);
        const flushPendingChange = useCallback(() => {
            const pendingChange = pendingChangeRef.current;
            pendingChangeRef.current = null;
            pendingChange?.();
        }, []);

        // Reported from a timer, the change would otherwise render later, and an Enter pressed before that submits the old draft.
        const debouncedFlushPendingChange = useDebounce(() => flushSync(flushPendingChange), SERIALIZE_DEBOUNCE_MS);

        // The consumer submits the value it was last given, so typing not yet reported has to reach it first.
        const submit = useCallback(() => {
            debouncedFlushPendingChange.cancel();
            flushSync(flushPendingChange);
            onSubmitRef.current();
        }, [debouncedFlushPendingChange, flushPendingChange, onSubmitRef]);

        const handleUpdate = useCallback(
            ({editor}: {editor: Editor}) => {
                const content = jsonMode ? JSON.stringify(editor.getJSON()) : serializeToMarkdown(editor);
                pendingChangeRef.current = () => {
                    syncedRef.current.value = content;
                    onChangeRef.current(content);
                };
                debouncedFlushPendingChange();
            },
            [debouncedFlushPendingChange, jsonMode],
        );

        const baseExtensions: Extensions = [
            StarterKit.configure({
                heading: {levels: [1, 2, 3, 4, 5, 6], HTMLAttributes: {class: 'markdown__heading'}},
                codeBlock: false,
                link: false,
                bulletList: {HTMLAttributes: {class: 'markdown__list'}},
                orderedList: {HTMLAttributes: {class: 'markdown__list'}},
            }),
            CodeBlockLowlight.configure({
                lowlight,
                HTMLAttributes: {class: 'hljs'},
            }),
            Link.extend({inclusive: () => false}).configure({
                openOnClick: false,
                autolink: true,
                linkOnPaste: true,
            }),
            Placeholder.configure({
                placeholder: () => placeholderRef.current,
                showOnlyCurrent: true,
            }),
            Table.configure({
                resizable: false,
                cellMinWidth: 80,
                HTMLAttributes: {class: 'markdown__table'},
            }),
            TableRow,
            TableCell,
            TableHeader,
            WysiwygImage.configure({hasImageProxy}),
            WysiwygMention,
            OrderedListMarkerWidth,
            EmojiDecorations,
        ];
        if (!jsonMode) {
            baseExtensions.push(Markdown.configure({markedOptions: {gfm: true}}));
        }
        if (extraExtensions?.length) {
            baseExtensions.push(...extraExtensions);
        }

        const onContentErrorRef = useLatest(onContentError);
        const mountedRef = useRef(false);
        const pendingErrorRef = useRef<Error | null>(null);

        // A ref, not state: the handle must report this synchronously, and a
        // consumer reading it from its own onContentError handler runs before any
        // re-render would land.
        const hasContentErrorRef = useRef(false);

        const [initialContent] = useState<string | Record<string, unknown>>(() => {
            if (!jsonMode) {
                return value;
            }
            const {content, error} = parseJsonModeContent(value);
            if (error) {
                hasContentErrorRef.current = true;
                pendingErrorRef.current = error;
            }
            return content;
        });

        const captureContentError = (error: Error) => {
            // Post-mount errors come from consumer-driven commands, not the initial
            // load, so they forward without latching hasContentError.
            if (mountedRef.current) {
                onContentErrorRef.current?.(error);
                return;
            }

            hasContentErrorRef.current = true;
            pendingErrorRef.current = error;
        };

        useEffect(() => {
            mountedRef.current = true;
            if (pendingErrorRef.current) {
                onContentErrorRef.current?.(pendingErrorRef.current);
                pendingErrorRef.current = null;
            }
        }, []);

        const editor = useEditor(
            {
                extensions: baseExtensions,
                content: initialContent,
                contentType: jsonMode ? undefined : 'markdown',
                enableContentCheck: jsonMode,

                // Tiptap emits this from the Editor constructor, which useEditor runs
                // during render — hence the buffering in captureContentError.
                onContentError: ({error}) => captureContentError(error),
                editable: !disabled && !readOnly,
                editorProps: {
                    // A function, not an object: the editor is built once, so a static map
                    // would freeze these at their value on mount.
                    attributes: () => ({
                        ...(id ? {id, 'data-testid': id} : {}),
                        ...(readOnlyRef.current
                            ? {}
                            : {
                                  role: 'textbox',
                                  ...(disabledRef.current ? {'aria-disabled': 'true', 'data-disabled': 'true'} : {'aria-disabled': 'false'}),
                              }),
                    }),
                    handlePaste: (_view, event) => {
                        if (jsonMode) {
                            return false;
                        }

                        const clipboard = event.clipboardData;
                        const text = clipboard?.getData('text/plain');
                        if (!text?.trim()) {
                            return Boolean(clipboard?.files.length);
                        }

                        const html = clipboard?.getData('text/html');
                        if (html?.includes('data-pm-slice')) {
                            return false;
                        }

                        const ed = editorRef.current;
                        if (!ed || ed.isDestroyed) {
                            return false;
                        }

                        const language = getVSCodeLanguage(clipboard?.getData('vscode-editor-data'));
                        if (ed.isActive('codeBlock')) {
                            if (language && !ed.getAttributes('codeBlock').language) {
                                ed.commands.updateAttributes('codeBlock', {language});
                            }
                            return false;
                        }

                        if (language) {
                            event.preventDefault();
                            ed.commands.insertContent({type: 'codeBlock', attrs: {language}, content: [{type: 'text', text}]});
                            return true;
                        }

                        if (!MARKDOWN_PASTE_PATTERNS.test(text)) {
                            return false;
                        }

                        event.preventDefault();
                        if (!insertMarkdown(ed, text)) {
                            ed.commands.insertContent(plainTextContent(text));
                        }
                        return true;
                    },
                    handleKeyDown: (view, event) => {
                        // Detect structural context up front so we can gate the parent
                        // onKeyDown forward: keys like Enter / Shift+Enter inside a
                        // list, blockquote, code block, table, or heading are handled
                        // natively by the editor and must NOT reach the textarea-era
                        // key handler (it rewrites the draft string on Shift+Enter via
                        // isUnhandledLineBreakKeyCombo, which corrupts list state).
                        const {state} = view;
                        const {$from} = state.selection;
                        const parentNode = $from.node($from.depth);
                        const grandparentNode = $from.depth > 1 ? $from.node($from.depth - 1) : null;

                        const insideList = grandparentNode?.type.name === 'listItem';
                        const insideBlockquote =
                            grandparentNode?.type.name === 'blockquote' || ($from.depth > 2 && $from.node($from.depth - 2)?.type.name === 'blockquote');
                        const insideCodeBlock = parentNode.type.name === 'codeBlock';
                        const insideTable = ['tableCell', 'tableHeader'].includes(grandparentNode?.type.name ?? '');
                        const insideHeading = parentNode.type.name === 'heading';

                        const editorOwnsKey = event.key === 'Enter' && (insideList || insideBlockquote || insideCodeBlock || insideTable || insideHeading);

                        const forward = onKeyDownRef.current;
                        if (forward && !editorOwnsKey) {
                            let consumed = false;
                            let propagationStopped = false;
                            const synthetic = {
                                nativeEvent: event,
                                target: view.dom,
                                currentTarget: view.dom,
                                key: event.key,
                                code: event.code,
                                keyCode: event.keyCode,
                                which: event.keyCode,
                                ctrlKey: event.ctrlKey,
                                metaKey: event.metaKey,
                                altKey: event.altKey,
                                shiftKey: event.shiftKey,
                                repeat: event.repeat,
                                get defaultPrevented() {
                                    return consumed;
                                },
                                preventDefault: () => {
                                    consumed = true;
                                    event.preventDefault();
                                },
                                stopPropagation: () => {
                                    propagationStopped = true;
                                    event.stopPropagation();
                                },
                                isDefaultPrevented: () => consumed,
                                isPropagationStopped: () => propagationStopped,
                                persist: () => undefined,
                            };
                            forward(synthetic as unknown as React.KeyboardEvent<HTMLDivElement>);
                            if (consumed) {
                                return true;
                            }
                        }

                        // Shift+Enter inside a list splits the item (new bullet),
                        // matching the legacy WYSIWYG behavior. Without this, Tiptap's
                        // default HardBreak takes over and produces a soft line break.
                        if (event.key === 'Enter' && event.shiftKey && insideList) {
                            event.preventDefault();
                            splitListItem(state.schema.nodes.listItem)(state, view.dispatch);
                            return true;
                        }

                        if (
                            event.key === 'Enter' &&
                            event.shiftKey &&
                            insideBlockquote &&
                            !insideCodeBlock &&
                            !event.metaKey &&
                            !event.ctrlKey &&
                            !event.altKey
                        ) {
                            const ed = editorRef.current;
                            if (ed && !ed.isDestroyed) {
                                event.preventDefault();
                                ed.commands.first(({commands}) => [() => commands.liftEmptyBlock(), () => commands.splitBlock()]);
                                return true;
                            }
                        }

                        // Enter or Shift+Enter inside a heading should exit to a new
                        // Normal paragraph below, not a hard break inside the heading.
                        if (event.key === 'Enter' && insideHeading && !event.metaKey && !event.ctrlKey && !event.altKey) {
                            const ed = editorRef.current;
                            if (ed && !ed.isDestroyed) {
                                event.preventDefault();

                                try {
                                    ed.chain().focus().splitBlock().setNode('paragraph').run();
                                } catch {
                                    ed.chain().focus().splitBlock().run();
                                }
                                return true;
                            }
                        }

                        if (event.key === 'Tab') {
                            const {state} = view;
                            const {$from} = state.selection;
                            const grandparent = $from.depth > 1 ? $from.node($from.depth - 1) : null;
                            if (grandparent && ['tableCell', 'tableHeader'].includes(grandparent.type.name)) {
                                const ed = editorRef.current;
                                if (ed && !ed.isDestroyed) {
                                    event.preventDefault();
                                    if (event.shiftKey) {
                                        ed.chain().goToPreviousCell().run();
                                    } else {
                                        ed.chain().goToNextCell().run();
                                    }
                                    return true;
                                }
                            }
                        }

                        if (event.key === 'ArrowUp' && !event.shiftKey && !event.ctrlKey && !event.metaKey && !event.altKey) {
                            const isEmpty = state.doc.textContent.length === 0 && state.doc.childCount <= 1;
                            if (isEmpty) {
                                event.preventDefault();
                                dispatch(editLatestPost(channelIdRef.current, rootIdRef.current ?? ''));
                                return true;
                            }
                        }

                        if (event.key !== 'Enter') {
                            return false;
                        }

                        const ctrlOrMeta = event.metaKey || event.ctrlKey;

                        if (useCtrlSendRef.current) {
                            if (ctrlOrMeta && !event.shiftKey && !event.altKey) {
                                if (insideCodeBlock || insideTable) {
                                    return false;
                                }
                                event.preventDefault();
                                submit();
                                return true;
                            }
                            return false;
                        }

                        if (sendCodeBlockOnCtrlEnterRef.current && insideCodeBlock) {
                            if (ctrlOrMeta && !event.shiftKey && !event.altKey) {
                                event.preventDefault();
                                submit();
                                return true;
                            }
                            return false;
                        }

                        if (event.shiftKey || ctrlOrMeta || event.altKey) {
                            return false;
                        }

                        if (insideList || insideBlockquote || insideCodeBlock || insideTable || insideHeading) {
                            return false;
                        }

                        event.preventDefault();
                        submit();
                        return true;
                    },
                },
                onFocus: () => onFocusRef.current?.(),
                onBlur: () => onBlurRef.current?.(),
                onUpdate: handleUpdate,

                // Empty deps: keep the editor stable across channel/root changes.
                // Per-channel state is synced imperatively in the effects below.
            },
            [],
        );

        useEffect(() => {
            editorRef.current = editor;
            if (editor && !editor.isDestroyed) {
                moveCursorToEnd(editor);
            }
        }, [editor]);

        useImperativeHandle(
            ref,
            () => ({
                getEditor: () => editorRef.current,
                insertText: (text: string) => {
                    const ed = editorRef.current;
                    if (ed && !ed.isDestroyed && !readOnlyRef.current) {
                        const {state} = ed;
                        const {from} = state.selection;
                        const charBefore = from > 0 ? state.doc.textBetween(from - 1, from) : '';
                        const needsSpace = charBefore.length > 0 && !/\s/.test(charBefore);
                        const content = needsSpace ? ` ${text} ` : `${text} `;
                        ed.chain().focus().insertContent({type: 'text', text: content}).run();
                    }
                },
                appendQuote: (markdown: string) => {
                    const ed = editorRef.current;
                    if (!ed || ed.isDestroyed || readOnlyRef.current) {
                        return;
                    }

                    const quote = formatQuote(markdown);
                    const parsed = quote ? parseMarkdownContent(ed, quote)?.content : undefined;
                    if (!parsed?.length) {
                        return;
                    }

                    const content: JSONContent[] = [
                        ...parsed,
                        {type: 'paragraph'},

                        // The editor hides an empty last paragraph, so the reply goes in the one before it,
                        // matching what pressing Enter twice at the end of a quote produces.
                        {type: 'paragraph'},
                    ];

                    const wasEmpty = ed.isEmpty;

                    // Inside the second to last paragraph, which is followed by the hidden last one
                    ed.chain()
                        .insertContentAt(ed.state.doc.content.size, content)
                        .command(({tr}) => {
                            tr.setSelection(TextSelection.create(tr.doc, tr.doc.content.size - 3));
                            return true;
                        })
                        .focus()
                        .run();

                    // Remove the empty paragraph the editor started with in a separate transaction. Replacing
                    // the paragraph that holds the caret in the one that moves it, as setContent does, leaves
                    // Chrome typing at the start of the document even though the selection looks right.
                    if (wasEmpty) {
                        ed.commands.deleteRange({from: 0, to: ed.state.doc.child(0).nodeSize});
                    }
                },
                focus: () => {
                    const ed = editorRef.current;
                    if (ed && !ed.isDestroyed) {
                        ed.commands.focus();
                    }
                },
                blur: () => {
                    const ed = editorRef.current;
                    if (ed && !ed.isDestroyed) {
                        ed.commands.blur();
                    }
                },
                getInputBox: () => {
                    const ed = editorRef.current;
                    if (ed && !ed.isDestroyed) {
                        return ed.view.dom as HTMLElement;
                    }
                    return null;
                },
                hasContentError: () => hasContentErrorRef.current,
            }),
            [],
        );

        useEffect(() => {
            if (!editor || editor.isDestroyed) {
                return;
            }
            const synced = syncedRef.current;
            const locationChanged = synced.channelId !== channelId || synced.rootId !== rootId;
            if (!locationChanged && synced.value === value) {
                return;
            }

            // Typing not yet reported belongs to the previous channel or thread, and is overridden by a new value for this one.
            debouncedFlushPendingChange.cancel();
            if (locationChanged) {
                flushPendingChange();
            } else {
                pendingChangeRef.current = null;
            }
            syncedRef.current = {value, channelId, rootId};
            onChangeRef.current = onChange;

            if (jsonMode) {
                editor.commands.setContent(parseJsonModeContent(value).content, {emitUpdate: false});
            } else {
                editor.commands.setContent(value, {contentType: 'markdown', emitUpdate: false});
            }
            moveCursorToEnd(editor);
        }, [value, channelId, rootId, onChange, editor, jsonMode, debouncedFlushPendingChange, flushPendingChange]);

        useEffect(() => {
            if (editor && !editor.isDestroyed) {
                editor.setEditable(!disabled && !readOnly, false);
            }
        }, [disabled, readOnly, editor]);

        return (
            <div className={`WysiwygEditor${disabled && !readOnly ? ' WysiwygEditor--disabled' : ''}`}>
                <EditorContent editor={editor} />
                {!readOnly && (
                    <WysiwygSuggestionList
                        editor={editor}
                        channelId={channelId}
                        rootId={rootId}
                        onSubmit={submit}
                    />
                )}
            </div>
        );
    },
);

WysiwygEditor.displayName = 'WysiwygEditor';

export default WysiwygEditor;
