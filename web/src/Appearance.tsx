import { useMutation, useQuery } from "@tanstack/react-query";
import { api, type Preferences } from "./api";
import { t } from "./i18n";
import { Failure } from "./parts";
import { preferencesQuery, updateNow } from "./queries";
import { knownTheme, themes, useShown, type Shown } from "./themes";

const modes = ["system", "light", "dark"] as const;
/** A theme without a name in the language files is called what its file is called. */
const nameOf = (id: string) => (t.themes as Record<string, string>)[id] ?? id;

/** The theme, and light or dark. App.tsx shows what is chosen. */
export default function Appearance() {
  const preferences = useQuery(preferencesQuery).data;
  const { mode } = useShown();
  const save = useMutation({
    mutationFn: (change: Partial<Preferences>) =>
      updateNow(preferencesQuery.queryKey, (old) => ({ ...old, ...change }), () => api.updatePreferences(change)),
  });
  if (!preferences) {
    return null;
  }
  const chosen = knownTheme(preferences.theme);
  return (
    <section className="space-y-4 pt-6">
      <h2 className="text-16 font-semibold">{t.appearance.title}</h2>
      <fieldset>
        <legend className="text-14 font-medium">{t.appearance.theme}</legend>
        <div className="mt-2 flex flex-wrap gap-3">
          {themes.map((id) => (
            <label key={id} className="group w-36 cursor-pointer text-14">
              <span
                className={`block overflow-hidden rounded-control border-2 group-has-focus-visible:outline-2 group-has-focus-visible:outline-offset-2 group-has-focus-visible:outline-focus ${
                  id === chosen ? "border-accent" : "border-line"
                }`}
              >
                <Preview theme={id} mode={mode} />
              </span>
              <span className="mt-1.5 flex items-center gap-2">
                <input type="radio" name="theme" checked={id === chosen} onChange={() => save.mutate({ theme: id })} />
                {nameOf(id)}
              </span>
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend className="text-14 font-medium">{t.appearance.mode}</legend>
        <div className="mt-2 flex flex-wrap gap-x-5 gap-y-2 text-14">
          {modes.map((mode) => (
            <label key={mode} className="flex items-center gap-2">
              <input type="radio" name="mode" checked={mode === preferences.colorMode} onChange={() => save.mutate({ colorMode: mode })} />
              {t.appearance.modes[mode]}
            </label>
          ))}
        </div>
      </fieldset>
      {save.isError && <Failure>{t.thatFailed({ reason: save.error.message })}</Failure>}
    </section>
  );
}

/** Folders, a message and the main button, in the colours of a theme. */
function Preview({ theme, mode }: Shown) {
  return (
    <span aria-hidden data-theme={theme} data-mode={mode} className="flex h-20 bg-surface-read text-text">
      <span className="w-4 bg-surface-rail" />
      <span className="w-9 space-y-1.5 border-r border-line bg-surface-side p-1.5">
        <span className="block h-2 rounded-full bg-selected" />
        <span className="block h-1 rounded-full bg-folder-sent" />
        <span className="block h-1 rounded-full bg-folder-archive" />
      </span>
      <span className="flex flex-1 flex-col justify-between p-2">
        <span className="text-16 font-semibold">
          Aa <span className="font-normal text-muted">Aa</span>
        </span>
        <span className="self-end rounded-row bg-accent px-2 text-11 text-on-accent">Aa</span>
      </span>
    </span>
  );
}
