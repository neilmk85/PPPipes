import { useState, useRef, useEffect, useMemo } from 'react'
import { useQuery } from '@tanstack/react-query'
import { format } from 'date-fns'
import { Activity, TrendingUp, TrendingDown, List, Calendar, ChevronDown, X } from 'lucide-react'
import api from '../../services/api'

interface InventoryMovement {
  id: number
  createdAt: string
  productName: string
  delta: number
  unit: string
  balanceBefore: number | null
  balanceAfter: number | null
  reason: string
  refType: string
  refId: number
}

const PRODUCTS = [
  'CEMENT',
  'Silo CEMENT (CORE)',
  'Silo CEMENT (COATING)',
  'CRUSHED SAND',
  'DUST',
  '10MM METAL',
  '20MM METAL',
  '4MM WINDING WIRE',
  'MS FLAT 6 MM',
  'MS FLAT 8 MM',
  'MS FLAT 10 MM',
  'MS FLAT 12 MM',
  'CHEMICAL',
  'Cement Bags',
  'Diesel',
]

// Older records were saved without stock balances.
function fmtBalance(v: number | null, unit: string) {
  return v == null ? '—' : `${v.toLocaleString('en-IN', { maximumFractionDigits: 2 })} ${unit}`
}

function isoDate(d: Date) { return d.toISOString().split('T')[0] }
function nAgo(n: number)  { const d = new Date(); d.setDate(d.getDate() - n); return isoDate(d) }
function nAhead(n: number){ const d = new Date(); d.setDate(d.getDate() + n); return isoDate(d) }
function startOfWeek(d = new Date()) {
  const r = new Date(d); r.setDate(d.getDate() - d.getDay()); return isoDate(r)
}
function endOfWeek(d = new Date()) {
  const r = new Date(d); r.setDate(d.getDate() + (6 - d.getDay())); return isoDate(r)
}
function startOfMonth(d = new Date()) {
  const r = new Date(d); r.setDate(1); return isoDate(r)
}
function endOfMonth(d = new Date()) {
  const r = new Date(d.getFullYear(), d.getMonth() + 1, 0); return isoDate(r)
}
function prevWeekStart() {
  const d = new Date(); d.setDate(d.getDate() - d.getDay() - 7); return isoDate(d)
}
function prevWeekEnd() {
  const d = new Date(); d.setDate(d.getDate() - d.getDay() - 1); return isoDate(d)
}
function prevMonthStart() {
  const d = new Date(); d.setDate(1); d.setMonth(d.getMonth() - 1); return isoDate(d)
}
function prevMonthEnd() {
  const d = new Date(); d.setDate(0); return isoDate(d)
}

const PRESETS = [
  { label: 'Today',       from: () => isoDate(new Date()),  to: () => isoDate(new Date()) },
  { label: 'Yesterday',   from: () => nAgo(1),              to: () => nAgo(1) },
  { label: 'Tomorrow',    from: () => nAhead(1),            to: () => nAhead(1) },
  { label: 'This Week',   from: () => startOfWeek(),        to: () => endOfWeek() },
  { label: 'Last Week',   from: () => prevWeekStart(),      to: () => prevWeekEnd() },
  { label: 'This Month',  from: () => startOfMonth(),       to: () => endOfMonth() },
  { label: 'Last Month',  from: () => prevMonthStart(),     to: () => prevMonthEnd() },
  { label: 'Last 7d',     from: () => nAgo(6),              to: () => isoDate(new Date()) },
  { label: 'Last 30d',    from: () => nAgo(29),             to: () => isoDate(new Date()) },
  { label: 'All Time',    from: () => '',                   to: () => '' },
]

