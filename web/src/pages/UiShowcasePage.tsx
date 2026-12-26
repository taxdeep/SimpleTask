import { useMemo, useRef, useState, type ReactNode } from 'react';
import {
  Building2,
  ChevronDown,
  MoreHorizontal,
  Pencil,
  Plus,
  Save,
  Trash2,
  X,
} from 'lucide-react';
import { useLang, type Language, type TKey } from '../lib/i18n';
import { fmtUnits, toUnits } from '../lib/money';
import { useUrlText } from '../lib/useUrlText';
import type { Party } from '../lib/types';
import type { TaxCode } from '../lib/api';
import {
  AccountSelector,
  ActiveBadge,
  AllocStatusBadge,
  Badge,
  Button,
  Checkbox,
  Combobox,
  confirm,
  CurrencySelector,
  DataGrid,
  DatePicker,
  Dialog,
  DocStatusBadge,
  EmptyState,
  ErrorState,
  Field,
  FilterBar,
  FormGrid,
  IconButton,
  Input,
  Loading,
  Menu,
  MessageBar,
  MoneyInput,
  Panel,
  PartySelector,
  PeriodStatusBadge,
  RateInput,
  SearchBox,
  Segmented,
  Select,
  Tabs,
  TaxCodeSelector,
  toast,
  Tooltip,
  type DataGridColumn,
} from '../ui';
import { effectiveDensity, isComfortableAvailable, writeDensity, type Density } from '../ui/density';
import '../styles/ui-showcase.css';

const SECTIONS = [
  'buttons',
  'iconButtons',
  'tooltips',
  'menus',
  'segmented',
  'fields',
  'inputs',
  'selects',
  'comboboxes',
  'datePickers',
  'moneyInputs',
  'rateInputs',
  'selectors',
  'checkboxes',
  'tabs',
  'search',
  'filterBar',
  'messages',
  'loading',
  'empty',
  'error',
  'badges',
  'panels',
  'dialogs',
  'confirms',
  'toasts',
  'dataGrid',
] as const;

type SectionId = (typeof SECTIONS)[number];

const ACCOUNTS = [
  { AccountCode: '1000', AccountName: 'Cash', AccountType: 'asset' as const },
  { AccountCode: '4000', AccountName: 'Sales', AccountType: 'income' as const },
  { AccountCode: '6200', AccountName: 'Office expense', AccountType: 'expense' as const },
];

const PARTIES: Party[] = [
  {
    id: 'p-1', type: 'customer', name: 'Northwind Trading', email: 'ap@northwind.example',
    phone: '604-555-0101', address: 'Vancouver', tax_reg_no: 'BN-1001', currency: 'CAD', is_active: true, notes: '', version: 1,
  },
  {
    id: 'p-2', type: 'both', name: 'Harbor Supply', email: 'hello@harbor.example',
    phone: '604-555-0102', address: 'Victoria', tax_reg_no: 'BN-1002', currency: 'CAD', is_active: true, notes: '', version: 1,
  },
  {
    id: 'p-3', type: 'vendor', name: 'Pacific Freight', email: 'billing@pacific.example',
    phone: '604-555-0103', address: 'Burnaby', tax_reg_no: 'BN-1003', currency: 'USD', is_active: true, notes: '', version: 1,
  },
];

const TAX_CODES: TaxCode[] = [
  {
    code: 'GST5', name: 'GST 5%', tax_type: 'gst', jurisdiction: 'BC', rate: '5',
    recoverable_pct: '100', creditable_mechanism: 'normal', reporting_form: 'GST34', version: 1,
  },
  {
    code: 'PST7_BC', name: 'PST 7%', tax_type: 'pst', jurisdiction: 'BC', rate: '7',
    recoverable_pct: '0', creditable_mechanism: 'none', reporting_form: 'FIN490', version: 1,
  },
];

const COMBO_OPTIONS = [
  { value: '1000', label: '1000 · Cash', hint: 'Asset', keywords: 'bank cash' },
  { value: '4000', label: '4000 · Sales', hint: 'Income', keywords: 'revenue' },
  { value: '6200', label: '6200 · Office expense', hint: 'Expense', keywords: 'supplies' },
];

const ROLE_OPTIONS = [
  { value: 'owner', label: 'Owner' },
  { value: 'admin', label: 'Admin' },
  { value: 'viewer', label: 'Viewer' },
];

interface DemoRow {
  id: string;
  code: string;
  name: string;
  date: string;
  qty: string;
  count: string;
  amount: string;
  status: string;
  kind: 'data' | 'subtotal' | 'total' | 'heading';
  muted: boolean;
  level: 0 | 1 | 2;
}

const DEMO_ROWS: DemoRow[] = [
  { id: 'heading', code: '', name: 'Current period', date: '', qty: '', count: '', amount: '', status: '', kind: 'heading', muted: false, level: 0 },
  { id: 'r-1', code: '1000', name: 'Cash', date: '2026-12-01', qty: '1', count: '2', amount: '12500.00', status: 'posted', kind: 'data', muted: false, level: 1 },
  { id: 'r-2', code: '4000', name: 'Sales', date: '2026-12-08', qty: '2.5', count: '4', amount: '9999999999999.99', status: 'partial', kind: 'data', muted: false, level: 1 },
  { id: 'subtotal', code: '', name: 'Subtotal', date: '', qty: '', count: '', amount: '1580.50', status: '', kind: 'subtotal', muted: false, level: 0 },
  { id: 'r-3', code: '6200', name: 'Office expense', date: '2026-12-15', qty: '3', count: '6', amount: '-240.25', status: 'paid', kind: 'data', muted: true, level: 2 },
  { id: 'r-4', code: '1100', name: 'Accounts receivable', date: '2026-12-20', qty: '0', count: '1', amount: '740.00', status: 'void', kind: 'data', muted: false, level: 1 },
  { id: 'total', code: '', name: 'Total', date: '', qty: '', count: '', amount: '100001250740.74', status: '', kind: 'total', muted: false, level: 0 },
];

function ShowcaseSection({
  id,
  title,
  description,
  children,
}: {
  id: SectionId;
  title: string;
  description?: string;
  children: ReactNode;
}) {
  return (
    <section id={`ui-${id}`} className="ui-showcase-section">
      <div className="ui-showcase-section-head">
        <h2>{title}</h2>
        {description && <p>{description}</p>}
      </div>
      <div className="ui-showcase-section-body">{children}</div>
    </section>
  );
}

function Specimen({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="ui-showcase-specimen">
      <div className="ui-showcase-specimen-label">{label}</div>
      <div className="ui-showcase-specimen-content">{children}</div>
    </div>
  );
}

