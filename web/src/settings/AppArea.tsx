import { useQuery } from "@tanstack/react-query";
import { installPrompt, installWay, thisDevice } from "../install";
import { t } from "../i18n";
import { statusQuery } from "../queries";
import { Button } from "../ui/Button";
import { Section } from "./Section";

/** Installing Scrinium on this device, and its version. */
export default function AppArea() {
  const offer = installPrompt.use();
  const way = installWay(thisDevice(!!offer));
  const version = useQuery(statusQuery).data?.version;
  return (
    <>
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
      <Section title={t.app.version}>{version && <p>Scrinium {version}</p>}</Section>
    </>
  );
}
