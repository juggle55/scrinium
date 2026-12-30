import { useId, type Ref } from "react";
import { useQuery } from "@tanstack/react-query";
import { t } from "../i18n";
import type { Step } from "../presets";
import { loadUser, meKey } from "../session";
import { LinkButton } from "../ui/Button";
import { warningBox } from "../ui/classes";

/** Some texts have the name of the provider in them, and are for several. */
function say(step: Step["text"], name: string): string {
  const text = t.account.steps[step];
  return typeof text === "function" ? text({ name }) : text;
}

const elsewhere = { target: "_blank", rel: "noreferrer" };

/** What has to be done at a provider before its account can be added, with the pages for it. */
export function ProviderSteps({ ref, name, steps, work }: { ref?: Ref<HTMLElement>; name: string; steps: Step[]; /** It is the domain of a company or a school. */ work: boolean }) {
  const heading = useId();
  return (
    <section ref={ref} aria-labelledby={heading} data-steps className="space-y-3 rounded-card border border-line-strong p-4">
      <h2 id={heading} className="text-15 font-semibold">
        {t.account.stepsFor({ name })}
      </h2>
      <ol className="space-y-2">
        {steps.map(({ text, link }, i) => (
          <li key={text} className="flex items-baseline gap-2.5">
            <span className="w-4 shrink-0 font-semibold text-muted tabular-nums">{i + 1}.</span>
            <div className="flex min-w-0 flex-1 flex-wrap items-baseline gap-x-3 gap-y-2">
              <p className="min-w-0 basis-60 grow">{say(text, name)}</p>
              {link && (
                <LinkButton href={link.to} {...elsewhere}>
                  {t.account.stepLinks[link.label]}
                </LinkButton>
              )}
            </div>
          </li>
        ))}
      </ol>
      {work && <p className="text-13 text-muted">{t.account.workGoogle}</p>}
    </section>
  );
}

const setup = "https://github.com/juggle55/scrinium/blob/main/docs/oauth.md#microsoft";

/** Microsoft needs that Scrinium is registered there, which only administrators can do. */
export function MicrosoftMissing() {
  const admin = useQuery({ queryKey: meKey, queryFn: loadUser, staleTime: Infinity }).data?.admin;
  return (
    <div className={`space-y-3 ${warningBox}`}>
      <p>{admin ? t.account.microsoftAdmin : t.account.microsoftMissing}</p>
      {admin && (
        <LinkButton href={setup} {...elsewhere}>
          {t.account.microsoftHow}
        </LinkButton>
      )}
    </div>
  );
}
