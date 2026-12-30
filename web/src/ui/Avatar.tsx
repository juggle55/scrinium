import { useState } from "react";
import { useShades } from "../themes";
import { onButton, palette } from "../themes/data.ts";
import { Icon } from "./Icon";
import { drawingOf } from "./symbols.ts";

type Props = {
  /** One or two letters. */
  initials: string;
  /** In place of them: the name of an icon that the user has chosen for an account, see symbols.ts. */
  symbol?: string;
  /** In place of both: the address of a picture that the user has chosen for an account. Its colour shows where one can see through. */
  picture?: string;
  /** Of the account. People without one get one of the usual colours by their name, always the same. */
  color?: string;
  name?: string;
  /** The address of a photo. */
  photo?: string;
  /** What the photo shows, for screen readers, if that is not only decoration. */
  label?: string;
  /** In pixels: 40 for people, 28 in the column, 32 in the drawer, 20 in lists. */
  size?: number;
  /** Belongs to someone else, who shares it. */
  shared?: boolean;
  className?: string;
};

/** Always the same colour for the same name. */
export function colorOf(name: string): string {
  let sum = 0;
  for (const letter of name.trim().toLowerCase()) {
    sum = (sum * 31 + letter.codePointAt(0)!) % 9973;
  }
  return palette[sum % palette.length];
}

/** An account, a person, or their photo. What is around it says who that is. */
export function Avatar({ initials, symbol, picture, color, name = initials, photo, label = "", size = 40, shared = false, className = "" }: Props) {
  const [failed, setFailed] = useState("");
  const shades = useShades();
  const round = { width: size, height: size };
  const drawing = drawingOf(symbol);
  const shown = photo && failed !== photo;
  const pictured = picture && failed !== picture;
  return (
    <span aria-hidden={!shown || !label} className={`relative inline-flex shrink-0 ${className}`} style={round}>
      {shown ? (
        <img key={photo} src={photo} alt={label} decoding="async" onError={() => setFailed(photo)} className="size-full rounded-full object-cover" />
      ) : (
        <span
          className="flex size-full items-center justify-center rounded-full font-semibold"
          style={{ backgroundColor: shades(color ?? colorOf(name)).button, color: onButton, fontSize: Math.round(size * (initials.length > 1 ? 0.35 : 0.39) + (size < 40 ? 1.5 : 0)) }}
        >
          {pictured ? (
            <img key={picture} src={picture} alt="" decoding="async" draggable={false} onError={() => setFailed(picture)} className="size-full rounded-full" />
          ) : drawing ? (
            <Icon name={drawing} size={Math.round(size * (size < 24 ? 0.65 : 0.6))} stroke={size < 36 && size > 20 ? 2 : undefined} />
          ) : (
            initials
          )}
        </span>
      )}
      {shared && (
        <span className={`absolute -right-1 -bottom-1 flex items-center justify-center rounded-full border-2 border-(--around,var(--surface-rail)) bg-shared text-on-shared ${size < 40 ? "size-4.5" : "size-5"}`}>
          <Icon name="shared" size={size < 40 ? 10 : 12} />
        </span>
      )}
    </span>
  );
}
