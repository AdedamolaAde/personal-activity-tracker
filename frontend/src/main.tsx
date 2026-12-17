import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './juice.css'
import './editorial.css'
import App from './App.tsx'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
