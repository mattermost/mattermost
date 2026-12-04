// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {MessageDescriptor, NoMessageValues, TypedMessageDescriptor} from 'react-intl';

// react-intl's defineMessage(s) type a message's values only from an explicit type argument. These look the values up
// by message ID in the FormatjsIntl.MessageArguments registry generated from en.json (i18n/message_arguments.d.ts),
// so messages need no annotation. A message whose ID is not a string literal stays untyped.

type Registry = FormatjsIntl.MessageArguments;

type Typed<D extends MessageDescriptor> =
    D extends {id: infer I extends string} ? (
        string extends I ? D :
            I extends keyof Registry ? D & TypedMessageDescriptor<Registry[I]> : D & TypedMessageDescriptor<NoMessageValues>
    ) : D;

export function defineMessage<const D extends MessageDescriptor>(message: D): Typed<D> {
    return message as Typed<D>;
}

export function defineMessages<const M extends Record<string, MessageDescriptor>>(messages: M): {readonly [K in keyof M]: Typed<M[K]>} {
    return messages as {readonly [K in keyof M]: Typed<M[K]>};
}
