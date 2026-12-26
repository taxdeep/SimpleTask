import { useState } from 'react';
import { useLang } from '../lib/i18n';
import { putStatementNote, type StatementNote } from '../lib/statements';
import { Dialog, toast } from '../ui';

/** The note at the end of every statement. */
export default function StatementNoteDialog({ companyID, note, onSaved, onClose }: {
  companyID: string;
  note: StatementNote;
  onSaved: (n: StatementNote) => void;
  onClose: () => void;
}) {
  const { t } = useLang();
  const [text, setText] = useState(note.statement_note);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  async function save() {
    setBusy(true);
    setError('');
    try {
      onSaved(await putStatementNote(companyID, { ...note, statement_note: text }));
      toast.success(t('common.saved'));
      onClose();
    } catch (e) {
      setError(e instanceof Error ? e.message : t('admin.saveFailed'));
      setBusy(false);
    }
  }

  return (
    <Dialog open title={t('cst.note')} onClose={onClose} busy={busy} error={error} primary={{ label: t('common.save'), onClick: save, loading: busy }}>
      <textarea className="cst-note" rows={6} maxLength={500} value={text} onChange={(e) => setText(e.target.value)} aria-label={t('cst.note')} aria-describedby="cst-note-hint" />
      <p className="muted small" id="cst-note-hint">{t('cst.noteHint')}</p>
    </Dialog>
  );
}
