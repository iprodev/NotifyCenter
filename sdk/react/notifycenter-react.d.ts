// Type definitions for the NotifyCenter React wrapper.
// https://github.com/iprodev/NotifyCenter (MIT License)
//
// The browser SDK's own types are in notifycenter.d.cts (web/sdk/notifycenter.d.ts in the
// repository); keep that file next to this one.

import type * as React from 'react';

type SDK = typeof import('./notifycenter.cjs');

/** The browser SDK's options: key, server, user, userHash, locale, theme, … */
export type InitOptions = import('./notifycenter.cjs').InitOptions;
/** The running widget. */
export type Instance = import('./notifycenter.cjs').Instance;
/** A notification as the user sees it. */
export type Item = import('./notifycenter.cjs').Item;
export type PushState = import('./notifycenter.cjs').PushState;

export const VERSION: string;

export interface NotifyCenterProviderProps {
  /**
   * The browser SDK's options; `key` is required. A new user, locale, tags
   * or version is applied to the running widget; any other change starts
   * it again. Callbacks may change freely.
   */
  options: InitOptions;
  /** The SDK itself, when you bundle it instead of loading it from the server. */
  sdk?: Pick<SDK, 'init'>;
  /** Called when the SDK cannot be loaded, and for the widget's own errors. */
  onError?: (error: Error) => void;
  children?: React.ReactNode;
}

/** Starts NotifyCenter for the components below it and stops it when it unmounts. */
export function NotifyCenterProvider(props: NotifyCenterProviderProps): React.ReactElement;

/** The running widget, or null until it has started. */
export function useNotifyCenter(): Instance | null;

export interface Notifications {
  items: readonly Item[];
  unread: number;
  /** False until the first answer of the server. */
  loaded: boolean;
  /** Set when the SDK could not be loaded. */
  error: Error | null;
  markRead(id: string): void;
  markUnread(id: string): void;
  markAllRead(): Promise<unknown>;
  dismiss(id: string): void;
  /** Records a click, for the notification's stats. */
  click(id: string): void;
  refresh(): Promise<void>;
  /** Opens, closes or toggles the widget's inbox panel. */
  open(): void;
  close(): void;
  toggle(): void;
}

/** The user's notifications, kept up to date. */
export function useNotifications(): Notifications;

export interface Push {
  /** null until known. */
  state: PushState | null;
  /** Call from a click. Resolves to false when the user did not allow notifications. */
  subscribe(): Promise<boolean>;
  unsubscribe(): Promise<void>;
}

/** Push notifications in this browser. */
export function usePush(): Push;

/** Where the widget puts its bell. Props go to the element. */
export function NotificationBell(props: React.HTMLAttributes<HTMLSpanElement>): React.ReactElement;