function TextDemo({ initial = '', onChange, ...props }: { initial?: string; onChange?: (value: string) => void } & Omit<Parameters<typeof Input>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return (
    <Input
      {...props}
      value={value}
      onChange={(next) => {
        setValue(next);
        onChange?.(next);
      }}
    />
  );
}

function MoneyDemo({ initial = '', ...props }: { initial?: string } & Omit<Parameters<typeof MoneyInput>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return <MoneyInput {...props} value={value} onChange={setValue} />;
}

function RateDemo({ initial = '', ...props }: { initial?: string } & Omit<Parameters<typeof RateInput>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return <RateInput {...props} value={value} onChange={setValue} />;
}

function DateDemo({ initial = '', ...props }: { initial?: string } & Omit<Parameters<typeof DatePicker>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return <DatePicker {...props} value={value} onChange={setValue} />;
}

function SelectDemo({ initial = '', ...props }: { initial?: string } & Omit<Parameters<typeof Select>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return <Select {...props} value={value} onChange={setValue} />;
}

function ComboDemo({ initial = '', ...props }: { initial?: string } & Omit<Parameters<typeof Combobox>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return <Combobox {...props} value={value} onChange={setValue} />;
}

function ComboMenuStateDemo({ mode, label }: { mode: 'loading' | 'error'; label: string }) {
  const { t } = useLang();
  const hostRef = useRef<HTMLDivElement>(null);
  const [active, setActive] = useState(false);

  function show() {
    setActive(false);
    window.requestAnimationFrame(() => {
      hostRef.current?.querySelector('input')?.click();
      window.requestAnimationFrame(() => setActive(true));
    });
  }

  return (
    <div className="ui-showcase-stack">
      <Button onClick={show}>{label}</Button>
      <div ref={hostRef}>
        <Combobox
          value=""
          onChange={() => {}}
          options={COMBO_OPTIONS}
          loading={active && mode === 'loading'}
          error={active && mode === 'error' ? t('ui.error.generic') : undefined}
          onRetry={() => setActive(false)}
          ariaLabel={label}
        />
      </div>
    </div>
  );
}

function AccountDemo({ initial = '', empty = false, ...props }: { initial?: string; empty?: boolean } & Omit<Parameters<typeof AccountSelector>[0], 'value' | 'onChange' | 'accounts'>) {
  const [value, setValue] = useState(initial);
  return <AccountSelector {...props} value={value} onChange={setValue} accounts={empty ? [] : ACCOUNTS} />;
}

function PartyDemo({ initial = '', kind, empty = false, ...props }: { initial?: string; kind: 'customer' | 'vendor'; empty?: boolean } & Omit<Parameters<typeof PartySelector>[0], 'value' | 'onChange' | 'parties'>) {
  const [value, setValue] = useState(initial);
  const parties = empty ? [] : PARTIES.filter((party) => kind === 'customer' ? party.type !== 'vendor' : party.type !== 'customer');
  return <PartySelector {...props} value={value} onChange={setValue} parties={parties} />;
}

function TaxDemo({ initial = '', empty = false, ...props }: { initial?: string; empty?: boolean } & Omit<Parameters<typeof TaxCodeSelector>[0], 'value' | 'onChange' | 'codes'>) {
  const [value, setValue] = useState(initial);
  return <TaxCodeSelector {...props} value={value} onChange={setValue} codes={empty ? [] : TAX_CODES} />;
}

function CurrencyDemo({ initial = '', ...props }: { initial?: string } & Omit<Parameters<typeof CurrencySelector>[0], 'value' | 'onChange'>) {
  const [value, setValue] = useState(initial);
  return <CurrencySelector {...props} value={value} onChange={setValue} />;
}

function CheckboxDemo({ initial = false, ...props }: { initial?: boolean } & Omit<Parameters<typeof Checkbox>[0], 'checked' | 'onChange'>) {
  const [checked, setChecked] = useState(initial);
  return <Checkbox {...props} checked={checked} onChange={setChecked} />;
}

function SearchDemo() {
  const { t } = useLang();
  const box = useUrlText('demo');
  return (
    <div className="ui-showcase-stack">
      <SearchBox box={box} placeholder={t('journal.searchPh')} ariaLabel={t('journal.search')} />
      <span className="ui-showcase-muted">{t('ui.showcase.searchHint')}</span>
    </div>
  );
}

function MenuDemo({ onDone }: { onDone: () => void }) {
  const { t } = useLang();
  const [checked, setChecked] = useState(true);
  return (
    <div className="ui-showcase-row">
      <Menu
        align="start"
        trigger={<Button variant="secondary" icon={ChevronDown}>{t('ui.showcase.menu')}</Button>}
        items={[
          { id: 'edit', label: t('action.edit'), icon: Pencil, shortcut: 'F2', onSelect: onDone },
          { id: 'save', label: t('common.save'), icon: Save, shortcut: 'Ctrl+S', onSelect: onDone },
          'separator',
          { id: 'pin', label: t('ui.showcase.menuChecked'), checked, onSelect: () => setChecked((value) => !value) },
          { id: 'disabled', label: t('ui.showcase.menuDisabled'), disabled: true, disabledReason: t('ui.action.busy'), onSelect: onDone },
          { id: 'delete', label: t('action.delete'), icon: Trash2, danger: true, onSelect: onDone },
        ]}
      />
      <Menu
        align="end"
        trigger={<IconButton icon={MoreHorizontal} label={t('ui.showcase.moreActions')} />}
        items={[{ id: 'refresh', label: t('action.refresh'), onSelect: onDone }]}
      />
      <Menu trigger={<Button>{t('ui.showcase.emptyMenu')}</Button>} items={[]} />
    </div>
  );
}

function TabsDemo() {
  const { t } = useLang();
  const [value, setValue] = useState('first');
  const [draft, setDraft] = useState('');
  const tabs = [
    { id: 'first', label: t('ui.showcase.tabOne'), count: 3 },
    { id: 'second', label: t('ui.showcase.tabTwo') },
    { id: 'third', label: t('ui.showcase.tabThree'), disabled: true },
  ];
  return (
    <div className="ui-showcase-stack">
      <Tabs tabs={tabs} value={value} onChange={setValue} ariaLabel={t('ui.showcase.tabs')} />
      {tabs.map((tab) => (
        <div key={tab.id} id={`ui-tabpanel-${tab.id}`} role="tabpanel" hidden={tab.id !== value} className="ui-showcase-tabpanel">
          {tab.id === 'first' && <TextDemo initial={draft} onChange={setDraft} ariaLabel={t('ui.showcase.preservedInput')} />}
          {tab.id === 'second' && <p>{t('ui.showcase.tabPanelText')}</p>}
        </div>
      ))}
    </div>
  );
}

