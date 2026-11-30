import { useEffect, useState, useSyncExternalStore } from 'react';
import { getSessionIdentity, subscribeToSession } from '../api/auth-token';
import { App, ConfigProvider } from 'antd';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { AppRoutes } from '../routes';
import { ErrorBoundary } from './ErrorBoundary';
import { appTheme } from './theme';

export function AppProviders() {
  const session = useSyncExternalStore(subscribeToSession, getSessionIdentity);
  return <SessionProviders key={session ?? 'guest'} authenticated={session !== null} />;
}

function SessionProviders({ authenticated }: { authenticated: boolean }) {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: {
          queries: {
            staleTime: 5 * 60 * 1000,
            gcTime: 15 * 60 * 1000,
            retry: 1,
            refetchOnWindowFocus: false,
          },
        },
      }),
  );
  useEffect(() => () => queryClient.clear(), [queryClient]);

  return (
    <QueryClientProvider client={queryClient}>
      <ConfigProvider theme={appTheme}>
        <App component={false}>
          <ErrorBoundary>
            <AppRoutes authenticated={authenticated} />
          </ErrorBoundary>
        </App>
      </ConfigProvider>
    </QueryClientProvider>
  );
}
