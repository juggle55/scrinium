import type { ComponentProps, ReactElement } from "react";
import { Dot } from "./Dot";
import { Icon } from "./Icon";
import type { IconName } from "./icons.ts";

type Props = Omit<ComponentProps<"button">, "children"> & {
  /** Or something else in its place, such as an Avatar. */
  icon: IconName | ReactElement;
  name: string;
  /** What is behind it, in one line or two. */
  detail?: string;
  /** Something there needs the user. What screen readers say about it. */
  alert?: string;
};

/** An entry of a list that leads to a page of its own. 68 px high. */
export function EntryRow({ icon, name, detail, alert, className = "", ...rest }: Props) {
  return (
    <button type="button" className={`flex min-h-17 w-full items-center gap-3.5 border-b border-line-soft px-4.5 py-2.5 text-left focus-visible:-outline-offset-2 md:hover:bg-selected/40 active:bg-selected/40 ${className}`} {...rest}>
      {typeof icon === "string" ? <Icon name={icon} size={22} className="text-icon" /> : icon}
      <span className="min-w-0 flex-1">
        <span className="block text-15 font-semibold">{name}</span>
        {detail && <span className="block text-13 text-muted">{detail}</span>}
      </span>
      {alert && <Dot alert size={10} label={alert} />}
      <Icon name="chevronRight" size={16} className="text-muted" />
    </button>
  );
}