function FilterDemo() {
  const { t } = useLang();
  const [status, setStatus] = useState('all');
  const [date, setDate] = useState('');
  const [activeOnly, setActiveOnly] = useState(false);
  const filtered = status !== 'all' || date !== '' || activeOnly;
  return (
    <div className="ui-showcase-stack">
      <FilterBar
        shown={filtered ? 2 : 8}
        total={8}
        onClear={filtered ? () => { setStatus('all'); setDate(''); setActiveOnly(false); } : undefined}
        right={<Button variant="secondary" size="sm" icon={Plus}>{t('action.new')}</Button>}
      >
        <Select
          value={status}
          onChange={setStatus}
          ariaLabel={t('doc.status')}
          options={[
            { value: 'all', label: t('ui.showcase.allStatuses') },
            { value: 'posted', label: t('status.doc.posted') },
            { value: 'paid', label: t('status.doc.paid') },
          ]}
        />
        <DatePicker value={date} onChange={setDate} ariaLabel={t('doc.date')} />
        <Checkbox checked={activeOnly} onChange={setActiveOnly} label={t('ui.showcase.activeOnly')} />
      </FilterBar>
      <FilterBar total={8}>
        <span className="ui-showcase-muted">{t('ui.showcase.noFilters')}</span>
      </FilterBar>
    </div>
  );
}

function DialogDemo({ onDone }: { onDone: () => void }) {
  const { t } = useLang();
  const [open, setOpen] = useState(false);
  const [size, setSize] = useState<'sm' | 'md' | 'lg'>('md');
  const [mode, setMode] = useState<'normal' | 'busy' | 'error'>('normal');
  const [name, setName] = useState('');

  function show(nextSize: 'sm' | 'md' | 'lg', nextMode: 'normal' | 'busy' | 'error' = 'normal') {
    setSize(nextSize);
    setMode(nextMode);
    setOpen(true);
  }

  return (
    <div className="ui-showcase-row">
      <Button onClick={() => show('sm')}>{t('ui.showcase.dialogSmall')}</Button>
      <Button onClick={() => show('md')}>{t('ui.showcase.dialogMedium')}</Button>
      <Button onClick={() => show('lg')}>{t('ui.showcase.dialogLarge')}</Button>
      <Button onClick={() => show('md', 'busy')}>{t('ui.showcase.dialogBusy')}</Button>
      <Button onClick={() => show('md', 'error')}>{t('ui.showcase.dialogError')}</Button>
      <Dialog
        open={open}
        title={t('ui.showcase.dialogTitle')}
        size={size}
        busy={mode === 'busy'}
        error={mode === 'error' ? t('ui.error.generic') : undefined}
        onClose={() => setOpen(false)}
        dangerLeft={mode === 'normal' ? { label: t('action.delete'), onClick: () => setOpen(false) } : undefined}
        primary={{
          label: t('common.save'),
          variant: mode === 'error' ? 'danger' : 'primary',
          onClick: () => { setOpen(false); onDone(); },
        }}
      >
        <FormGrid>
          <Field label={t('doc.name')} layout="left" width="fill" required>
            <Input value={name} onChange={setName} ariaLabel={t('doc.name')} />
          </Field>
          <Field label={t('mem.email')} layout="left" width="fill" error={mode === 'error' ? t('ui.error.generic') : undefined}>
            <TextDemo initial="name@example.com" type="email" ariaLabel={t('mem.email')} />
          </Field>
          <Field label={t('ledger.memo')} layout="left" width="fill" hint={t('ui.showcase.dialogHint')}>
            <TextDemo initial="INV-001" ariaLabel={t('ledger.memo')} />
          </Field>
        </FormGrid>
      </Dialog>
    </div>
  );
}

function DataGridDemo({ onDone }: { onDone: () => void }) {
  const { t } = useLang();
  const [selected, setSelected] = useState(new Set(['r-1']));
  const [currentKey, setCurrentKey] = useState('r-1');
  const [query, setQuery] = useState('');

  const columns = useMemo<DataGridColumn<DemoRow>[]>(() => [
    { id: 'code', header: t('ui.showcase.code'), type: 'code', width: 96, sortable: true, render: (row) => row.code },
    { id: 'name', header: t('doc.name'), type: 'text', width: 220, flex: true, minWidth: 180, sortable: true, render: (row) => row.name },
    { id: 'date', header: t('doc.date'), type: 'date', width: 128, sortable: true, render: (row) => row.date },
    { id: 'qty', header: t('doc.qty'), type: 'qty', width: 80, render: (row) => row.qty },
    { id: 'count', header: t('ui.showcase.count'), type: 'int', width: 72, render: (row) => row.count },
    { id: 'amount', header: t('doc.amount'), headerTooltip: t('ui.showcase.amountHint'), type: 'money', width: 180, sortable: true, negativeRed: true, render: (row) => row.amount ? fmtUnits(toUnits(row.amount)) : '' },
    { id: 'status', header: t('doc.status'), type: 'badge', width: 112, render: (row) => row.status ? <DocStatusBadge status={row.status} /> : null },
    {
      id: 'view', header: t('ui.showcase.view'), type: 'link', width: 72,
      render: (row) => row.kind === 'data' ? <Button variant="link" onClick={onDone}>{t('ui.showcase.view')}</Button> : null,
    },
    {
      id: 'custom', header: t('ui.showcase.custom'), type: 'custom', width: 112,
      render: (row) => row.kind === 'data' ? <Badge tone="neutral">{row.code}</Badge> : null,
    },
    {
      id: 'actions', header: t('doc.actions'), type: 'actions', width: 112,
      render: (row) => row.kind === 'data' ? (
        <div className="ui-showcase-row-actions">
          <IconButton icon={Pencil} size="sm" label={t('action.edit')} onClick={onDone} />
          <Menu
            align="end"
            trigger={<IconButton icon={MoreHorizontal} size="sm" label={t('ui.showcase.moreActions')} />}
            items={[
              { id: 'view', label: t('ui.showcase.view'), onSelect: onDone },
              { id: 'save', label: t('common.save'), icon: Save, onSelect: onDone },
              { id: 'delete', label: t('action.delete'), icon: Trash2, danger: true, disabled: row.muted, disabledReason: t('ui.showcase.rowActionUnavailable'), onSelect: onDone },
            ]}
          />
        </div>
      ) : null,
    },
  ], [t, onDone]);

  const empty = { title: t('ui.showcase.emptyTable'), description: t('ui.showcase.emptyTableDescription') };
  const selection = { selectedKeys: selected, onChange: setSelected, selectAll: true };
  const footer = (column: DataGridColumn<DemoRow>) => column.id === 'name' ? t('doc.total') : column.id === 'amount' ? fmtUnits(toUnits('100001250740.74')) : null;

  return (
    <div className="ui-showcase-stack">
      <div className="ui-showcase-grid">
        <DataGrid
          columns={columns}
          rows={DEMO_ROWS}
          rowKey={(row) => row.id}
          currentKey={currentKey}
          onRowSelect={(row) => setCurrentKey(row.id)}
          onRowActivate={onDone}
          selection={selection}
          empty={empty}
          footer={footer}
          rowMuted={(row) => row.muted}
          rowKind={(row) => row.kind}
          groupLevel={(row) => row.level}
          highlight={query}
        />
      </div>
      <div className="ui-showcase-grid-grid">
        <div className="ui-showcase-grid">
          <DataGrid columns={columns} rows={DEMO_ROWS} rowKey={(row) => row.id} loading empty={empty} />
        </div>
        <div className="ui-showcase-grid">
          <DataGrid columns={columns} rows={DEMO_ROWS} rowKey={(row) => row.id} reloading empty={empty} footer={footer} />
        </div>
        <div className="ui-showcase-grid">
          <DataGrid columns={columns} rows={[]} rowKey={(row) => row.id} empty={empty} />
        </div>
        <div className="ui-showcase-grid">
          <DataGrid columns={columns} rows={[]} rowKey={(row) => row.id} empty={empty} filtered onClearFilter={onDone} />
        </div>
        <div className="ui-showcase-grid">
          <DataGrid columns={columns} rows={DEMO_ROWS} rowKey={(row) => row.id} error={t('ui.error.generic')} onRetry={onDone} empty={empty} />
        </div>
        <div className="ui-showcase-grid">
          <DataGrid columns={columns} rows={DEMO_ROWS} rowKey={(row) => row.id} empty={empty} defaultSort={{ columnId: 'amount', dir: 'desc' }} />
        </div>
      </div>
      <Specimen label={t('ui.showcase.highlight')}>
        <Input value={query} onChange={setQuery} placeholder={t('journal.searchPh')} ariaLabel={t('ui.showcase.highlight')} />
      </Specimen>
    </div>
  );
}

