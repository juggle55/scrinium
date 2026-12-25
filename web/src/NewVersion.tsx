import { t } from "./i18n";
import { newVersion } from "./install";
import { leave } from "./router";

/** Offers to load the new version. A page with something unsaved asks or stores it before it is left. */
export function NewVersion() {
  if (!newVersion.use()) {
    return null;
  }
  return (
    <p role="status" className="flex shrink-0 items-center justify-center gap-3 bg-accent px-4 py-2 text-14 text-on-accent">
      {t.app.newVersion}
      <button type="button" onClick={() => leave(() => window.location.reload())} className="min-h-11 px-2 font-semibold underline">
        {t.app.load}
      </button>
    </p>
  );
}
