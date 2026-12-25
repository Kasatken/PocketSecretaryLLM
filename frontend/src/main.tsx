import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './app/App'
import { watchTheme } from './app/theme'
import { restore } from './features/session/session'
import './styles/tokens.css'
import './styles/base.css'

async function start() {
  // Витрина без сервера (`npm run dev:demo`): на /api отвечают вымышленные данные. В обычную сборку этот код не попадает.
  if (import.meta.env.MODE === 'demo') (await import('./demo/mockApi')).installDemoApi()
  watchTheme()
  void restore()
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  )
}

void start()