export default function UiShowcasePage() {
  const { t, lang, setLang } = useLang();
  const [density, setDensity] = useState<Density>(effectiveDensity());
  const [segmented, setSegmented] = useState('first');
  const [indeterminate, setIndeterminate] = useState(true);

  const sectionTitle = (id: SectionId) => t(`ui.showcase.section.${id}` as TKey);
  const done = () => toast.success(t('ui.showcase.toastSaved'));
  const languageOptions = [
    { value: 'zh', label: t('lang.zh') },
    { value: 'en', label: t('lang.en') },
  ];
  const densityOptions = [
    { value: 'compact', label: t('ui.density.compact') },
    { value: 'comfortable', label: t('ui.density.comfortable'), disabled: !isComfortableAvailable() },
  ];
  const roleOptions = [
    ...ROLE_OPTIONS.map((option) => ({ ...option, label: t(`role.${option.value}` as TKey) })),
    { value: 'disabled', label: t('ui.showcase.disabled'), disabled: true },
  ];
  const toneLabels = {
    success: t('ui.showcase.success'),
    warning: t('ui.showcase.warning'),
    error: t('ui.showcase.error'),
    info: t('ui.showcase.info'),
    neutral: t('ui.showcase.neutral'),
  };

  function changeDensity(value: string) {
    const next = value as Density;
    setDensity(next);
    writeDensity(next);
  }

  async function runConfirm(danger: boolean) {
    const accepted = await confirm({
      title: danger ? t('ui.confirm.discard.title') : t('ui.showcase.confirmTitle'),
      body: danger ? t('ui.confirm.discard.body') : t('ui.showcase.confirmBody'),
      confirmLabel: danger ? t('ui.confirm.discard.ok') : t('common.save'),
      danger,
    });
    if (accepted) done();
  }

  function showToasts(withAction: boolean) {
    toast.success(t('ui.showcase.toastSaved'), withAction ? { action: { label: t('ui.showcase.view'), onClick: done } } : undefined);
    toast.success(t('ui.showcase.toastPosted'));
    toast.success(t('ui.showcase.toastReconciled'));
    toast.success(t('ui.showcase.toastFourth'));
  }

  return (
    <div className="ui-showcase">
      <header className="ui-showcase-header">
        <div className="ui-showcase-brand">
          <Building2 aria-hidden="true" />
          <div>
            <h1>{t('ui.showcase.title')}</h1>
            <p>{t('ui.showcase.subtitle')}</p>
          </div>
        </div>
        <div className="ui-showcase-header-controls">
          <span className="ui-showcase-dev-badge">{t('ui.showcase.devOnly')}</span>
          <Segmented value={lang} onChange={(value) => setLang(value as Language)} options={languageOptions} ariaLabel={t('common.language')} />
          <Segmented
            value={density}
            onChange={changeDensity}
            options={densityOptions}
            ariaLabel={t('ui.density.label')}
          />
        </div>
      </header>

      <div className="ui-showcase-layout">
        <nav className="ui-showcase-nav" aria-label={t('ui.showcase.navigation')}>
          <div className="ui-showcase-nav-title">{t('ui.showcase.navigation')}</div>
          {SECTIONS.map((id) => (
            <a key={id} href={`#ui-${id}`}>{sectionTitle(id)}</a>
          ))}
        </nav>

        <main className="ui-showcase-main">
          <ShowcaseSection id="buttons" title={sectionTitle('buttons')} description={t('ui.showcase.buttonsDescription')}>
            <div className="ui-showcase-specimens">
              {(['primary', 'secondary', 'ghost', 'danger', 'danger-ghost', 'link'] as const).map((variant) => (
                <Specimen key={variant} label={t(`ui.showcase.variant.${variant}` as TKey)}>
                  <div className="ui-showcase-row">
                    <Button variant={variant} icon={variant === 'primary' ? Save : undefined}>{t('common.save')}</Button>
                    <Button variant={variant} loading>{t('common.save')}</Button>
                    <Button variant={variant} disabled disabledReason={t('ui.action.busy')}>{t('common.save')}</Button>
                  </div>
                </Specimen>
              ))}
              <Specimen label={t('ui.showcase.small')}>
                <div className="ui-showcase-row">
                  <Button size="sm" icon={Plus}>{t('action.new')}</Button>
                  <Button size="sm" variant="primary" shortcut="Ctrl+S">{t('common.save')}</Button>
                  <Button variant="link">{t('ui.showcase.view')}</Button>
                </div>
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="iconButtons" title={sectionTitle('iconButtons')}>
            <div className="ui-showcase-specimens">
              {(['ghost', 'danger-ghost'] as const).map((variant) => (
                <Specimen key={variant} label={t(`ui.showcase.variant.${variant}` as TKey)}>
                  <div className="ui-showcase-row">
                    <IconButton icon={Pencil} label={t('action.edit')} variant={variant} />
                    <IconButton icon={Save} label={t('common.save')} variant={variant} shortcut="Ctrl+S" />
                    <IconButton icon={Trash2} label={t('action.delete')} variant={variant} loading />
                    <IconButton icon={X} label={t('action.close')} variant={variant} disabled disabledReason={t('ui.action.busy')} />
                    <IconButton icon={Plus} label={t('action.new')} variant={variant} size="sm" />
                  </div>
                </Specimen>
              ))}
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="tooltips" title={sectionTitle('tooltips')}>
            <div className="ui-showcase-row">
              {(['top', 'bottom', 'right'] as const).map((placement) => (
                <Tooltip key={placement} content={t('ui.showcase.tooltipText')} shortcut="Ctrl+S" placement={placement}>
                  <Button>{t(`ui.showcase.placement.${placement}` as TKey)}</Button>
                </Tooltip>
              ))}
              <Tooltip content={t('ui.error.generic')} tone="error">
                <Button variant="danger-ghost">{t('ui.showcase.errorTone')}</Button>
              </Tooltip>
              <Tooltip content={t('ui.action.busy')}>
                <Button disabled>{t('common.save')}</Button>
              </Tooltip>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="menus" title={sectionTitle('menus')}>
            <MenuDemo onDone={done} />
          </ShowcaseSection>

          <ShowcaseSection id="segmented" title={sectionTitle('segmented')}>
            <Segmented
              value={segmented}
              onChange={setSegmented}
              ariaLabel={t('ui.showcase.segmented')}
              options={[
                { value: 'first', label: t('ui.showcase.tabOne') },
                { value: 'second', label: t('ui.showcase.tabTwo') },
                { value: 'third', label: t('ui.showcase.tabThree'), disabled: true },
              ]}
            />
          </ShowcaseSection>

          <ShowcaseSection id="fields" title={sectionTitle('fields')} description={t('ui.showcase.fieldsDescription')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.layout.top')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('doc.name')} layout="top" width="md" required hint={t('ui.showcase.fieldHint')}>
                    <TextDemo initial="INV-001" ariaLabel={t('doc.name')} />
                  </Field>
                  <Field label={t('mem.email')} layout="top" width="lg" error={t('ui.error.generic')}>
                    <TextDemo type="email" ariaLabel={t('mem.email')} />
                  </Field>
                  <Field label={t('doc.name')} layout="top" width="fill">
                    <TextDemo disabled ariaLabel={t('doc.name')} />
                  </Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.layout.left')}>
                <FormGrid>
                  <Field label={t('doc.name')} layout="left" width="fill" required>
                    <TextDemo initial="Northwind Trading" ariaLabel={t('doc.name')} />
                  </Field>
                  <Field label={t('mem.email')} layout="left" width="fill" hint={t('ui.showcase.fieldHint')}>
                    <TextDemo type="email" ariaLabel={t('mem.email')} />
                  </Field>
                  <Field label={t('doc.name')} layout="left" width="fill" error={t('ui.error.generic')}>
                    <TextDemo initial="Invalid value" ariaLabel={t('doc.name')} />
                  </Field>
                </FormGrid>
              </Specimen>
              <Specimen label={t('ui.showcase.widths')}>
                <div className="ui-showcase-form-row">
                  {(['xs', 'sm', 'md', 'lg', 'xl', 'fill'] as const).map((width) => (
                    <Field key={width} label={width} layout="top" width={width}>
                      <TextDemo ariaLabel={width} />
                    </Field>
                  ))}
                </div>
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="inputs" title={sectionTitle('inputs')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.types')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.text')} layout="top" width="lg"><TextDemo initial="INV-001" ariaLabel={t('ui.showcase.text')} /></Field>
                  <Field label={t('ui.showcase.password')} layout="top" width="lg"><TextDemo type="password" initial="secret" ariaLabel={t('ui.showcase.password')} /></Field>
                  <Field label={t('ui.showcase.email')} layout="top" width="xl"><TextDemo type="email" initial="name@example.com" ariaLabel={t('ui.showcase.email')} /></Field>
                  <Field label={t('ui.showcase.integer')} layout="top" width="sm"><TextDemo type="int" initial="42" ariaLabel={t('ui.showcase.integer')} /></Field>
                  <Field label={t('ui.showcase.integerNegative')} layout="top" width="sm"><TextDemo type="int" initial="-7" allowNegative ariaLabel={t('ui.showcase.integerNegative')} /></Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.states')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.readOnly')} layout="top" width="lg"><TextDemo initial="Read only" readOnly ariaLabel={t('ui.showcase.readOnly')} /></Field>
                  <Field label={t('ui.showcase.disabled')} layout="top" width="lg"><TextDemo initial="Disabled" disabled ariaLabel={t('ui.showcase.disabled')} /></Field>
                  <Field label={t('ui.showcase.invalid')} layout="top" width="lg" error={t('ui.error.generic')}><TextDemo initial="Invalid" ariaLabel={t('ui.showcase.invalid')} /></Field>
                  <Field label={t('ui.showcase.placeholder')} layout="top" width="lg"><TextDemo placeholder="YYYY-MM-DD" ariaLabel={t('ui.showcase.placeholder')} /></Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.multiline')}>
                <Field label={t('profile.address')} layout="top" width="fill">
                  <TextDemo rows={3} initial={'100 Example Street\nVancouver, BC\nCanada'} ariaLabel={t('profile.address')} />
                </Field>
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="selects" title={sectionTitle('selects')}>
            <div className="ui-showcase-form-row">
              <Field label={t('mem.role')} layout="top" width="md"><SelectDemo initial="admin" options={roleOptions} ariaLabel={t('mem.role')} /></Field>
              <Field label={t('ui.showcase.placeholder')} layout="top" width="md"><SelectDemo options={roleOptions} placeholder={t('ui.showcase.choose')} ariaLabel={t('ui.showcase.placeholder')} /></Field>
              <Field label={t('ui.showcase.readOnly')} layout="top" width="md"><SelectDemo initial="admin" options={roleOptions} readOnly ariaLabel={t('ui.showcase.readOnly')} /></Field>
              <Field label={t('ui.showcase.disabled')} layout="top" width="md"><SelectDemo initial="admin" options={roleOptions} disabled ariaLabel={t('ui.showcase.disabled')} /></Field>
              <Field label={t('ui.showcase.invalid')} layout="top" width="md"><SelectDemo initial="admin" options={roleOptions} invalid ariaLabel={t('ui.showcase.invalid')} /></Field>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="comboboxes" title={sectionTitle('comboboxes')} description={t('ui.showcase.comboboxDescription')}>
            <div className="ui-showcase-form-row">
              <Field label={t('ui.showcase.default')} layout="top" width="xl"><ComboDemo initial="1000" options={COMBO_OPTIONS} ariaLabel={t('ui.showcase.default')} /></Field>
              <Field label={t('ui.showcase.freeText')} layout="top" width="xl"><ComboDemo initial="NZD" options={COMBO_OPTIONS} freeText ariaLabel={t('ui.showcase.freeText')} /></Field>
              <Field label={t('ui.showcase.emptyOption')} layout="top" width="xl"><ComboDemo options={COMBO_OPTIONS} emptyLabel={t('doc.noTax')} ariaLabel={t('ui.showcase.emptyOption')} /></Field>
              <Field label={t('ui.showcase.required')} layout="top" width="xl"><ComboDemo initial="1000" options={COMBO_OPTIONS} required ariaLabel={t('ui.showcase.required')} /></Field>
              <Field label={t('ui.showcase.readOnly')} layout="top" width="xl"><ComboDemo initial="1000" options={COMBO_OPTIONS} readOnly ariaLabel={t('ui.showcase.readOnly')} /></Field>
              <Field label={t('ui.showcase.disabled')} layout="top" width="xl"><ComboDemo initial="1000" options={COMBO_OPTIONS} disabled ariaLabel={t('ui.showcase.disabled')} /></Field>
              <Field label={t('ui.showcase.invalid')} layout="top" width="xl"><ComboDemo initial="1000" options={COMBO_OPTIONS} invalid ariaLabel={t('ui.showcase.invalid')} /></Field>
              <Field label={t('ui.showcase.noMatch')} layout="top" width="xl"><ComboDemo options={[]} emptyText={t('search.noMatch')} ariaLabel={t('ui.showcase.noMatch')} /></Field>
              <Field label={t('ui.showcase.gridMode')} layout="top" width="xl"><ComboDemo initial="1000" options={COMBO_OPTIONS} inGrid ariaLabel={t('ui.showcase.gridMode')} /></Field>
            </div>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.loading')}>
                <ComboMenuStateDemo mode="loading" label={t('ui.showcase.openLoadingMenu')} />
              </Specimen>
              <Specimen label={t('ui.showcase.error')}>
                <ComboMenuStateDemo mode="error" label={t('ui.showcase.openErrorMenu')} />
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="datePickers" title={sectionTitle('datePickers')}>
            <div className="ui-showcase-form-row">
              <Field label={t('ui.showcase.default')} layout="top" width="md"><DateDemo initial="2026-12-21" ariaLabel={t('ui.showcase.default')} /></Field>
              <Field label={t('ui.showcase.readOnly')} layout="top" width="md"><DateDemo initial="2026-12-21" readOnly ariaLabel={t('ui.showcase.readOnly')} /></Field>
              <Field label={t('ui.showcase.disabled')} layout="top" width="md"><DateDemo initial="2026-12-21" disabled ariaLabel={t('ui.showcase.disabled')} /></Field>
              <Field label={t('ui.showcase.invalid')} layout="top" width="md"><DateDemo initial="2026-02-30" invalid ariaLabel={t('ui.showcase.invalid')} /></Field>
              <Field label={t('ui.showcase.dateRange')} layout="top" width="md"><DateDemo initial="2026-12-21" min="2026-12-01" max="2026-12-31" ariaLabel={t('ui.showcase.dateRange')} /></Field>
              <Field label={t('ui.showcase.defaultYear')} layout="top" width="md"><DateDemo initial="" defaultYear={2026} ariaLabel={t('ui.showcase.defaultYear')} /></Field>
              <Field label={t('ui.showcase.gridMode')} layout="top" width="md"><DateDemo initial="2026-12-21" inGrid ariaLabel={t('ui.showcase.gridMode')} /></Field>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="moneyInputs" title={sectionTitle('moneyInputs')}>
            <div className="ui-showcase-form-row">
              <Field label={t('ui.showcase.default')} layout="top" width="md"><MoneyDemo initial="1234.5" ariaLabel={t('ui.showcase.default')} /></Field>
              <Field label={t('ui.showcase.negative')} layout="top" width="md"><MoneyDemo initial="-50" allowNegative ariaLabel={t('ui.showcase.negative')} /></Field>
              <Field label={t('ui.showcase.unitPrice')} layout="top" width="md"><MoneyDemo initial="0.125" minDecimals={2} maxDecimals={4} ariaLabel={t('ui.showcase.unitPrice')} /></Field>
              <Field label={t('ui.showcase.zeroAsEmpty')} layout="top" width="md"><MoneyDemo initial="0" zeroAsEmpty ariaLabel={t('ui.showcase.zeroAsEmpty')} /></Field>
              <Field label={t('ui.showcase.calculated')} layout="top" width="md"><MoneyDemo initial="9999999999999.99" calculated ariaLabel={t('ui.showcase.calculated')} /></Field>
              <Field label={t('ui.showcase.readOnly')} layout="top" width="md"><MoneyDemo initial="1234.50" readOnly ariaLabel={t('ui.showcase.readOnly')} /></Field>
              <Field label={t('ui.showcase.disabled')} layout="top" width="md"><MoneyDemo initial="1234.50" disabled ariaLabel={t('ui.showcase.disabled')} /></Field>
              <Field label={t('ui.showcase.invalid')} layout="top" width="md"><MoneyDemo initial="1.005" invalid ariaLabel={t('ui.showcase.invalid')} /></Field>
              <Field label={t('ui.showcase.gridMode')} layout="top" width="md"><MoneyDemo initial="1234.5" inGrid ariaLabel={t('ui.showcase.gridMode')} /></Field>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="rateInputs" title={sectionTitle('rateInputs')}>
            <div className="ui-showcase-form-row">
              <Field label={t('ui.showcase.default')} layout="top" width="xl"><RateDemo initial="1" foreignCurrency="USD" baseCurrency="CAD" /></Field>
              <Field label={t('ui.showcase.precision')} layout="top" width="xl"><RateDemo initial="1.123456789" foreignCurrency="USD" baseCurrency="CAD" /></Field>
              <Field label={t('ui.showcase.baseCurrency')} layout="top" width="xl"><RateDemo initial="1" foreignCurrency="CAD" baseCurrency="CAD" /></Field>
              <Field label={t('ui.showcase.calculated')} layout="top" width="xl"><RateDemo initial="1.3652" foreignCurrency="USD" baseCurrency="CAD" calculated /></Field>
              <Field label={t('ui.showcase.readOnly')} layout="top" width="xl"><RateDemo initial="1.3652" foreignCurrency="USD" baseCurrency="CAD" readOnly /></Field>
              <Field label={t('ui.showcase.disabled')} layout="top" width="xl"><RateDemo initial="1.3652" foreignCurrency="USD" baseCurrency="CAD" disabled /></Field>
              <Field label={t('ui.showcase.invalid')} layout="top" width="xl"><RateDemo initial="0" foreignCurrency="USD" baseCurrency="CAD" invalid /></Field>
              <Field label={t('ui.showcase.gridMode')} layout="top" width="xl"><RateDemo initial="1.3652" inGrid /></Field>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="selectors" title={sectionTitle('selectors')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.account')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.default')} layout="top" width="xl"><AccountDemo initial="1000" ariaLabel={t('ui.showcase.account')} /></Field>
                  <Field label={t('ui.showcase.empty')} layout="top" width="xl"><AccountDemo empty ariaLabel={t('ui.showcase.accountEmpty')} /></Field>
                  <Field label={t('ui.showcase.readOnly')} layout="top" width="xl"><AccountDemo initial="1000" readOnly ariaLabel={t('ui.showcase.account')} /></Field>
                  <Field label={t('ui.showcase.disabled')} layout="top" width="xl"><AccountDemo initial="1000" disabled ariaLabel={t('ui.showcase.account')} /></Field>
                  <Field label={t('ui.showcase.invalid')} layout="top" width="xl"><AccountDemo initial="1000" invalid ariaLabel={t('ui.showcase.account')} /></Field>
                  <Field label={t('ui.showcase.gridMode')} layout="top" width="xl"><AccountDemo initial="1000" inGrid ariaLabel={t('ui.showcase.account')} /></Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.customer')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.default')} layout="top" width="xl"><PartyDemo kind="customer" initial="p-1" ariaLabel={t('ui.showcase.customer')} /></Field>
                  <Field label={t('ui.showcase.empty')} layout="top" width="xl"><PartyDemo kind="customer" empty ariaLabel={t('ui.showcase.customerEmpty')} /></Field>
                  <Field label={t('ui.showcase.readOnly')} layout="top" width="xl"><PartyDemo kind="customer" initial="p-1" readOnly ariaLabel={t('ui.showcase.customer')} /></Field>
                  <Field label={t('ui.showcase.disabled')} layout="top" width="xl"><PartyDemo kind="customer" initial="p-1" disabled ariaLabel={t('ui.showcase.customer')} /></Field>
                  <Field label={t('ui.showcase.invalid')} layout="top" width="xl"><PartyDemo kind="customer" initial="p-1" invalid ariaLabel={t('ui.showcase.customer')} /></Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.vendor')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.default')} layout="top" width="xl"><PartyDemo kind="vendor" initial="p-3" ariaLabel={t('ui.showcase.vendor')} /></Field>
                  <Field label={t('ui.showcase.empty')} layout="top" width="xl"><PartyDemo kind="vendor" empty ariaLabel={t('ui.showcase.vendorEmpty')} /></Field>
                  <Field label={t('ui.showcase.readOnly')} layout="top" width="xl"><PartyDemo kind="vendor" initial="p-3" readOnly ariaLabel={t('ui.showcase.vendor')} /></Field>
                  <Field label={t('ui.showcase.disabled')} layout="top" width="xl"><PartyDemo kind="vendor" initial="p-3" disabled ariaLabel={t('ui.showcase.vendor')} /></Field>
                  <Field label={t('ui.showcase.invalid')} layout="top" width="xl"><PartyDemo kind="vendor" initial="p-3" invalid ariaLabel={t('ui.showcase.vendor')} /></Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.taxCode')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.default')} layout="top" width="xl"><TaxDemo initial="GST5" ariaLabel={t('ui.showcase.taxCode')} /></Field>
                  <Field label={t('ui.showcase.empty')} layout="top" width="xl"><TaxDemo empty ariaLabel={t('ui.showcase.taxEmpty')} /></Field>
                  <Field label={t('ui.showcase.readOnly')} layout="top" width="xl"><TaxDemo initial="GST5" readOnly ariaLabel={t('ui.showcase.taxCode')} /></Field>
                  <Field label={t('ui.showcase.disabled')} layout="top" width="xl"><TaxDemo initial="GST5" disabled ariaLabel={t('ui.showcase.taxCode')} /></Field>
                  <Field label={t('ui.showcase.invalid')} layout="top" width="xl"><TaxDemo initial="GST5" invalid ariaLabel={t('ui.showcase.taxCode')} /></Field>
                  <Field label={t('ui.showcase.gridMode')} layout="top" width="xl"><TaxDemo initial="GST5" inGrid ariaLabel={t('ui.showcase.taxCode')} /></Field>
                </div>
              </Specimen>
              <Specimen label={t('ui.showcase.currency')}>
                <div className="ui-showcase-form-row">
                  <Field label={t('ui.showcase.default')} layout="top" width="sm"><CurrencyDemo initial="CAD" allowed={['CAD', 'USD', 'EUR']} ariaLabel={t('ui.showcase.currency')} /></Field>
                  <Field label={t('ui.showcase.freeText')} layout="top" width="sm"><CurrencyDemo initial="NZD" ariaLabel={t('ui.showcase.currency')} /></Field>
                  <Field label={t('ui.showcase.readOnly')} layout="top" width="sm"><CurrencyDemo initial="CAD" readOnly ariaLabel={t('ui.showcase.currency')} /></Field>
                  <Field label={t('ui.showcase.disabled')} layout="top" width="sm"><CurrencyDemo initial="CAD" disabled ariaLabel={t('ui.showcase.currency')} /></Field>
                  <Field label={t('ui.showcase.invalid')} layout="top" width="sm"><CurrencyDemo initial="US" invalid ariaLabel={t('ui.showcase.currency')} /></Field>
                  <Field label={t('ui.showcase.gridMode')} layout="top" width="sm"><CurrencyDemo initial="CAD" inGrid ariaLabel={t('ui.showcase.currency')} /></Field>
                </div>
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="checkboxes" title={sectionTitle('checkboxes')}>
            <div className="ui-showcase-row">
              <CheckboxDemo label={t('ui.showcase.unchecked')} />
              <CheckboxDemo initial label={t('ui.showcase.checked')} />
              <Checkbox checked={indeterminate} indeterminate onChange={setIndeterminate} label={t('ui.showcase.indeterminate')} />
              <CheckboxDemo label={t('ui.showcase.disabled')} disabled />
              <CheckboxDemo initial label={t('ui.showcase.disabled')} disabled />
              <CheckboxDemo ariaLabel={t('ui.grid.selectRow')} />
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="tabs" title={sectionTitle('tabs')}>
            <TabsDemo />
          </ShowcaseSection>

          <ShowcaseSection id="search" title={sectionTitle('search')}>
            <SearchDemo />
          </ShowcaseSection>

          <ShowcaseSection id="filterBar" title={sectionTitle('filterBar')}>
            <FilterDemo />
          </ShowcaseSection>

          <ShowcaseSection id="messages" title={sectionTitle('messages')}>
            <div className="ui-showcase-stack">
              <MessageBar tone="error" dismissible={false}>{t('ui.error.generic')}</MessageBar>
              <MessageBar tone="warning" action={{ label: t('ui.action.retry'), onClick: done }}>{t('ui.showcase.warningMessage')}</MessageBar>
              <MessageBar tone="info">{t('ui.showcase.infoMessage')}</MessageBar>
              <MessageBar tone="error" action={{ label: t('ui.action.retry'), onClick: done }} onDismiss={done}>{t('ui.error.generic')}</MessageBar>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="loading" title={sectionTitle('loading')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.loadingCenter')}>
                <div className="ui-showcase-loading-box"><Loading variant="center" /></div>
              </Specimen>
              <Specimen label={t('ui.showcase.loadingInline')}>
                <Loading variant="inline" label={t('common.loading')} />
              </Specimen>
              <Specimen label={t('ui.showcase.loadingBar')}>
                <div className="ui-showcase-loading-box"><Loading variant="bar" /></div>
              </Specimen>
              <Specimen label={t('ui.showcase.loadingSkeleton')}>
                <div className="ui-showcase-grid">
                  <Loading
                    variant="skeleton-table"
                    columns={[
                      { key: 'code', label: t('ui.showcase.code'), width: 96 },
                      { key: 'name', label: t('doc.name'), width: 220 },
                      { key: 'amount', label: t('doc.amount'), width: 180 },
                    ]}
                  />
                </div>
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="empty" title={sectionTitle('empty')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.emptyNone')}>
                <EmptyState kind="none" title={t('ui.showcase.emptyTable')} description={t('ui.showcase.emptyTableDescription')} action={{ label: t('action.new'), onClick: done }} />
              </Specimen>
              <Specimen label={t('ui.showcase.emptyFiltered')}>
                <EmptyState kind="filtered" title={t('ui.showcase.emptyTable')} action={{ label: t('search.clear'), onClick: done }} />
              </Specimen>
              <Specimen label={t('ui.showcase.inline')}>
                <EmptyState kind="none" title={t('ui.showcase.emptyTable')} inline />
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="error" title={sectionTitle('error')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.default')}><ErrorState message={t('ui.error.generic')} onRetry={done} /></Specimen>
              <Specimen label={t('ui.showcase.retrying')}><ErrorState retrying onRetry={done} /></Specimen>
              <Specimen label={t('ui.showcase.forbidden')}><ErrorState forbidden onRetry={done} /></Specimen>
              <Specimen label={t('ui.showcase.inline')}><ErrorState inline onRetry={done} /></Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="badges" title={sectionTitle('badges')}>
            <div className="ui-showcase-stack">
              <div className="ui-showcase-row">
                {(Object.keys(toneLabels) as Array<keyof typeof toneLabels>).map((tone) => (
                  <Badge key={tone} tone={tone}>{toneLabels[tone]}</Badge>
                ))}
              </div>
              <div className="ui-showcase-row">
                {['posted', 'partial', 'paid', 'void'].map((status) => <DocStatusBadge key={status} status={status} />)}
              </div>
              <div className="ui-showcase-row">
                <AllocStatusBadge status="posted" amount="100.00" unallocated="100.00" />
                <AllocStatusBadge status="posted" amount="100.00" unallocated="40.00" />
                <AllocStatusBadge status="posted" amount="100.00" unallocated="0.00" />
                <AllocStatusBadge status="void" amount="100.00" unallocated="100.00" />
              </div>
              <div className="ui-showcase-row">
                {['open', 'locked', 'closed'].map((status) => <PeriodStatusBadge key={status} status={status} />)}
                {['active', 'terminated'].map((status) => <ActiveBadge key={status} status={status} />)}
              </div>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="panels" title={sectionTitle('panels')}>
            <div className="ui-showcase-specimens">
              <Specimen label={t('ui.showcase.default')}>
                <Panel title={t('ui.showcase.panelTitle')} actions={<Button size="sm" icon={Plus}>{t('action.new')}</Button>} padding="default">
                  <p>{t('ui.showcase.panelBody')}</p>
                </Panel>
              </Specimen>
              <Specimen label={t('ui.showcase.noPadding')}>
                <Panel padding="none"><div className="ui-showcase-panel-content">{t('ui.showcase.panelBody')}</div></Panel>
              </Specimen>
              <Specimen label={t('ui.showcase.fill')}>
                <div className="ui-showcase-panel-fill">
                  <Panel title={t('ui.showcase.panelTitle')} padding="default" fill>
                    <div className="ui-showcase-panel-scroll">{t('ui.showcase.panelBody')}</div>
                  </Panel>
                </div>
              </Specimen>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="dialogs" title={sectionTitle('dialogs')}>
            <DialogDemo onDone={done} />
          </ShowcaseSection>

          <ShowcaseSection id="confirms" title={sectionTitle('confirms')}>
            <div className="ui-showcase-row">
              <Button variant="danger" onClick={() => runConfirm(true)}>{t('ui.showcase.dangerConfirm')}</Button>
              <Button onClick={() => runConfirm(false)}>{t('ui.showcase.normalConfirm')}</Button>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="toasts" title={sectionTitle('toasts')}>
            <div className="ui-showcase-row">
              <Button onClick={() => toast.success(t('ui.showcase.toastSaved'))}>{t('ui.showcase.showToast')}</Button>
              <Button onClick={() => showToasts(true)}>{t('ui.showcase.showToastAction')}</Button>
              <Button onClick={() => showToasts(false)}>{t('ui.showcase.showFourToasts')}</Button>
            </div>
          </ShowcaseSection>

          <ShowcaseSection id="dataGrid" title={sectionTitle('dataGrid')} description={t('ui.showcase.dataGridDescription')}>
            <DataGridDemo onDone={done} />
          </ShowcaseSection>
        </main>
      </div>
    </div>
  );
}
