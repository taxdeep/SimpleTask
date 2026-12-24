import { toUnits } from './money';

const ONES = ['', 'one', 'two', 'three', 'four', 'five', 'six', 'seven', 'eight', 'nine', 'ten', 'eleven', 'twelve',
  'thirteen', 'fourteen', 'fifteen', 'sixteen', 'seventeen', 'eighteen', 'nineteen'];
const TENS = ['', '', 'twenty', 'thirty', 'forty', 'fifty', 'sixty', 'seventy', 'eighty', 'ninety'];
const SCALES = ['', ' thousand', ' million', ' billion', ' trillion'];

function under1000(n: number): string {
  const rest = n % 100;
  const small = rest < 20 ? ONES[rest] : TENS[Math.floor(rest / 10)] + (rest % 10 ? `-${ONES[rest % 10]}` : '');
  return [n >= 100 ? `${ONES[Math.floor(n / 100)]} hundred` : '', small].filter(Boolean).join(' ');
}

/** An amount as a cheque spells it: "155.00" → "One hundred fifty-five and 00/100". English, as cheques are. */
export function amountInWords(amount: string): string {
  const units = toUnits(amount);
  if (units < 0n) return '';
  const cents = units / 100n;
  const parts: string[] = [];
  let whole = cents / 100n;
  for (let i = 0; whole > 0n; i++, whole /= 1000n) {
    const n = Number(whole % 1000n);
    if (n) parts.unshift(under1000(n) + (SCALES[i] ?? ''));
  }
  const words = parts.join(' ') || 'zero';
  return `${words[0].toUpperCase()}${words.slice(1)} and ${String(cents % 100n).padStart(2, '0')}/100`;
}
