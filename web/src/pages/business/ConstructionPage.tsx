import { useState, useEffect, useMemo, useRef } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Building2, Plus, X, ArrowLeft, Loader2, AlertTriangle,
  Pencil, Trash2, ChevronDown, Calendar,
} from 'lucide-react'
import toast from 'react-hot-toast'
import { constructionApi, ConstructionEntry } from '@/services/businessApi'

// ─── helpers ──────────────────────────────────────────────────────────────────

const today = () => new Date().toISOString().slice(0, 10)
const isoDate = (d: Date) => d.toISOString().slice(0, 10)
const fmtDate = (s: string) => {
  const [y, m, d] = s.split('-')
  return `${d}/${m}/${y}`
}
const fmtKg = (n: number) => n > 0 ? `${n.toLocaleString('en-IN')} kg` : '—'

// ─── Date Range Picker ────────────────────────────────────────────────────────

type Preset = 'today' | '7d' | '30d' | 'month' | ''

const PRESETS: { key: Preset; label: string }[] = [
  { key: 'today', label: 'Today' },
  { key: '7d',   label: 'Last 7 days' },
  { key: '30d',  label: 'Last 30 days' },
  { key: 'month',label: 'This month' },
]

function applyPreset(key: Preset): [string, string] {
  const now = new Date()
  if (key === 'today')  return [isoDate(now), isoDate(now)]
  if (key === '7d')     { const d = new Date(now); d.setDate(d.getDate()-6); return [isoDate(d), isoDate(now)] }
  if (key === '30d')    { const d = new Date(now); d.setDate(d.getDate()-29); return [isoDate(d), isoDate(now)] }
  if (key === 'month')  { const d = new Date(now.getFullYear(), now.getMonth(), 1); return [isoDate(d), isoDate(now)] }
  return ['', '']
}

function DateRangePicker({ fromDate, toDate, onChange }: { fromDate: string; toDate: string; onChange: (f: string, t: string) => void }) {
  const [open, setOpen] = useState(false)
  const [preset, setPreset] = useState<Preset>('30d')
  const [customFrom, setCustomFrom] = useState('')
  const [customTo, setCustomTo] = useState('')
  const [pos, setPos] = useState({ top: 0, right: 0 })
  const btnRef = useRef<HTMLButtonElement>(null)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const h = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node) && !btnRef.current?.contains(e.target as Node)) setOpen(false) }
    document.addEventListener('mousedown', h)
    return () => document.removeEventListener('mousedown', h)
  }, [])

  const handleOpen = () => {
    if (btnRef.current) {
      const r = btnRef.current.getBoundingClientRect()
      setPos({ top: r.bottom + 6, right: window.innerWidth - r.right })
    }
    setOpen(o => !o)
  }

  const selectPreset = (key: Preset) => {
    setPreset(key); setCustomFrom(''); setCustomTo('')
    const [f, t] = applyPreset(key); onChange(f, t); setOpen(false)
  }

  const applyCustom = () => {
    setPreset(''); onChange(customFrom, customTo); setOpen(false)
  }

  const clear = () => { setPreset(''); setCustomFrom(''); setCustomTo(''); onChange('', '') }
  const hasDate = fromDate || toDate
  const activeLabel = preset ? PRESETS.find(p => p.key === preset)?.label : hasDate ? `${fromDate} → ${toDate}` : undefined

  return (
    <div className="relative">
      <button ref={btnRef} onClick={handleOpen}
        className={`inline-flex items-center gap-2 px-3.5 py-2 text-sm font-medium rounded-xl border transition-all ${
          hasDate ? 'bg-white/20 border-white/40 text-white backdrop-blur-sm' : 'bg-white/10 border-white/20 text-white/90 hover:bg-white/20 hover:border-white/40 backdrop-blur-sm'
        }`}>
        <Calendar size={14} />
        <span>{activeLabel ?? 'Filter by Date'}</span>
        {hasDate
          ? <X size={13} onClick={e => { e.stopPropagation(); clear() }} className="ml-1 opacity-70 hover:opacity-100" />
          : <ChevronDown size={13} className={`transition-transform ${open ? 'rotate-180' : ''}`} />}
      </button>
      {open && (
        <div ref={ref} style={{ position: 'fixed', top: pos.top, right: pos.right, zIndex: 9999 }} className="bg-white rounded-2xl shadow-xl border border-gray-100 w-72">
          <div className="p-2">
            {PRESETS.map(p => (
              <button key={p.key} onClick={() => selectPreset(p.key)}
                className={`w-full text-left px-3 py-2 text-sm rounded-lg transition-colors ${preset === p.key ? 'bg-violet-50 text-violet-700 font-medium' : 'text-gray-700 hover:bg-gray-50'}`}>
                {p.label}
              </button>
            ))}
          </div>
          <div className="border-t border-gray-100 mx-3" />
          <div className="p-3 space-y-2">
            <p className="text-xs font-semibold text-gray-400 uppercase tracking-wide">Custom Range</p>
            <div className="grid grid-cols-2 gap-2">
              {([['From', customFrom, setCustomFrom], ['To', customTo, setCustomTo]] as const).map(([lbl, val, set]) => (
                <div key={lbl}>
                  <label className="text-xs text-gray-500 mb-0.5 block">{lbl}</label>
                  <input type="date" value={val} onChange={e => { set(e.target.value); setPreset('') }}
                    className="w-full px-2 py-1.5 text-xs border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-violet-400" />
                </div>
              ))}
            </div>
            <button onClick={applyCustom} disabled={!customFrom && !customTo}
              className="w-full py-1.5 text-sm font-medium bg-gradient-to-r from-violet-600 to-blue-600 text-white rounded-lg disabled:opacity-40 hover:from-violet-700 hover:to-blue-700">
              Apply Range
            </button>
          </div>
        </div>
      )}
    </div>
  )
}

