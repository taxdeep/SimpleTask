import { highlightSegments } from '../lib/search';

/** Render `text` with the parts matching `query` in bold. */
export default function Highlight({ text, query }: { text: string; query: string }) {
  return (
    <>
      {highlightSegments(text, query).map((s, i) =>
        s.hit ? <mark key={i} className="hl">{s.text}</mark> : <span key={i}>{s.text}</span>,
      )}
    </>
  );
}
