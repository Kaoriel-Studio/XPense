import { lazy, Suspense } from 'react'
import { DataProvider, useData } from './lib/store'
import { useRoute } from './lib/router'
import { Layout } from './components/Layout'
import { Button, Spinner } from './components/ui'
import { Icon } from './components/Icon'
import { ErrorBoundary } from './components/ErrorBoundary'
import { Dashboard } from './views/Dashboard'
import { IncomeView } from './views/IncomeView'
import { ExpensesView } from './views/ExpensesView'
import { SavingsView } from './views/SavingsView'
import { TemplatesView } from './views/TemplatesView'
import { HeroView } from './views/HeroView'
import { AuthGate } from './components/AuthScreen'
import { FamilyView } from './views/FamilyView'
import { AdminView } from './views/AdminView'
import { useSession } from './lib/session'

const AssistantView = lazy(() => import('./views/AssistantView').then((m) => ({ default: m.AssistantView })))
const AnalyticsView = lazy(() => import('./views/AnalyticsView').then((m) => ({ default: m.AnalyticsView })))

function Screen() {
  const route = useRoute()
  const { loading, loadError, refresh, summary } = useData()
  const key = `${route.name}?${route.params.toString()}`

  let body
  if (loading) body = <Spinner />
  else if (loadError && !summary)
    body = (
      <div className="panel mx-auto mt-10 flex max-w-md flex-col items-center gap-3 p-6 text-center">
        <Icon name="warning-diamond" size={40} className="text-danger" />
        <p className="font-pixel text-lg">Не удалось загрузить данные</p>
        <p className="text-sm text-muted">{loadError}</p>
        <Button variant="gold" icon="undo" onClick={() => refresh()}>
          Повторить
        </Button>
      </div>
    )
  else
    switch (route.name) {
      case 'income':
        body = <IncomeView key={key} params={route.params} />
        break
      case 'expenses':
        body = <ExpensesView />
        break
      case 'savings':
        body = <SavingsView key={key} params={route.params} />
        break
      case 'analytics':
        body = (
          <Suspense fallback={<Spinner />}>
            <AnalyticsView params={route.params} />
          </Suspense>
        )
        break
      case 'hero':
        body = <HeroView />
        break
      case 'assistant':
        body = (
          <Suspense fallback={<Spinner />}>
            <AssistantView />
          </Suspense>
        )
        break
      case 'family':
        body = <FamilyView />
        break
      case 'admin':
        body = <AdminView />
        break
      case 'templates':
        body = <TemplatesView key={key} params={route.params} />
        break
      default:
        body = <Dashboard />
    }

  return (
    <Layout route={route.name}>
      <ErrorBoundary key={route.name}>{body}</ErrorBoundary>
    </Layout>
  )
}

function Budget() {
  const { budget, family } = useSession()
  return (
    <DataProvider key={budget === 'family' ? `family-${family?.id}` : 'personal'}>
      <Screen />
    </DataProvider>
  )
}

export default function App() {
  return (
    <AuthGate>
      <Budget />
    </AuthGate>
  )
}