// ─── Add / Edit Modal ─────────────────────────────────────────────────────────

type FormData = {
  date:        string
  siloType:    string
  cementKg:    string
  crushSandKg: string
  dustKg:      string
  metal10mmKg: string
  metal20mmKg: string
  notes:       string
}

function EntryModal({
  initial,
  onSave,
  onClose,
}: {
  initial?: ConstructionEntry
  onSave: (entry: Omit<ConstructionEntry, 'id' | 'createdAt' | 'updatedAt'>) => void
  onClose: () => void
}) {
  const [form, setForm] = useState<FormData>({
    date:        initial?.date        ?? today(),
    siloType:    initial?.siloType    ?? '',
    cementKg:    initial?.cementKg    != null && initial.cementKg > 0 ? String(initial.cementKg) : '',
    crushSandKg: initial?.crushSandKg != null && initial.crushSandKg > 0 ? String(initial.crushSandKg) : '',
    dustKg:      initial?.dustKg      != null && initial.dustKg > 0 ? String(initial.dustKg) : '',
    metal10mmKg: initial?.metal10mmKg != null && initial.metal10mmKg > 0 ? String(initial.metal10mmKg) : '',
    metal20mmKg: initial?.metal20mmKg != null && initial.metal20mmKg > 0 ? String(initial.metal20mmKg) : '',
    notes:       initial?.notes       ?? '',
  })
  const [saving, setSaving] = useState(false)
  const [errors, setErrors] = useState<Record<string, string>>({})

  useEffect(() => {
    const h = (e: KeyboardEvent) => { if (e.key === 'Escape') onClose() }
    document.addEventListener('keydown', h)
    return () => document.removeEventListener('keydown', h)
  }, [onClose])

  const set = (k: keyof FormData) => (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>) => {
    setForm(f => ({ ...f, [k]: e.target.value }))
    setErrors(prev => { const n = { ...prev }; delete n[k]; return n })
  }

  const parseNum = (v: string) => v === '' ? 0 : parseFloat(v) || 0

  const hasMaterial = parseNum(form.cementKg) + parseNum(form.crushSandKg) + parseNum(form.dustKg) + parseNum(form.metal10mmKg) + parseNum(form.metal20mmKg) > 0

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault()
    const errs: Record<string, string> = {}
    if (!form.date) errs.date = 'Please select a date'
    if (!hasMaterial) errs.material = 'Enter at least one material quantity'
    if (parseNum(form.cementKg) > 0 && !form.siloType) errs.siloType = 'Select a silo for cement'
    if (Object.keys(errs).length) { setErrors(errs); return }
    setSaving(true)
    onSave({
      date:        form.date,
      siloType:    form.siloType,
      cementKg:    parseNum(form.cementKg),
      crushSandKg: parseNum(form.crushSandKg),
      dustKg:      parseNum(form.dustKg),
      metal10mmKg: parseNum(form.metal10mmKg),
      metal20mmKg: parseNum(form.metal20mmKg),
      notes:       form.notes.trim(),
    })
    setSaving(false)
  }

  const numField = (label: string, key: keyof FormData, placeholder = 'e.g. 500') => (
    <div>
      <label className="block text-xs font-semibold text-gray-600 mb-1.5">{label}</label>
      <div className="relative">
        <input type="number" min="0" step="0.01" placeholder={placeholder} value={form[key]}
          onChange={set(key)}
          className="w-full px-3 py-2.5 text-sm border border-gray-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-400 transition-colors pr-10" />
        <span className="absolute right-3 top-1/2 -translate-y-1/2 text-xs text-gray-400">kg</span>
      </div>
    </div>
  )

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/40 backdrop-blur-sm" onClick={onClose}>
      <div className="bg-white rounded-2xl shadow-2xl w-full max-w-md max-h-[90vh] overflow-y-auto" onClick={e => e.stopPropagation()}>
        <div className="flex items-center justify-between px-6 py-4 border-b border-gray-100 sticky top-0 bg-white rounded-t-2xl">
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg bg-violet-50 flex items-center justify-center">
              <Building2 size={16} className="text-violet-600" />
            </div>
            <h2 className="text-base font-semibold text-gray-900">{initial ? 'Edit Entry' : 'Add Entry'}</h2>
          </div>
          <button onClick={onClose} className="w-7 h-7 rounded-lg flex items-center justify-center text-gray-400 hover:bg-gray-100 hover:text-gray-700 transition-colors">
            <X size={16} />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="p-6 space-y-4">
          {/* Date */}
          <div>
            <label className="block text-xs font-semibold text-gray-600 mb-1.5">Date <span className="text-red-500">*</span></label>
            <input type="date" value={form.date} onChange={set('date')} max={today()}
              className={`w-full px-3 py-2.5 text-sm border rounded-xl focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-400 transition-colors ${errors.date ? 'border-red-400' : 'border-gray-200'}`} />
            {errors.date && <p className="flex items-center gap-1 mt-1.5 text-xs text-red-500"><AlertTriangle size={11} /> {errors.date}</p>}
          </div>

          {/* Cement + Silo */}
          <div className="space-y-2">
            <label className="block text-xs font-semibold text-gray-600">Cement (kg)</label>
            <div className="grid grid-cols-2 gap-2">
              <div className="relative">
                <input type="number" min="0" step="0.01" placeholder="e.g. 500" value={form.cementKg}
                  onChange={set('cementKg')}
                  className="w-full px-3 py-2.5 text-sm border border-gray-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-400 transition-colors pr-10" />
                <span className="absolute right-3 top-1/2 -translate-y-1/2 text-xs text-gray-400">kg</span>
              </div>
              <select value={form.siloType} onChange={set('siloType')}
                className={`w-full px-3 py-2.5 text-sm border rounded-xl focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-400 transition-colors bg-white ${errors.siloType ? 'border-red-400' : 'border-gray-200'}`}>
                <option value="">Select Silo</option>
                <option value="CORE">Silo Core</option>
                <option value="COATING">Silo Coating</option>
              </select>
            </div>
            {errors.siloType && <p className="flex items-center gap-1 text-xs text-red-500"><AlertTriangle size={11} /> {errors.siloType}</p>}
          </div>

          {numField('Crush Sand (kg)', 'crushSandKg')}
          {numField('Dust (kg)', 'dustKg')}
          {numField('10MM Metal (kg)', 'metal10mmKg')}
          {numField('20MM Metal (kg)', 'metal20mmKg')}

          {errors.material && <p className="flex items-center gap-1 text-xs text-red-500"><AlertTriangle size={11} /> {errors.material}</p>}

          {/* Notes */}
          <div>
            <label className="block text-xs font-semibold text-gray-600 mb-1.5">Notes</label>
            <textarea rows={3} placeholder="Optional notes…" value={form.notes} onChange={set('notes')}
              className="w-full px-3 py-2.5 text-sm border border-gray-200 rounded-xl focus:outline-none focus:ring-2 focus:ring-violet-500/30 focus:border-violet-400 transition-colors resize-none" />
          </div>

          <div className="flex gap-2.5 pt-1">
            <button type="button" onClick={onClose}
              className="flex-1 px-4 py-2.5 text-sm font-medium text-gray-600 bg-gray-100 rounded-xl hover:bg-gray-200 transition-colors">
              Cancel
            </button>
            <button type="submit" disabled={saving}
              className="flex-1 flex items-center justify-center gap-2 px-4 py-2.5 text-sm font-semibold text-white bg-gradient-to-r from-violet-600 to-blue-600 rounded-xl hover:from-violet-700 hover:to-blue-700 transition-all disabled:opacity-60">
              {saving ? <Loader2 size={14} className="animate-spin" /> : null}
              {initial ? 'Save Changes' : 'Add Entry'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}

