import { Avatar } from "./Avatar";

/** Whose mail something is, where there is that of several accounts: the round button of the account, small. */
export const AccountMark = ({ name, initials, color, className = "" }: { name: string; initials: string; color: string; className?: string }) => (
  <span data-account title={name} className={`inline-flex shrink-0 ${className}`}>
    <Avatar initials={initials} color={color} size={20} />
    <span className="sr-only">{name}</span>
  </span>
);
