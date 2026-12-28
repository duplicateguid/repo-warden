import React from 'react';
import ReactDOM from 'react-dom/client';
import { BrowserRouter } from 'react-router';
import App from './app/App';
import { ErrorBoundary } from './app/components/ErrorBoundary';
import { SessionProvider } from './app/context/SessionContext';
import { applySavedTheme, ThemeProvider } from './app/context/ThemeContext';
import { AppearanceProvider } from './app/context/AppearanceContext';
import { NotificationProvider } from './app/context/NotificationContext';
import './styles/index.css';
// The bundled interface font (SIL OFL 1.1), every weight in one variable file.
import '@fontsource-variable/inter/wght.css';
// The bundled Tarot card title font (SIL OFL 1.1), upright and italic.
import './styles/fonts.css';
import { RepoLabelsProvider } from './app/context/RepoLabelsContext';
import { installChunkReload } from './app/lib/chunkReload';

installChunkReload();
applySavedTheme();

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <ErrorBoundary name="Arcanum" scope="app">
      <ThemeProvider>
        <AppearanceProvider>
          <SessionProvider>
            <NotificationProvider>
              <RepoLabelsProvider>
                <BrowserRouter>
                  <App />
                </BrowserRouter>
              </RepoLabelsProvider>
            </NotificationProvider>
          </SessionProvider>
        </AppearanceProvider>
      </ThemeProvider>
    </ErrorBoundary>
  </React.StrictMode>
);
