import { createRoot } from 'react-dom/client';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { App } from './app';
import './style.css';

const query = new QueryClient({ defaultOptions: { queries: { staleTime: 1_000, retry: 1 } } });
createRoot(document.getElementById('root')!).render(<QueryClientProvider client={query}><App /></QueryClientProvider>);
