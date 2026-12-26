import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { createBrowserRouter, RouterProvider, useRouteError } from 'react-router-dom';
import App from './App';
import { LanguageProvider } from './lib/i18n';
import './styles/index.css';
import './styles.css';
import { initDensity } from './ui/density';
import { initViewport } from './ui/viewport';
import { PageError } from './ui/ErrorBoundary';

// 首屏前写入密度与视口断点属性，避免样式闪烁。
initDensity();
initViewport();

// A data router, so a page with unsaved input can hold navigation (useBlocker).
// App declares its own <Routes> below the catch-all.
const router = createBrowserRouter([{ path: '*', element: <App />, errorElement: <ShellError /> }]);

/** The shell itself failed; a page that fails is caught inside it (AppShell). */
function ShellError() {
  return <LanguageProvider><PageError error={useRouteError()} /></LanguageProvider>;
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
