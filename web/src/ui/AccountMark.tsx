import { Avatar } from "./Avatar";

/** Whose mail something is, where there is that of several accounts: the round button of the account, small. */
export const AccountMark = ({ name, initials, symbol, picture, color, className = "" }: { name: string; initials: string; symbol?: string; picture?: string; color: string; className?: string }) => (
  <span data-account title={name} className={`inline-flex shrink-0 ${className}`}>
    <Avatar initials={initials} symbol={symbol} picture={picture} color={color} size={20} />
    <span className="sr-only">{name}</span>
  </span>
);
