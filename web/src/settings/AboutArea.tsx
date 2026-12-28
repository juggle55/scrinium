import { useQuery } from "@tanstack/react-query";
import { t } from "../i18n";
import licenses from "../licenses.json" with { type: "json" };
import { statusQuery } from "../queries";
import { LinkButton } from "../ui/Button";
import { Section } from "./Section";

const source = "https://github.com/juggle55/scrinium";
const elsewhere = { target: "_blank", rel: "noreferrer" };

/** Without the "v", and without versions that are only a date and a commit: the file has them. */
const short = (version: string) => (version.startsWith("v0.0.0-") ? "" : version.replace(/^v/, ""));

/** What Scrinium is, its version and licence, those of what is in it, and where the name comes from. */
export default function AboutArea() {
  const status = useQuery(statusQuery).data;
  return (
    <>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
        <img src="/icon.svg" alt="" className="size-24" />
        <div className="min-w-0 flex-1 basis-60">
          <p className="text-22 font-bold">Scrinium</p>
          <p>{t.about.what}</p>
          {/* The space is there from the start, so nothing moves when the answer arrives. */}
          <p className="mt-1 min-h-5 text-muted">{status && [t.about.version({ version: short(status.version) }), t.about.database({ version: String(status.schemaVersion) })].join(" · ")}</p>
        </div>
      </div>
      <Section title={t.about.licence} about={t.about.free}>
        <details>
          <summary className="flex min-h-11 w-fit cursor-pointer items-center text-accent underline max-md:min-h-12">{t.about.text}</summary>
          <p lang="en" className="rounded-card border border-line p-4 text-13 whitespace-pre-line">
            {/* Lines end where the paragraphs do, not where the file breaks them. */}
            {licenses.own.replace(/([^\n])\n(?!\n)/g, "$1 ")}
          </p>
        </details>
        <LinkButton href={source} icon="code" {...elsewhere}>
          {t.about.source}
        </LinkButton>
      </Section>
      <Section title={t.about.name}>
        <div className="flex flex-wrap items-center gap-x-6 gap-y-4">
          <img src="/capsa.svg" alt="" loading="lazy" className="size-50" />
          <p className="min-w-0 flex-1 basis-60">{t.about.nameText}</p>
        </div>
      </Section>
      <Section title={t.about.others} about={t.about.othersNote}>
        <ul className="grid gap-x-8 gap-y-1.5 text-14 @lg:grid-cols-2">
          {licenses.parts.map(({ name, version, licence }) => (
            <li key={name} className="flex items-baseline justify-between gap-3">
              <span className="min-w-0 break-words">
                {name.replace(/^github\.com\//, "")} <span className="text-muted">{short(version)}</span>
              </span>
              <span className="shrink-0 text-13 text-muted">{licence}</span>
            </li>
          ))}
        </ul>
        <p>{t.about.radicale}</p>
        <LinkButton href="/licenses.txt" {...elsewhere}>
          {t.about.all}
        </LinkButton>
      </Section>
    </>
  );
}
