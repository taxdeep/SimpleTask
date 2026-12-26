import { fmtUnits, toUnits } from '../../lib/money';

/** An amount and the same in other currencies, one per line; `hide` leaves zeros out. */
export default function Amounts({ of, base = '', hide = false }: {
  of: { currency: string; amount: string }[];
  /** This currency goes without saying. */
  base?: string;
  hide?: boolean;
}) {
  const shown = of.filter((x) => toUnits(x.amount) !== 0n);
  const list = shown.length || hide ? shown : of.slice(0, 1);
  return <>{list.map((x) => <span key={x.currency} className={toUnits(x.amount) === 0n ? 'pty-amt zero' : 'pty-amt'}>{fmtUnits(toUnits(x.amount))}{x.currency !== base && ` ${x.currency}`}</span>)}</>;
}
