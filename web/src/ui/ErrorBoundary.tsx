import { Component, type ReactNode } from 'react';
import { useLocation } from 'react-router-dom';
import { ErrorState } from './ErrorState';
import { useLang } from '../lib/i18n';

/** A part of the program that could not be fetched, e.g. after an upgrade. */
const isMissingPart = (e: unknown) => /dynamically imported module|module script failed|preload CSS/i.test(String(e));

/** What is shown instead of a page that failed to draw. */
export function PageError({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const { t } = useLang();
  const { pathname } = useLocation();
  const company = /^\/c\/[^/]+/.exec(pathname)?.[0];
  // Drawing again only helps when the program is all there.
  const retry = onRetry && !isMissingPart(error) ? onRetry : () => window.location.reload();
  return (
    <div className="page">
      <main className="content">
        <section className="card">
          <ErrorState title={t('ui.error.render')} message={error instanceof Error ? error.message : String(error)} onRetry={retry}
            link={{ label: t(company ? 'ui.error.toHome' : 'ui.error.toRoot'), href: company ?? '/' }} />
        </section>
      </main>
    </div>
  );
}

interface Props {
  /** Another value here (the address) clears the error. */
  resetKey: string;
  children: ReactNode;
}

/** Keeps an error in one page from taking the menu and toolbar down with it. */
export class ErrorBoundary extends Component<Props, { failed: boolean; error: unknown }> {
  state = { failed: false, error: undefined as unknown };

  static getDerivedStateFromError(error: unknown) {
    return { failed: true, error };
  }

  componentDidUpdate(prev: Props) {
    if (this.state.failed && prev.resetKey !== this.props.resetKey) this.clear();
  }

  clear = () => this.setState({ failed: false, error: undefined });

  render() {
    return this.state.failed ? <PageError error={this.state.error} onRetry={this.clear} /> : this.props.children;
  }
}
