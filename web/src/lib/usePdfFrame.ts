import { useEffect, useRef, useState } from 'react';

/** A PDF shown in an <iframe ref={frame} src={src}>, and print() for it. */
export function usePdfFrame(pdf: Uint8Array<ArrayBuffer> | null) {
  const frame = useRef<HTMLIFrameElement>(null);
  const [url, setUrl] = useState('');

  useEffect(() => {
    if (!pdf) {
      setUrl('');
      return;
    }
    const u = URL.createObjectURL(new Blob([pdf], { type: 'application/pdf' }));
    setUrl(u);
    return () => URL.revokeObjectURL(u);
  }, [pdf]);

  function print() {
    try {
      const w = frame.current?.contentWindow;
      if (!w) return;
      w.focus();
      w.print();
    } catch {
      // A browser that shows PDFs outside the page: print from there.
      window.open(url, '_blank');
    }
  }

  return { frame, src: url && `${url}#navpanes=0&view=FitH`, print };
}
