import { Count } from "./Count";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";
import { tones } from "./tones.ts";

/** The colour of the name while a part is chosen. */
const chosen = { mail: "text-mail-text", calendar: "text-calendar-text", contacts: "text-contacts-text", tasks: "text-tasks-text" };

export type Part = {
  part: keyof typeof chosen;
  icon: IconName;
  label: string;
  current: boolean;
  count?: number;
  countLabel?: string;
  onSelect: () => void;
};

/** On phones: the parts of Scrinium, in reach of the thumb. */
export function BottomBar({ label, parts }: { label: string; parts: Part[] }) {
  return (
    <nav aria-label={label} className="flex shrink-0 border-t border-line bg-surface-rail pb-[env(safe-area-inset-bottom)]">
      {parts.map(({ part, icon, label, current, count = 0, countLabel = "", onSelect }) => (
        <button
          key={part}
          type="button"
          aria-label={count > 0 ? `${label}, ${countLabel}` : undefined}
          aria-current={current ? "page" : undefined}
          onClick={onSelect}
          className={`flex h-17 min-w-0 flex-1 flex-col items-center gap-1 pt-2.5 text-12 focus-visible:-outline-offset-2 ${current ? `font-semibold ${chosen[part]}` : "font-medium text-icon"}`}
        >
          <span className={`relative flex h-7.5 w-14 items-center justify-center rounded-full ${tones[part]} ${current ? "bg-selected" : ""}`}>
            <Icon name={icon} size={22} />
            {count > 0 && (
              <Count small label={countLabel} className="absolute -top-1 left-8.5">
                {count}
              </Count>
            )}
          </span>
          <span className="max-w-full truncate px-1">{label}</span>
        </button>
      ))}
    </nav>
  );
}
