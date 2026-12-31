import { t } from "../i18n";
import { Failure } from "../parts";
import { Check, Field, Select } from "../ui/Field";
import ImageSettings from "./ImageSettings";
import { Section } from "./Section";
import TagSettings from "./TagSettings";
import TemplateSettings from "./TemplateSettings";
import { usePreferences } from "./usePreferences";

/** How messages are read and written. */
export default function MailArea() {
  const { preferences, save, failure } = usePreferences();
  if (!preferences) {
    return null;
  }
  return (
    <>
      {failure && <Failure>{failure}</Failure>}
      <Section title={t.settings.reading}>
        <div>
          <Check checked={preferences.markSeenOnOpen} onChange={(e) => save({ markSeenOnOpen: e.target.checked })}>
            {t.settings.markSeen}
          </Check>
          <Check checked={preferences.conversations} note={t.settings.conversationsNote} onChange={(e) => save({ conversations: e.target.checked })}>
            {t.settings.conversations}
          </Check>
        </div>
      </Section>
      <Section title={t.settings.writing}>
        <Check checked={preferences.formatting} note={t.settings.formattingNote} onChange={(e) => save({ formatting: e.target.checked })}>
          {t.settings.formatting}
        </Check>
        <Field label={t.settings.undo} note={t.settings.undoNote}>
          <Select className="max-w-80" value={preferences.undoSeconds} onChange={(e) => save({ undoSeconds: Number(e.target.value) })}>
            {[0, 5, 10, 20, 30].map((n) => (
              <option key={n} value={n}>
                {n === 0 ? t.settings.undoOff : t.settings.undoSeconds({ n })}
              </option>
            ))}
          </Select>
        </Field>
      </Section>
      <TagSettings />
      <TemplateSettings formatting={preferences.formatting} />
      <ImageSettings />
    </>
  );
}