function DatePresetDropdown({ fromDate, toDate, onChange }: {
  fromDate: string; toDate: string; onChange: (f: string, t: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [tmpFrom, setTmpFrom] = useState(fromDate)
  const [tmpTo,   setTmpTo]   = useState(toDate)
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const h = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false) }
    document.addEventListener('mousedown', h)
    return () => document.removeEventListener('mousedown', h)
  }, [])

  const activePreset = PRESETS.find(p => fromDate === p.from() && toDate === p.to())
  const label = activePreset
    ? activePreset.label
    : (fromDate || toDate)
      ? `${fromDate || '…'} → ${toDate || '…'}`
      : 'All Time'

  function apply()  { onChange(tmpFrom, tmpTo); setOpen(false) }
  function clear()  { setTmpFrom(''); setTmpTo(''); onChange('', ''); setOpen(false) }

  return (
    <div className="relative" ref={ref}>
      <button
        onClick={() => { setTmpFrom(fromDate); setTmpTo(toDate); setOpen(o => !o) }}
        className="flex items-center gap-2 px-3.5 py-2 bg-white/15 border border-white/25 text-white text-xs font-semibold rounded-xl backdrop-blur-sm hover:bg-white/25 transition-all whitespace-nowrap"
      >
        <Calendar size={13} />
        {label}
        <ChevronDown size={12} className={`transition-transform ${open ? 'rotate-180' : ''}`} />
      </button>

      {open && (
        <div className="absolute right-0 top-full mt-2 z-50 w-72 bg-white rounded-2xl shadow-2xl border border-gray-100 overflow-hidden">
          <div className="p-3 grid grid-cols-3 gap-1.5 border-b border-gray-100">
            {PRESETS.map(p => (
              <button
                key={p.label}
                onClick={() => { onChange(p.from(), p.to()); setOpen(false) }}
                className={`px-2 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                  activePreset?.label === p.label
                    ? 'bg-violet-600 text-white'
                    : 'bg-gray-50 text-gray-600 hover:bg-violet-50 hover:text-violet-700'
                }`}
              >
                {p.label}
              </button>
            ))}
          </div>
          <div className="p-3 space-y-2">
            <p className="text-[10px] font-semibold text-gray-400 uppercase tracking-wider">Custom Range</p>
            <div className="flex items-center gap-2">
              <input type="date" value={tmpFrom} onChange={e => setTmpFrom(e.target.value)}
                className="flex-1 text-xs border border-gray-200 rounded-lg px-2.5 py-1.5 focus:outline-none focus:ring-2 focus:ring-violet-300" />
              <span className="text-gray-400 text-xs">—</span>
              <input type="date" value={tmpTo} onChange={e => setTmpTo(e.target.value)}
                className="flex-1 text-xs border border-gray-200 rounded-lg px-2.5 py-1.5 focus:outline-none focus:ring-2 focus:ring-violet-300" />
            </div>
            <div className="flex gap-2">
              <button onClick={clear}
                className="flex-1 py-1.5 text-xs font-medium text-gray-500 border border-gray-200 rounded-lg hover:bg-gray-50">
                Clear
              </button>
              <button onClick={apply}
                className="flex-1 py-1.5 text-xs font-semibold bg-violet-600 text-white rounded-lg hover:bg-violet-700">
                Apply
              </button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

export default function InventoryMovementsPage() {
  const [product, setProduct] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo]   = useState('')

  const params = new URLSearchParams()
  if (product) params.set('product', product)
  if (from)    params.set('from', from)
  if (to)      params.set('to', to)

  const { data, isLoading, error } = useQuery<{ data: InventoryMovement[] }>({
    queryKey: ['inventory-movements', product, from, to],
    queryFn: () => api.get(`/business/inventory-movements?${params}`).then(r => r.data),
  })

  const rows = data?.data ?? []

  const stats = useMemo(() => {
    const total   = rows.length
    const inflow  = rows.filter(r => r.delta > 0)
    const outflow = rows.filter(r => r.delta < 0)
    return { total, inflow: inflow.length, outflow: outflow.length }
  }, [rows])

  const hasFilters = product || from || to

  return (
    <div>
      {/* ── Hero header ──────────────────────────────────────────────────── */}
      <div className="relative bg-gradient-to-br from-violet-700 via-violet-600 to-blue-600 shadow-[0_8px_40px_rgba(109,40,217,0.30)] overflow-hidden">
        {/* decorative circles */}
        <div className="pointer-events-none absolute -top-10 -right-10 w-56 h-56 rounded-full bg-white/5" />
        <div className="pointer-events-none absolute -bottom-12 -left-8 w-40 h-40 rounded-full bg-white/5" />
        <div className="pointer-events-none absolute top-6 right-32 w-20 h-20 rounded-full bg-white/5" />

        <div className="relative px-6 pt-6 pb-0">
          {/* title row */}
          <div className="flex items-start justify-between gap-3 flex-wrap mb-4">
            <div className="flex items-center gap-3">
              <div className="p-2.5 bg-white/15 rounded-xl backdrop-blur-sm">
                <Activity size={20} className="text-white" />
              </div>
              <div>
                <h1 className="text-white font-bold text-xl leading-tight">Inventory Movement Log</h1>
                <p className="text-white/70 text-xs mt-0.5">Complete audit trail of all inventory changes</p>
              </div>
            </div>

            <div className="flex items-center gap-2 flex-wrap">
              {/* Product filter */}
              <div className="relative">
                <select
                  value={product}
                  onChange={e => setProduct(e.target.value)}
                  className="appearance-none flex items-center gap-2 pl-3 pr-7 py-2 bg-white/15 border border-white/25 text-white text-xs font-semibold rounded-xl backdrop-blur-sm hover:bg-white/25 transition-all cursor-pointer focus:outline-none"
                >
                  <option value="" className="text-gray-800 bg-white">All Products</option>
                  {PRODUCTS.map(p => (
                    <option key={p} value={p} className="text-gray-800 bg-white">{p}</option>
                  ))}
                </select>
                <ChevronDown size={12} className="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2 text-white/70" />
              </div>

              {/* Date preset dropdown */}
              <DatePresetDropdown fromDate={from} toDate={to} onChange={(f, t) => { setFrom(f); setTo(t) }} />

              {/* Clear filters */}
              {hasFilters && (
                <button
                  onClick={() => { setProduct(''); setFrom(''); setTo('') }}
                  className="flex items-center gap-1.5 px-3 py-2 bg-white/15 border border-white/25 text-white text-xs font-semibold rounded-xl hover:bg-white/25 transition-all"
                >
                  <X size={12} /> Clear
                </button>
              )}
            </div>
          </div>

          {/* stat chips strip */}
          <div className="flex gap-0 border-t border-white/15">
            <div className="flex-1 py-3 px-4 flex items-center gap-2.5">
              <List size={15} className="text-white/60 shrink-0" />
              <div>
                <p className="text-white/60 text-[10px] font-medium uppercase tracking-wide">Total Entries</p>
                <p className="text-white font-bold text-lg leading-tight">{isLoading ? '—' : stats.total.toLocaleString()}</p>
              </div>
            </div>
            <div className="w-px bg-white/15" />
            <div className="flex-1 py-3 px-4 flex items-center gap-2.5">
              <TrendingUp size={15} className="text-green-300 shrink-0" />
              <div>
                <p className="text-white/60 text-[10px] font-medium uppercase tracking-wide">Inflows</p>
                <p className="text-green-300 font-bold text-lg leading-tight">{isLoading ? '—' : stats.inflow.toLocaleString()}</p>
              </div>
            </div>
            <div className="w-px bg-white/15" />
            <div className="flex-1 py-3 px-4 flex items-center gap-2.5">
              <TrendingDown size={15} className="text-red-300 shrink-0" />
              <div>
                <p className="text-white/60 text-[10px] font-medium uppercase tracking-wide">Outflows</p>
                <p className="text-red-300 font-bold text-lg leading-tight">{isLoading ? '—' : stats.outflow.toLocaleString()}</p>
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* ── Table ─────────────────────────────────────────────────────────── */}
      <div className="p-4 md:p-6">
        <div className="overflow-x-auto rounded-2xl border border-gray-100 shadow-sm bg-white">
          {isLoading ? (
            <div className="p-10 text-center text-gray-400 text-sm">Loading movements…</div>
          ) : error ? (
            <div className="p-10 text-center text-red-400 text-sm">Failed to load movements. Please try again.</div>
          ) : rows.length === 0 ? (
            <div className="p-10 text-center text-gray-400 text-sm">No movements found for the selected filters.</div>
          ) : (
            <table className="w-full text-sm">
              <thead>
                <tr className="bg-gradient-to-r from-violet-600 to-blue-600 text-white">
                  <th className="text-left px-4 py-3 font-semibold text-xs uppercase tracking-wide rounded-tl-2xl">Date & Time</th>
                  <th className="text-left px-4 py-3 font-semibold text-xs uppercase tracking-wide">Product</th>
                  <th className="text-right px-4 py-3 font-semibold text-xs uppercase tracking-wide">Stock Before</th>
                  <th className="text-right px-4 py-3 font-semibold text-xs uppercase tracking-wide">Change</th>
                  <th className="text-right px-4 py-3 font-semibold text-xs uppercase tracking-wide">Stock After</th>
                  <th className="text-left px-4 py-3 font-semibold text-xs uppercase tracking-wide">Reason</th>
                  <th className="text-left px-4 py-3 font-semibold text-xs uppercase tracking-wide rounded-tr-2xl">Ref</th>
                </tr>
              </thead>
              <tbody>
                {rows.map((row, i) => (
                  <tr
                    key={row.id}
                    className={`border-b border-gray-50 hover:bg-violet-50/40 transition-colors ${i % 2 === 0 ? 'bg-white' : 'bg-gray-50/30'}`}
                  >
                    <td className="px-4 py-3 text-gray-500 whitespace-nowrap text-xs">
                      {format(new Date(row.createdAt), 'dd MMM yyyy, HH:mm')}
                    </td>
                    <td className="px-4 py-3 text-xs">
                      <span className="inline-flex items-center px-2 py-0.5 rounded-full bg-violet-50 text-violet-700 font-medium">
                        {row.productName}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-right text-gray-500 text-xs font-mono whitespace-nowrap">
                      {fmtBalance(row.balanceBefore, row.unit)}
                    </td>
                    <td className="px-4 py-3 text-right whitespace-nowrap">
                      <span className={`inline-flex items-center px-2 py-0.5 rounded-full text-xs font-semibold ${
                        row.delta >= 0 ? 'bg-green-50 text-green-700' : 'bg-red-50 text-red-600'
                      }`}>
                        {row.delta >= 0 ? '+' : ''}{row.delta.toLocaleString('en-IN', { maximumFractionDigits: 4 })} {row.unit}
                      </span>
                    </td>
                    <td className="px-4 py-3 text-right text-gray-900 text-xs font-mono font-semibold whitespace-nowrap">
                      {fmtBalance(row.balanceAfter, row.unit)}
                    </td>
                    <td className="px-4 py-3 text-gray-700 text-xs">{row.reason}</td>
                    <td className="px-4 py-3 text-gray-400 text-xs font-mono whitespace-nowrap">
                      {row.refType} <span className="text-gray-500">#{row.refId}</span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
        <p className="mt-2 text-xs text-gray-400">Showing up to 500 most recent movements</p>
      </div>
    </div>
  )
}
