import { useState } from 'react'
import { RotateCcw, Loader2, AlertTriangle } from 'lucide-react'
import toast from 'react-hot-toast'
import { demoApi } from '@/services/api'
import { useAuthStore } from '@/store/authStore'

// Shown only on the demo installation. Resets the demo to a fresh copy of the live data.
export default function DemoSettings() {
  const { logout } = useAuthStore() as any
  const [confirming, setConfirming] = useState(false)
  const [running, setRunning] = useState(false)
  const [secondsLeft, setSecondsLeft] = useState(0)

  const startReset = async () => {
    setRunning(true)
    try {
      await demoApi.reset()
    } catch (err: any) {
      setRunning(false)
      setConfirming(false)
      toast.error(err?.response?.data?.message ?? 'Could not start the reset')
      return
    }
    // The demo restarts and all logins are recreated, so sign out and reload when it is back.
    let left = 150
    setSecondsLeft(left)
    const timer = setInterval(async () => {
      left -= 5
      setSecondsLeft(Math.max(left, 0))
      if (left <= 120) {
        try {
          const res = await fetch('/api/health', { cache: 'no-store' })
          if (res.ok && left <= 60) {
            clearInterval(timer)
            try { logout?.() } catch { /* ignore */ }
            try { localStorage.clear() } catch { /* ignore */ }
            window.location.href = '/'
          }
        } catch { /* server restarting */ }
      }
      if (left <= 0) {
        clearInterval(timer)
        try { localStorage.clear() } catch { /* ignore */ }
        window.location.href = '/'
      }
    }, 5000)
  }

  return (
    <div className="max-w-xl">
      <div className="bg-white rounded-2xl border border-gray-100 shadow-sm p-6">
        <div className="flex items-start gap-3 mb-4">
          <div className="w-10 h-10 rounded-xl bg-amber-100 flex items-center justify-center flex-shrink-0">
            <RotateCcw size={18} className="text-amber-600" />
          </div>
          <div>
            <h2 className="text-base font-bold text-gray-900">Reset demo</h2>
            <p className="text-sm text-gray-500 mt-0.5">
              Throws away everything entered in this demo and loads a fresh copy of the current data.
              All logins are removed and the default demo admin is created again.
            </p>
          </div>
        </div>

        {running ? (
          <div className="rounded-xl bg-violet-50 border border-violet-100 px-4 py-3 flex items-center gap-3">
            <Loader2 size={16} className="animate-spin text-violet-600" />
            <p className="text-sm text-violet-700">
              Resetting the demo… you will be signed out automatically when it is ready
              {secondsLeft > 0 ? ` (about ${secondsLeft}s)` : ''}.
            </p>
          </div>
        ) : confirming ? (
          <div className="space-y-3">
            <div className="rounded-xl bg-amber-50 border border-amber-200 px-4 py-3 flex gap-2">
              <AlertTriangle size={15} className="text-amber-500 mt-0.5 shrink-0" />
              <p className="text-xs text-amber-700">
                Everything entered in the demo will be lost and you will be signed out.
                The password of the demo admin goes back to its starting value.
              </p>
            </div>
            <div className="flex gap-3">
              <button onClick={() => setConfirming(false)}
                className="flex-1 border border-gray-200 py-2.5 rounded-xl text-sm font-medium text-gray-600 hover:bg-gray-50 transition-colors">
                Cancel
              </button>
              <button onClick={startReset}
                className="flex-1 bg-amber-500 hover:bg-amber-600 text-white py-2.5 rounded-xl text-sm font-semibold transition-colors">
                Yes, reset the demo
              </button>
            </div>
          </div>
        ) : (
          <button onClick={() => setConfirming(true)}
            className="bg-amber-500 hover:bg-amber-600 text-white px-5 py-2.5 rounded-xl text-sm font-semibold flex items-center gap-2 transition-colors">
            <RotateCcw size={14} /> Reset demo
          </button>
        )}
      </div>
    </div>
  )
}
