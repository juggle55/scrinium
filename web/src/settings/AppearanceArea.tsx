import { useQuery } from "@tanstack/react-query";
import { t } from "../i18n";
import { Failure } from "../parts";
import { localesQuery } from "../queries";
import { knownTheme, themes, useShown, type Shown } from "../themes";
import { Check, Field, Select } from "../ui/Field";
import { Section } from "./Section";
import { usePreferences } from "./usePreferences";

const modes = ["system", "light", "dark"] as const;
/** A theme without a name in the language files is called what its file is called. */
const nameOf = (id: string) => (t.themes as Record<string, string>)[id] ?? id;

/** The theme, light or dark, and the language. App.tsx shows what is chosen. */
export default function AppearanceArea() {
  const { preferences, save, failure } = usePreferences();
  const locales = useQuery(localesQuery).data;
  const { mode } = useShown();
  if (!preferences) {
    return null;
  }
  const chosen = knownTheme(preferences.theme);
  return (
    <>
      {failure && <Failure>{failure}</Failure>}
      <Section title={t.appearance.theme}>
        <div role="radiogroup" aria-label={t.appearance.theme} className="flex flex-wrap gap-x-4 gap-y-2">
          {themes.map((id) => (
            <label key={id} className="group w-40 cursor-pointer max-md:w-[calc(50%-0.5rem)]">
              <span
                className={`block overflow-hidden rounded-control border-2 group-has-focus-visible:outline-2 group-has-focus-visible:outline-offset-2 group-has-focus-visible:outline-focus ${
                  id === chosen ? "border-accent" : "border-line"
                }`}
              >
                <Preview theme={id} mode={mode} />
              </span>
              <span className="flex min-h-11 items-center gap-2.5">
                <input type="radio" name="theme" className="size-4 shrink-0" checked={id === chosen} onChange={() => save({ theme: id })} />
                {nameOf(id)}
              </span>
            </label>
          ))}
        </div>
      </Section>
      <Section title={t.appearance.mode}>
        <div role="radiogroup" aria-label={t.appearance.mode} className="flex flex-wrap gap-x-6">
          {modes.map((mode) => (
            <Check key={mode} type="radio" name="mode" checked={mode === preferences.colorMode} onChange={() => save({ colorMode: mode })}>
              {t.appearance.modes[mode]}
            </Check>
          ))}
        </div>
      </Section>
      <Section title={t.settings.language}>
        <Field label={t.settings.languageOf} note={t.settings.languageNote}>
          <Select className="max-w-80" value={preferences.language} onChange={(e) => save({ language: e.target.value })}>
            <option value="">{t.settings.automatic}</option>
            {locales?.map(({ code, name }) => (
              <option key={code} value={code} lang={code}>
                {name}
              </option>
            ))}
          </Select>
        </Field>
      </Section>
    </>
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
