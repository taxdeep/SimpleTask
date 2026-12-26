import { ArrowDown, ArrowUp } from 'lucide-react';

/** A column head that sorts: `by` upwards, `-by` downwards. */
export default function SortHead({ label, by, sort, onSort, num = false, down = num }: {
  label: string;
  by: string;
  /** The order in use. */
  sort: string;
  onSort: (sort: string) => void;
  num?: boolean;
  /** Starts with the latest or largest; text and due dates start from the first. */
  down?: boolean;
}) {
  const dir = sort === by ? 'up' : sort === `-${by}` ? 'down' : '';
  return (
    <th className={num ? 'num' : undefined} aria-sort={dir === 'up' ? 'ascending' : dir === 'down' ? 'descending' : undefined}>
      <button type="button" className="ar-sort" onClick={() => onSort((dir === '' ? down : dir === 'up') ? `-${by}` : by)}>
        {label}{dir === 'up' && <ArrowUp size={14} aria-hidden />}{dir === 'down' && <ArrowDown size={14} aria-hidden />}
      </button>
    </th>
  );
}
