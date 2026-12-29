import { t } from "./i18n";
import type { AccountIcon } from "./api";
import { Avatar } from "./ui/Avatar";
import type { IconName } from "./ui/icons.ts";
import { symbols } from "./ui/symbols.ts";

type Props = { value: AccountIcon; onChange: (icon: AccountIcon) => void; /** What is in the button without an icon, and its colour. */ initials: string; color: string };

/** The compiler says here if the server knows an icon that has no drawing. */
const drawings: Record<Exclude<AccountIcon, "">, IconName> = symbols;
const names = Object.keys(drawings) as (keyof typeof drawings)[];

/** The letter or an icon for the round button of an account, as it will look. The arrow keys lead from one to the next. */
export default function SymbolPicker({ value, onChange, initials, color }: Props) {
  return (
    <fieldset>
      <legend className="text-14 font-medium">{t.account.icon}</legend>
      <div className="-ml-2 flex flex-wrap items-center">
        {(["", ...names] as const).map((name) => {
          const label = name ? t.account.icons[name] : t.account.firstLetter;
          return (
            <label key={name} title={label} className="relative flex size-11 cursor-pointer items-center justify-center rounded-row outline-focus has-focus-visible:outline-2 max-md:size-12">
              <input type="radio" name="icon" aria-label={label} checked={value === name} onChange={() => onChange(name)} className="peer sr-only" />
              <span className="flex rounded-full outline-offset-2 outline-focus peer-checked:outline-2">
                <Avatar initials={initials} symbol={name} color={color} size={28} />
              </span>
            </label>
          );
        })}
      </div>
    </fieldset>
  );
}