// ─── Delete Confirm Modal ─────────────────────────────────────────────────────

function DeleteModal({ entry, onConfirm, onClose }: { entry: ConstructionEntry; onConfirm: () => void; onClose: () => void }) {
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/40 backdrop-blur-sm">
      <div className="bg-white rounded-2xl shadow-2xl w-full max-w-sm p-6 space-y-4">
        <div className="flex items-center gap-3">
          <div className="w-10 h-10 rounded-xl bg-red-50 flex items-center justify-center shrink-0">
            <AlertTriangle size={20} className="text-red-500" />
          </div>
          <div>
            <h3 className="text-sm font-semibold text-gray-900">Delete Entry</h3>
            <p className="text-xs text-gray-500 mt-0.5">This action cannot be undone. Inventory will be restored.</p>
          </div>
        </div>
        <p className="text-sm text-gray-600">
          Delete entry for <span className="font-semibold">{fmtDate(entry.date)}</span>?
        </p>
        <div className="flex gap-2.5">
          <button onClick={onClose} className="flex-1 px-4 py-2.5 text-sm font-medium text-gray-600 bg-gray-100 rounded-xl hover:bg-gray-200 transition-colors">Cancel</button>
          <button onClick={onConfirm} className="flex-1 px-4 py-2.5 text-sm font-semibold text-white bg-red-500 rounded-xl hover:bg-red-600 transition-colors">Delete</button>
        </div>
      </div>
    </div>
  )
}

