// How often Scrinium looks at a server. The server has the same list in internal/pace.

const paces = [1, 2, 5, 15, 30, 60];

/** What can be chosen, if the administrator has set a limit. */
export const allowedPaces = (limit: number) => paces.filter((n) => n >= limit);

/** What counts for someone who chose it before there was the limit. 0 is no choice, and stays. */
export const inForce = (minutes: number, limit: number) => (minutes === 0 ? 0 : Math.max(minutes, limit));

/** For calendars from an address. 0 is as often as the file says. */
export const feedPaces = [0, 60, 360, 1440];
