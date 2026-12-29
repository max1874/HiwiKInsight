import { useId, type ReactNode } from 'react'
import { QueryCache, QueryClient, QueryClientProvider, useMutation, useQuery } from '@tanstack/react-query'
import { BrowserRouter, Navigate, Outlet, Route, Routes, useLocation } from 'react-router'
import { ApiError, api, isUnauthorized, type AppOrder } from './api'
import { MetaProvider } from './data'
import { ThemeProvider } from './theme'
import { AppOrderProvider, clearLegacyPins, PrefsProvider, setMoneyBasis } from './prefs'
import { AppShell, Logo } from './components/Layout'
import { ErrorState } from './components/ui'
import { ErrorBoundary } from './components/ErrorBoundary'
import { Overview } from './pages/Overview'
import { PortfolioPage } from './pages/Portfolio'
import { GlobalOverview } from './pages/GlobalOverview'
import { ActivityPage } from './pages/Activity'
import { RetentionPage } from './pages/Retention'
import { ModulesPage } from './pages/Modules'
import { UsersPage } from './pages/Users'
import { UserDetailPage } from './pages/UserDetail'
import { RevenuePage } from './pages/Revenue'
import { AcquisitionPage } from './pages/Acquisition'
import { DevicesPage } from './pages/Devices'
import { EventsPage } from './pages/Events'
import { ErrorsPage } from './pages/Errors'
import { SettingsPage } from './pages/Settings'
import { SignInPage } from './pages/SignIn'

const queryClient: QueryClient = new QueryClient({
  // A 401 from any query means the session ended: refetch meta, which then shows the sign-in page
  queryCache: new QueryCache({
    onError: (error, query) => {
      if (isUnauthorized(error) && query.queryKey[0] !== 'meta' && query.queryKey[0] !== 'me') queryClient.invalidateQueries({ queryKey: ['meta'] })
    },
  }),
  defaultOptions: {
    queries: {
      staleTime: 60_000,
      refetchOnWindowFocus: false,
      retry: (count, error) => !isUnauthorized(error) && count < 1,
    },
  },
})

function SessionOrder({ children }: { children: ReactNode }) {
  // A new login must never reuse a previous session's cached order or delayed PUT response.
  const session = useId()
  const queryKey = ['app-order', session]
  const save = useMutation({
    mutationFn: api.saveAppOrder,
    scope: { id: session },
    networkMode: 'always',
    onMutate: () => queryClient.cancelQueries({ queryKey }),
    onSuccess: (saved, { importing }) => {
      queryClient.setQueryData(queryKey, saved)
      if (importing) clearLegacyPins()
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 409) window.location.reload()
      if (isUnauthorized(error)) void queryClient.invalidateQueries({ queryKey: ['meta'] })
    },
  })
  const order = useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      const next = await api.appOrder(signal)
      const current = queryClient.getQueryData<AppOrder>(queryKey)
      // A different tab can switch accounts without unmounting this one.
      if (!signal.aborted && current && current.account !== next.account) {
        window.location.reload()
        return current
      }
      return next
    },
    enabled: !save.isPending, networkMode: 'always', gcTime: 0,
    refetchOnWindowFocus: 'always', refetchInterval: 60_000,
  })
  return <AppOrderProvider order={order} save={save}>{children}</AppOrderProvider>
}

function Protected() {
  const loc = useLocation()
  const meta = useQuery({
    queryKey: ['meta'], queryFn: api.meta, staleTime: 5 * 60_000,
    refetchInterval: (q) => q.state.data?.icons_pending && !isUnauthorized(q.state.error) ? 5_000 : false,
  })
  if (meta.isPending) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-bg">
        <div className="animate-pulse"><Logo /></div>
      </div>
    )
  }
  if (isUnauthorized(meta.error)) return <SignInPage />
  if (!meta.data) return <div className="min-h-screen bg-bg pt-24"><ErrorState error={meta.error} onRetry={() => meta.refetch()} /></div>
  setMoneyBasis(meta.data.currency, meta.data.fx)
  return (
    <MetaProvider meta={meta.data}>
      <SessionOrder>
        <AppShell>
          <ErrorBoundary key={loc.pathname}>
            <Outlet />
          </ErrorBoundary>
        </AppShell>
      </SessionOrder>
    </MetaProvider>
  )
}

export function App() {
  return (
    <ThemeProvider>
      <PrefsProvider>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter basename="/dashboard">
          <Routes>
            <Route element={<Protected />}>
              <Route index element={<PortfolioPage />} />
              <Route path="global" element={<GlobalOverview />} />
              <Route path="overview" element={<Overview />} />
              <Route path="activity" element={<ActivityPage />} />
              <Route path="retention" element={<RetentionPage />} />
              <Route path="modules" element={<ModulesPage />} />
              <Route path="users" element={<UsersPage />} />
              <Route path="users/:id" element={<UserDetailPage />} />
              <Route path="acquisition" element={<AcquisitionPage />} />
              <Route path="revenue" element={<RevenuePage />} />
              <Route path="devices" element={<DevicesPage />} />
              <Route path="events" element={<EventsPage />} />
              <Route path="errors" element={<ErrorsPage />} />
              <Route path="settings" element={<SettingsPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
        </BrowserRouter>
      </QueryClientProvider>
      </PrefsProvider>
    </ThemeProvider>
  )
}
