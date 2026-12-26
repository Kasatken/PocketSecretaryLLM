import { Component, type ErrorInfo, type ReactNode } from 'react'
import { Button, Empty } from '../ui'

/** Последний рубеж: вместо белого экрана — что случилось и как выйти. */
export class ErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Экран сломался', error, info.componentStack)
  }

  render() {
    if (!this.state.failed) return this.props.children
    return (
      <main style={{ display: 'grid', placeItems: 'center', minHeight: '100dvh', padding: '1.5rem' }}>
        <Empty title="Экран не открылся" action={<Button look="primary" onClick={() => window.location.assign(`${import.meta.env.BASE_URL}app`)}>Обновить</Button>}>
          Дела целы: они хранятся в вашем Google Календаре.
        </Empty>
      </main>
    )
  }
}
