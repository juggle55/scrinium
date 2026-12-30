import { useRef, useState, type ReactNode } from "react";
import { t } from "./i18n";
import type { AccountIcon } from "./api";
import { accountPicture, accountPictures, ownDrawing } from "./images";
import { Failure } from "./parts";
import { Avatar } from "./ui/Avatar";
import { Button } from "./ui/Button";
import type { IconName } from "./ui/icons.ts";
import { drawingFile, providerDrawings } from "./ui/providers.ts";
import { symbols } from "./ui/symbols.ts";

type Props = {
  value: AccountIcon;
  onChange: (icon: AccountIcon) => void;
  /** The address of the picture that the account has now. */
  stored?: string;
  /** Another one as PNG in base64, "" for none any more, or undefined for the stored one. */
  picture: string | undefined;
  onPicture: (picture: string | undefined) => void;
  /** What is in the button without an icon, and its colour. */
  initials: string;
  color: string;
};

/** The compiler says here if the server knows an icon that has no drawing. */
const drawings: Record<Exclude<AccountIcon, "">, IconName> = symbols;
const names = Object.keys(drawings) as (keyof typeof drawings)[];

/** The letter, an icon or a picture for the round button of an account, as it will look. The arrow keys lead from one to the next. */
export default function SymbolPicker({ value, onChange, stored, picture, onPicture, initials, color }: Props) {
  const [failed, setFailed] = useState(false);
  /** The last one that was chosen here. It stays to choose from. */
  const [chosen, setChosen] = useState<string>();
  const file = useRef<HTMLInputElement>(null);
  const shown = picture === undefined ? !!stored : picture !== "";
  const offered = chosen ? `data:image/png;base64,${chosen}` : stored;
  const take = async (made: Promise<string>) => {
    try {
      const next = await made;
      setChosen(next);
      onPicture(next);
      setFailed(false);
    } catch {
      setFailed(true);
    }
  };
  const choice = (label: string, checked: boolean, choose: () => void, button: ReactNode) => (
    <label key={label} title={label} className="relative flex size-11 cursor-pointer items-center justify-center rounded-row outline-focus has-focus-visible:outline-2 max-md:size-12">
      <input type="radio" name="icon" aria-label={label} checked={checked} onChange={choose} className="peer sr-only" />
      <span className="flex rounded-full outline-offset-2 outline-focus peer-checked:outline-2">{button}</span>
    </label>
  );
  return (
    <fieldset className="min-w-0">
      <legend className="text-14 font-medium">{t.account.icon}</legend>
      <div className="-ml-2 flex flex-wrap items-center">
        {(["", ...names] as const).map((name) =>
          choice(
            name ? t.account.icons[name] : t.account.firstLetter,
            !shown && value === name,
            () => {
              onChange(name);
              onPicture(stored ? "" : undefined);
            },
            <Avatar initials={initials} symbol={name} color={color} size={28} />,
          ),
        )}
        {offered && choice(t.account.picture, shown, () => onPicture(chosen), <Avatar initials={initials} picture={offered} color={color} size={28} />)}
      </div>
      <p className="mt-3 text-13 text-muted">{t.account.drawings}</p>
      <div className="-ml-2 flex flex-wrap items-center">
        {Object.entries(providerDrawings).map(([name, drawing]) => {
          const svg = drawingFile(drawing);
          const label = t.account.drawingFor({ name });
          return (
            <button key={name} type="button" aria-label={label} title={label} onClick={() => void take(ownDrawing(svg))} className="flex size-11 items-center justify-center rounded-row hover:bg-selected/50 max-md:size-12">
              <Avatar initials={initials} picture={`data:image/svg+xml,${encodeURIComponent(svg)}`} color={color} size={28} />
            </button>
          );
        })}
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-x-4 gap-y-2">
        <Button icon="image" onClick={() => file.current?.click()}>
          {t.account.choosePicture}
        </Button>
        <p className="min-w-0 flex-1 basis-60 text-13 text-muted">{t.account.pictureNote}</p>
      </div>
      {failed && <Failure className="mt-2">{t.account.noPicture}</Failure>}
      <input
        ref={file}
        type="file"
        hidden
        aria-label={t.account.choosePicture}
        accept={accountPictures}
        onChange={(e) => {
          const [one] = e.target.files ?? [];
          if (one) {
            void take(accountPicture(one));
          }
          e.target.value = ""; // so that the same file can be chosen again
        }}
      />
    </fieldset>
  );
}