// ─── Main Page ────────────────────────────────────────────────────────────────

export default function ConstructionPage() {
  const navigate = useNavigate()
  const [entries, setEntries]   = useState<ConstructionEntry[]>([])
  const [loading, setLoading]   = useState(true)
  const [showAdd, setShowAdd]   = useState(false)
  const [editing, setEditing]   = useState<ConstructionEntry | null>(null)
  const [deleting, setDeleting] = useState<ConstructionEntry | null>(null)
  const [fromDate, setFromDate] = useState(() => { const d = new Date(); d.setDate(d.getDate()-29); return isoDate(d) })
  const [toDate, setToDate]     = useState(() => isoDate(new Date()))

  useEffect(() => {
    setLoading(true)
    constructionApi.list(fromDate || undefined, toDate || undefined)
      .then(setEntries)
      .catch(() => toast.error('Failed to load entries'))
      .finally(() => setLoading(false))
  }, [fromDate, toDate])

  const filtered = useMemo(() => entries, [entries])

  const totals = useMemo(() => filtered.reduce((acc, e) => ({
    cement:    acc.cement    + e.cementKg,
    crushSand: acc.crushSand + e.crushSandKg,
    dust:      acc.dust      + e.dustKg,
    metal10mm: acc.metal10mm + e.metal10mmKg,
    metal20mm: acc.metal20mm + e.metal20mmKg,
  }), { cement: 0, crushSand: 0, dust: 0, metal10mm: 0, metal20mm: 0 }), [filtered])

  const handleAdd = async (data: Omit<ConstructionEntry, 'id' | 'createdAt' | 'updatedAt'>) => {
    try {
      const created = await constructionApi.create(data)
      setEntries(prev => [created, ...prev])
      setShowAdd(false)
      toast.success('Entry added')
    } catch {
      toast.error('Failed to add entry')
    }
  }

  const handleEdit = async (data: Omit<ConstructionEntry, 'id' | 'createdAt' | 'updatedAt'>) => {
    try {
      const updated = await constructionApi.update(editing!.id, data)
      setEntries(prev => prev.map(e => e.id === editing!.id ? updated : e))
      setEditing(null)
      toast.success('Entry updated')
    } catch {
      toast.error('Failed to update entry')
    }
  }

  const handleDelete = async () => {
    try {
      await constructionApi.delete(deleting!.id)
      setEntries(prev => prev.filter(e => e.id !== deleting!.id))
      setDeleting(null)
      toast.success('Entry deleted')
    } catch {
      toast.error('Failed to delete entry')
    }
  }

  return (
    <div className="min-h-screen bg-gray-50/60 p-6 space-y-5">

      {/* Hero Banner */}
      <div className="relative overflow-visible">
        <div className="rounded-2xl bg-gradient-to-br from-violet-700 via-violet-600 to-blue-600 px-6 py-5 overflow-hidden shadow-[0_8px_40px_rgba(109,40,217,0.35)]">
          <div className="absolute inset-0 opacity-10 pointer-events-none" style={{ backgroundImage: 'radial-gradient(circle, white 1px, transparent 1px)', backgroundSize: '20px 20px' }} />
          <div className="absolute -top-8 -right-8 w-40 h-40 bg-white/10 rounded-full blur-2xl pointer-events-none" />

          <div className="relative flex items-start justify-between gap-4">
            <div className="flex items-start gap-3">
              <button onClick={() => navigate('/business')} className="mt-0.5 w-8 h-8 rounded-xl flex items-center justify-center text-white/70 hover:bg-white/10 transition-colors" title="Back">
                <ArrowLeft size={18} />
              </button>
              <div>
                <div className="flex items-center gap-2 mb-1">
                  <Building2 size={26} className="text-blue-200" />
                  <h1 className="text-xl font-bold text-white">Construction</h1>
                </div>
                <div className="flex items-center gap-2 flex-wrap">
                  <p className="text-sm text-white/60">Material consumed for civil &amp; construction work</p>
                  <div className="w-px h-4 bg-white/20" />
                  <DateRangePicker fromDate={fromDate} toDate={toDate} onChange={(f, t) => { setFromDate(f); setToDate(t) }} />
                </div>
              </div>
            </div>
            <button onClick={() => setShowAdd(true)}
              className="shrink-0 flex items-center gap-2 px-4 py-2.5 text-sm font-semibold text-violet-700 bg-white rounded-xl hover:bg-white/90 shadow-sm hover:shadow-md transition-all">
              <Plus size={16} /> Add Entry
            </button>
          </div>
        </div>
      </div>

      {/* Table card */}
      <div className="bg-white rounded-2xl shadow-sm overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full">
            <thead>
              <tr className="bg-gradient-to-r from-violet-600 to-blue-500">
                <th className="px-4 py-4 text-left text-xs font-bold text-white uppercase tracking-wider">Date</th>
                <th className="px-4 py-4 text-left text-xs font-bold text-white uppercase tracking-wider">Silo</th>
                <th className="px-4 py-4 text-right text-xs font-bold text-white uppercase tracking-wider">Cement</th>
                <th className="px-4 py-4 text-right text-xs font-bold text-white uppercase tracking-wider">Crush Sand</th>
                <th className="px-4 py-4 text-right text-xs font-bold text-white uppercase tracking-wider">Dust</th>
                <th className="px-4 py-4 text-right text-xs font-bold text-white uppercase tracking-wider">10MM Metal</th>
                <th className="px-4 py-4 text-right text-xs font-bold text-white uppercase tracking-wider">20MM Metal</th>
                <th className="px-4 py-4 text-left text-xs font-bold text-white uppercase tracking-wider">Notes</th>
                <th className="px-4 py-4 text-center text-xs font-bold text-white uppercase tracking-wider">Action</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-50">
              {loading ? (
                <tr>
                  <td colSpan={9} className="px-6 py-16 text-center">
                    <Loader2 size={28} className="text-violet-400 animate-spin mx-auto mb-3" />
                    <p className="text-sm text-gray-400">Loading entries…</p>
                  </td>
                </tr>
              ) : filtered.length === 0 ? (
                <tr>
                  <td colSpan={9} className="px-6 py-16 text-center">
                    <Building2 size={32} className="text-gray-200 mx-auto mb-3" />
                    <p className="text-sm font-medium text-gray-400">No entries yet</p>
                    <p className="text-xs text-gray-300 mt-1">Click "Add Entry" to record construction material usage</p>
                  </td>
                </tr>
              ) : (
                filtered.map(entry => (
                  <tr key={entry.id} className="hover:bg-violet-50/30 transition-colors">
                    <td className="px-4 py-3.5">
                      <span className="text-sm font-medium text-gray-800">{fmtDate(entry.date)}</span>
                    </td>
                    <td className="px-4 py-3.5">
                      {entry.siloType
                        ? <span className={`inline-flex px-2 py-0.5 rounded-full text-xs font-semibold ${entry.siloType === 'CORE' ? 'bg-blue-50 text-blue-700' : 'bg-purple-50 text-purple-700'}`}>
                            {entry.siloType === 'CORE' ? 'Core' : 'Coating'}
                          </span>
                        : <span className="text-gray-300 text-sm italic">—</span>}
                    </td>
                    <td className="px-4 py-3.5 text-right">
                      <span className="text-sm tabular-nums text-gray-700">{fmtKg(entry.cementKg)}</span>
                    </td>
                    <td className="px-4 py-3.5 text-right">
                      <span className="text-sm tabular-nums text-gray-700">{fmtKg(entry.crushSandKg)}</span>
                    </td>
                    <td className="px-4 py-3.5 text-right">
                      <span className="text-sm tabular-nums text-gray-700">{fmtKg(entry.dustKg)}</span>
                    </td>
                    <td className="px-4 py-3.5 text-right">
                      <span className="text-sm tabular-nums text-gray-700">{fmtKg(entry.metal10mmKg)}</span>
                    </td>
                    <td className="px-4 py-3.5 text-right">
                      <span className="text-sm tabular-nums text-gray-700">{fmtKg(entry.metal20mmKg)}</span>
                    </td>
                    <td className="px-4 py-3.5 max-w-[180px]">
                      <span className="text-sm text-gray-500 truncate block">{entry.notes || <span className="text-gray-300 italic">—</span>}</span>
                    </td>
                    <td className="px-4 py-3.5">
                      <div className="flex items-center justify-center gap-1.5">
                        <button onClick={() => setEditing(entry)}
                          className="w-8 h-8 rounded-lg flex items-center justify-center text-gray-400 hover:bg-violet-50 hover:text-violet-600 transition-colors" title="Edit">
                          <Pencil size={14} />
                        </button>
                        <button onClick={() => setDeleting(entry)}
                          className="w-8 h-8 rounded-lg flex items-center justify-center text-gray-400 hover:bg-red-50 hover:text-red-500 transition-colors" title="Delete">
                          <Trash2 size={14} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>

            {filtered.length > 0 && (
              <tfoot>
                <tr className="border-t-2 border-gray-100">
                  <td colSpan={2} className="px-4 py-3.5 text-xs font-extrabold text-violet-600 uppercase tracking-widest">Total</td>
                  <td className="px-4 py-3.5 text-right tabular-nums">
                    <span className="text-sm font-extrabold text-violet-700">{totals.cement > 0 ? `${totals.cement.toLocaleString('en-IN')} kg` : '—'}</span>
                  </td>
                  <td className="px-4 py-3.5 text-right tabular-nums">
                    <span className="text-sm font-extrabold text-violet-700">{totals.crushSand > 0 ? `${totals.crushSand.toLocaleString('en-IN')} kg` : '—'}</span>
                  </td>
                  <td className="px-4 py-3.5 text-right tabular-nums">
                    <span className="text-sm font-extrabold text-violet-700">{totals.dust > 0 ? `${totals.dust.toLocaleString('en-IN')} kg` : '—'}</span>
                  </td>
                  <td className="px-4 py-3.5 text-right tabular-nums">
                    <span className="text-sm font-extrabold text-violet-700">{totals.metal10mm > 0 ? `${totals.metal10mm.toLocaleString('en-IN')} kg` : '—'}</span>
                  </td>
                  <td className="px-4 py-3.5 text-right tabular-nums">
                    <span className="text-sm font-extrabold text-violet-700">{totals.metal20mm > 0 ? `${totals.metal20mm.toLocaleString('en-IN')} kg` : '—'}</span>
                  </td>
                  <td colSpan={2} />
                </tr>
              </tfoot>
            )}
          </table>
        </div>
      </div>

      {/* Modals */}
      {showAdd  && <EntryModal onSave={handleAdd}  onClose={() => setShowAdd(false)} />}
      {editing  && <EntryModal initial={editing}   onSave={handleEdit} onClose={() => setEditing(null)} />}
      {deleting && <DeleteModal entry={deleting}   onConfirm={handleDelete} onClose={() => setDeleting(null)} />}
    </div>
  )
}
