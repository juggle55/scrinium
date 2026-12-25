import { installPrompt, installWay, thisDevice } from "./install";
import { t } from "./i18n";
import { primaryButton } from "./ui/classes";

/** Installing Scrinium on this device. */
export default function AppSettings() {
  const offer = installPrompt.use();
  const way = installWay(thisDevice(!!offer));
  return (
    <section className="space-y-2 pt-6">
      <h2 className="text-16 font-semibold">{t.app.title}</h2>
      {way !== "installed" && <p className="text-14 text-muted">{t.app.about}</p>}
      {way === "button" ? (
        <button
          type="button"
          className={primaryButton}
          onClick={() => {
            void offer?.prompt();
            installPrompt.set(null); // it works only once
          }}
        >
          {t.app.install}
        </button>
      ) : (
        <p className="text-14">{t.app.ways[way]}</p>
      )}
    </section>
  );
}
