import { Component } from 'react'

export default class ErrorBoundary extends Component {
  constructor(props) {
    super(props)
    this.state = { error: null }
  }

  static getDerivedStateFromError(error) {
    return { error }
  }

  componentDidCatch(error, info) {
    if (import.meta.env.DEV) console.error('wallt render error', error, info)
  }

  render() {
    if (this.state.error) {
      return (
        <div className="fatal-screen">
          <div className="glass fatal-card" role="alert">
            <img src="/logo.svg" width="56" height="56" alt="" />
            <h1>Ada yang tidak beres</h1>
            <p>Aplikasi gagal merender halaman ini. Muat ulang untuk melanjutkan; data kamu tidak berubah.</p>
            <button className="btn primary" type="button" onClick={() => window.location.reload()}>
              Muat ulang
            </button>
          </div>
        </div>
      )
    }
    return this.props.children
  }
}
