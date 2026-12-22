import { useEffect, useMemo, useRef, useState } from 'react';
import { FileOutput, FileSpreadsheet, FileText, Printer, Table } from 'lucide-react';
import { exportSheet, type ExportFormat, type Sheet } from '../lib/exportSheet';
import { useLang, type TKey } from '../lib/i18n';
import { toPdf, type PdfOptions } from '../lib/pdf';
import { Checkbox, Dialog, IconButton, Menu, Select } from '../ui';

/** What to print or export, and the file's name without its extension. */
export interface ReportFile { name: string; sheet: Sheet }

const ORIENTATIONS = ['auto', 'portrait', 'landscape'] as const;
const SCALINGS = ['smart', 'one'] as const;

/**
 * A report's print and export buttons, after QuickBooks Online's: Print opens
 * a preview of the PDF with its settings, to be printed or saved; Export
 * downloads a file at once.
 *
 * build(all) makes the report: with every line (workbook and CSV), or as it is
 * on screen, collapsed sections staying collapsed (print and PDF).
 */
export default function ReportActions({ disabled, build }: { disabled: boolean; build: (all: boolean) => ReportFile | null }) {
  const { t } = useLang();
  const [printing, setPrinting] = useState<ReportFile | null>(null);
  const save = (format: ExportFormat) => {
    const f = build(format !== 'pdf');
    if (f) exportSheet(f.sheet, f.name, format);
  };
  const item = (id: ExportFormat, icon: typeof FileText, name: string) =>
    ({ id, icon, label: `${t('report.exportAs')} ${name}`, onSelect: () => save(id) });
  return (
    <>
      <IconButton icon={Printer} label={t('report.print')} disabled={disabled} onClick={() => setPrinting(build(false))} />
      <Menu
        align="end"
        trigger={<IconButton icon={FileOutput} label={t('report.exportAs')} disabled={disabled} />}
        items={[item('xlsx', FileSpreadsheet, 'Excel'), item('pdf', FileText, 'PDF'), item('csv', Table, 'CSV')]}
      />
      {printing && <PrintDialog file={printing} onClose={() => setPrinting(null)} />}
    </>
  );
}

function PrintDialog({ file, onClose }: { file: ReportFile; onClose: () => void }) {
  const { t } = useLang();
  const [opts, setOpts] = useState<Required<PdfOptions>>({ orientation: 'auto', scaling: 'smart', headings: true });
  const frame = useRef<HTMLIFrameElement>(null);
  const [url, setUrl] = useState('');
  const pdf = useMemo(() => toPdf(file.sheet, opts), [file, opts]);

  useEffect(() => {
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

  return (
    <Dialog
      open
      size="xl"
      title={t('print.title')}
      onClose={onClose}
      secondary={{ label: t('print.save'), onClick: () => exportSheet(file.sheet, file.name, 'pdf', opts) }}
      primary={{ label: t('report.print'), onClick: print }}
    >
      <div className="print-dialog">
        <div className="print-settings">
          <h3>{t('print.settings')}</h3>
          <label>
            <span>{t('print.orientation')}</span>
            <Select
              value={opts.orientation}
              onChange={(v) => setOpts({ ...opts, orientation: v as typeof opts.orientation })}
              options={ORIENTATIONS.map((o) => ({ value: o, label: t(`print.orientation.${o}` as TKey) }))}
              ariaLabel={t('print.orientation')}
            />
          </label>
          <label>
            <span>{t('print.scaling')}</span>
            <Select
              value={opts.scaling}
              onChange={(v) => setOpts({ ...opts, scaling: v as typeof opts.scaling })}
              options={SCALINGS.map((o) => ({ value: o, label: t(`print.scaling.${o}` as TKey) }))}
              ariaLabel={t('print.scaling')}
            />
          </label>
          <Checkbox checked={opts.headings} onChange={(v) => setOpts({ ...opts, headings: v })} label={t('print.headings')} />
        </div>
        {url && <iframe ref={frame} className="print-preview" src={`${url}#navpanes=0&view=FitH`} title={file.name} />}
      </div>
    </Dialog>
  );
}
