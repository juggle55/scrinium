import type { ComponentProps } from "react";
import { t } from "../i18n";
import { Field, Input } from "./Field";
import { IconButton } from "./IconButton";

type Props = Omit<ComponentProps<"input">, "type"> & {
  label: string;
  /** Whether it can be read. The form hides it again before it is sent, so that browsers know what to store. */
  shown: boolean;
  onShow: (shown: boolean) => void;
};

/** A field for a password, with a button that shows it. The button is not in the label, or it would be part of the name of the field. */
export function PasswordField({ label, shown, onShow, ...rest }: Props) {
  return (
    <div className="relative">
      <Field label={label}>
        <Input type={shown ? "text" : "password"} autoCapitalize="none" autoCorrect="off" spellCheck={false} className="pr-12 max-md:pr-13" {...rest} />
      </Field>
      <IconButton
        icon={shown ? "eyeOff" : "eye"}
        label={shown ? t.login.hidePassword : t.login.showPassword}
        tone="muted"
        className="absolute right-0 bottom-0"
        onMouseDown={(e) => e.preventDefault()} // the field keeps the focus, and phones their keyboard
        onClick={() => onShow(!shown)}
      />
    </div>
  );
}
