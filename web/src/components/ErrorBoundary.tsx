import { Component, type ReactNode } from 'react'
import { Icon } from './Icon'
import { Button } from './ui'

export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (!this.state.failed) return this.props.children
    return (
      <div className="panel mx-auto mt-10 flex max-w-md flex-col items-center gap-3 p-6 text-center">
        <Icon name="warning-diamond" size={40} className="text-danger" />
        <p className="font-pixel text-lg">Раздел не открылся</p>
        <p className="text-sm text-muted">Возможно, приложение обновилось или пропала связь.</p>
        <Button variant="gold" icon="undo" onClick={() => window.location.reload()}>
          Обновить страницу
        </Button>
      </div>
    )
  }
}
