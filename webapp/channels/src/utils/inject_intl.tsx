// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import hoistNonReactStatics from 'hoist-non-react-statics';
import React, {useContext} from 'react';
import {IntlContext} from 'react-intl';
import type {IntlShape} from 'react-intl';

// react-intl 10 removed injectIntl in favor of useIntl. This is a drop-in replacement for the class components that
// still receive intl as a prop. Prefer useIntl in function components.

export type WrappedComponentProps = {
    intl: IntlShape;
};

export type WithIntlProps<P> = Omit<P, keyof WrappedComponentProps> & {
    forwardedRef?: React.Ref<any>;
};

type Options<ForwardRef extends boolean> = {
    forwardRef?: ForwardRef;
};

function getDisplayName(Component: React.ComponentType<any>) {
    return Component.displayName || Component.name || 'Component';
}

export function injectIntl<P extends WrappedComponentProps>(
    WrappedComponent: React.ComponentType<P>,
    options?: Options<false>,
): React.FC<WithIntlProps<P>> & {WrappedComponent: React.ComponentType<P>};
export function injectIntl<P extends WrappedComponentProps, T extends React.ComponentType<P> = any>(
    WrappedComponent: React.ComponentType<P>,
    options: Options<true>,
): React.ForwardRefExoticComponent<React.PropsWithoutRef<WithIntlProps<React.PropsWithChildren<P>>> & React.RefAttributes<T>> & {WrappedComponent: React.ComponentType<P>};
export function injectIntl<P extends WrappedComponentProps>(
    WrappedComponent: React.ComponentType<P>,
    options?: Options<boolean>,
) {
    const forwardRef = options?.forwardRef ?? false;

    const WithIntl = (props: WithIntlProps<P>) => {
        const intl = useContext(IntlContext);
        if (!intl) {
            throw new Error('[React Intl] Could not find required `intl` object. <IntlProvider> needs to exist in the component ancestry.');
        }

        const {forwardedRef, ...rest} = props;

        return (
            <WrappedComponent
                {...(rest as unknown as P)}
                intl={intl}
                ref={forwardRef ? forwardedRef : undefined}
            />
        );
    };
    WithIntl.displayName = `injectIntl(${getDisplayName(WrappedComponent)})`;
    WithIntl.WrappedComponent = WrappedComponent;

    if (forwardRef) {
        const WithIntlForwardRef = React.forwardRef<unknown, WithIntlProps<P>>((props, ref) => (
            <WithIntl
                {...(props as WithIntlProps<P>)}
                forwardedRef={ref}
            />
        ));
        WithIntlForwardRef.displayName = WithIntl.displayName;
        return hoistNonReactStatics(Object.assign(WithIntlForwardRef, {WrappedComponent}), WrappedComponent);
    }

    return hoistNonReactStatics(WithIntl, WrappedComponent);
}
