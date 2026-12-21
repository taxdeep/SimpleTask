import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import App from './App';
import './styles/index.css';
import './styles.css';
import { initDensity } from './ui/density';
import { initViewport } from './ui/viewport';

// 首屏前写入密度与视口断点属性，避免样式闪烁。
initDensity();
initViewport();

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <App />
    </BrowserRouter>
  </StrictMode>,
);
