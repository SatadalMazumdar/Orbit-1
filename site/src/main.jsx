import React from 'react'
import { createRoot } from 'react-dom/client'
import App from './App.jsx'
import AgentsPage from './AgentsPage.jsx'
import './index.css'

const page = location.pathname.replace(/\/+$/, '') === '/agents' ? <AgentsPage /> : <App />
createRoot(document.getElementById('root')).render(<React.StrictMode>{page}</React.StrictMode>)
