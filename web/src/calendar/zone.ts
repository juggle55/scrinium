/** Asked each time, because it can change while the page is open. */
export const currentZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone;
