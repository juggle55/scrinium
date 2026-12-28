import { installPrompt, installWay, thisDevice } from "../install";
import { t } from "../i18n";
import { Button } from "../ui/Button";
import { Section } from "./Section";

/** Installing Scrinium on this device. */
export default function AppArea() {
  const offer = installPrompt.use();
  const way = installWay(thisDevice(!!offer));
  return (
    <Section title={t.app.installing} about={way !== "installed" && t.app.about}>
      {way === "button" ? (
        <Button
          kind="main"
          onClick={() => {
            void offer?.prompt();
            installPrompt.set(null); // it works only once
          }}
        >
          {t.app.install}
        </Button>
      ) : (
        <p>{t.app.ways[way]}</p>
      )}
    </Section>
  );
}
