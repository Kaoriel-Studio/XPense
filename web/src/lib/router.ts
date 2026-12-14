import { useEffect, useState } from 'react'

export type RouteName = 'dashboard' | 'income' | 'expenses' | 'savings' | 'analytics' | 'templates' | 'hero' | 'assistant' | 'family' | 'admin'

export interface Route {
  name: RouteName
  params: URLSearchParams
}

const NAMES = new Set<string>(['dashboard', 'income', 'expenses', 'savings', 'analytics', 'templates', 'hero', 'assistant', 'family', 'admin'])

function parse(): Route {
  const hash = window.location.hash.replace(/^#\/?/, '')
  const [path, query = ''] = hash.split('?')
  const name = (NAMES.has(path) ? path : 'dashboard') as RouteName
  return { name, params: new URLSearchParams(query) }
}

export function useRoute(): Route {
  const [route, setRoute] = useState(parse)
  useEffect(() => {
    const on = () => {
      setRoute(parse())
      window.scrollTo({ top: 0 })
    }
    window.addEventListener('hashchange', on)
    return () => window.removeEventListener('hashchange', on)
  }, [])
  return route
}

export function href(name: RouteName, params?: Record<string, string | number>) {
  const q = params ? new URLSearchParams(Object.entries(params).map(([k, v]) => [k, String(v)])).toString() : ''
  return `#/${name === 'dashboard' ? '' : name}${q ? `?${q}` : ''}`
}

export function navigate(name: RouteName, params?: Record<string, string | number>) {
  window.location.hash = href(name, params)
}
