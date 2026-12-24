// Generated from the Go code by `make types`. Do not edit.

// One function for each route, named like its handler in internal/server. Where the
// answer is not JSON, it returns the address.

import { request, withQuery } from "./api.ts";
import type {
  Locale,
  PageVisibility,
  Status,
} from "./apiTypes.ts";

/** healthz reports whether the process is up and the database answers. */
export const healthzUrl = () => "/healthz";

/** listLocales names the languages that users can choose. */
export const listLocales = () =>
  request<Locale[]>("GET", "/locales/");

/** getLocale answers with everything of one language. */
export const getLocaleUrl = (file: string) => `/locales/${encodeURIComponent(file)}`;

/** status tells the frontend what this installation can do, and its version. */
export const status = () =>
  request<Status>("GET", "/api/v1/status");

/**
 * events streams changes to the browser as server-sent events. Whatever happened before the
 * stream opened is not repeated, so the browser reloads its data on every (re)connect.
 */
export const eventsUrl = (query: { page?: string } = {}) => withQuery("/api/v1/events", query);

export const setVisibility = (body: PageVisibility) =>
  request<void>("POST", "/api/v1/visibility", body);
