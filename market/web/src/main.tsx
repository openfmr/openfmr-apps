import { LookProvider, TextProvider } from '@openfmr/kit'
import '@openfmr/kit/kit.css'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { App } from './App'
import './market.css'
import { languages } from './text'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <TextProvider languages={languages}>
      <LookProvider>
        <App />
      </LookProvider>
    </TextProvider>
  </StrictMode>,
)
