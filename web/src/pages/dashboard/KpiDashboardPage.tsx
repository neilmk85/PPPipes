import { useState, useRef, useEffect } from 'react'
import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import {
  ResponsiveContainer, BarChart, Bar, XAxis, YAxis, CartesianGrid, Tooltip, Legend, AreaChart, Area,
} from 'recharts'
import {
  ArrowLeft, Factory, Truck, IndianRupee, Wallet, ClipboardList, ShieldAlert, Package, TrendingUp,
  TrendingDown, Minus, Loader2, AlertTriangle, Boxes, Receipt, Calendar, ChevronDown, Check,
} from 'lucide-react'
import { kpiApi } from '@/services/api'

// ─── helpers ────────────────────────────────────────────────────────────────
const dmy = (v?: string | null) => (v && /^\d{4}-\d{2}-\d{2}/.test(v) ? `${v.slice(8, 10)}-${v.slice(5, 7)}-${v.slice(0, 4)}` : (v ?? ''))
const parseDmy = (v: string) => { const m = v.trim().match(/^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$/); if (!m) return ''; const d = new Date(+m[3], +m[2] - 1, +m[1]); return d.getFullYear() === +m[3] && d.getMonth() === +m[2] - 1 && d.getDate() === +m[1] ? `${m[3]}-${m[2].padStart(2, '0')}-${m[1].padStart(2, '0')}` : '' }
const MON = ['Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec']
const longDate = (v?: string | null) => (v && /^\d{4}-\d{2}-\d{2}/.test(v) ? `${v.slice(8, 10)} ${MON[+v.slice(5, 7) - 1]} ${v.slice(0, 4)}` : (v ?? ''))
const iso = (d: Date) => {
  const z = new Date(d.getTime() - d.getTimezoneOffset() * 60000)
  return z.toISOString().split('T')[0]
}
const num = (n: number | undefined | null) => Number(n ?? 0).toLocaleString('en-IN', { maximumFractionDigits: 0 })
function money(n: number | undefined | null) {
  const v = Number(n ?? 0), a = Math.abs(v)
  if (a >= 1e7) return `₹${(v / 1e7).toFixed(2)} Cr`
  if (a >= 1e5) return `₹${(v / 1e5).toFixed(2)} L`
  return `₹${v.toLocaleString('en-IN', { maximumFractionDigits: 0 })}`
}
const pct = (a: number, b: number) => (b > 0 ? (a / b) * 100 : 0)


// ─── period dropdown ────────────────────────────────────────────────────────
type PresetKey = 'today' | 'yesterday' | 'this_week' | 'last_week' | 'this_month' | 'last_month' | 'this_quarter' | 'this_year'
const PRESETS: { key: PresetKey; label: string }[] = [
  { key: 'today', label: 'Today' },
  { key: 'yesterday', label: 'Yesterday' },
  { key: 'this_week', label: 'This Week' },
  { key: 'last_week', label: 'Last Week' },
  { key: 'this_month', label: 'This Month' },
  { key: 'last_month', label: 'Last Month' },
  { key: 'this_quarter', label: 'This Quarter' },
  { key: 'this_year', label: 'This Year' },
]
function resolvePreset(key: PresetKey): { from: string; to: string } {
  const t = new Date()
  const day = (d: Date) => iso(d)
  const weekStart = (d: Date) => { const r = new Date(d); const w = r.getDay() || 7; r.setDate(r.getDate() - w + 1); return r }
  switch (key) {
    case 'today': return { from: day(t), to: day(t) }
    case 'yesterday': { const y = new Date(t); y.setDate(y.getDate() - 1); return { from: day(y), to: day(y) } }
    case 'this_week': return { from: day(weekStart(t)), to: day(t) }
    case 'last_week': { const e = weekStart(t); e.setDate(e.getDate() - 1); const b = new Date(e); b.setDate(b.getDate() - 6); return { from: day(b), to: day(e) } }
    case 'this_month': return { from: day(new Date(t.getFullYear(), t.getMonth(), 1)), to: day(t) }
    case 'last_month': return { from: day(new Date(t.getFullYear(), t.getMonth() - 1, 1)), to: day(new Date(t.getFullYear(), t.getMonth(), 0)) }
    case 'this_quarter': return { from: day(new Date(t.getFullYear(), Math.floor(t.getMonth() / 3) * 3, 1)), to: day(t) }
    case 'this_year': return { from: day(new Date(t.getFullYear(), 0, 1)), to: day(t) }
  }
}

function PeriodDropdown({ from, to, preset, onPreset, onCustom }: {
  from: string; to: string; preset: PresetKey | 'custom'
  onPreset: (k: PresetKey) => void; onCustom: (f: string, t: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [cf, setCf] = useState(dmy(from))
  const [ct, setCt] = useState(dmy(to))
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    const h = (e: MouseEvent) => { if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false) }
    document.addEventListener('mousedown', h)
    return () => document.removeEventListener('mousedown', h)
  }, [])
  useEffect(() => { setCf(dmy(from)); setCt(dmy(to)) }, [from, to])
  const label = preset === 'custom' ? 'Custom range' : PRESETS.find(p => p.key === preset)?.label
  return (
    <div className="relative" ref={ref}>
      <button onClick={() => setOpen(v => !v)}
        className="inline-flex items-center gap-2 px-4 py-2.5 text-sm font-semibold rounded-xl border border-gray-300 bg-white text-gray-800 shadow-sm hover:border-blue-500 hover:text-blue-700 transition-colors">
        <Calendar size={16} />
        <span>{label}</span>
        <span className="text-xs font-normal text-gray-500 tabular-nums hidden sm:inline">{dmy(from)} to {dmy(to)}</span>
        <ChevronDown size={15} className={`transition-transform ${open ? 'rotate-180' : ''}`} />
      </button>
      {open && (
        <div className="absolute right-0 mt-2 w-72 bg-white rounded-2xl shadow-xl border border-gray-100 z-50">
          <div className="p-2">
            {PRESETS.map(p => (
              <button key={p.key} onClick={() => { onPreset(p.key); setOpen(false) }}
                className={`w-full flex items-center justify-between text-left px-3 py-2 text-sm rounded-lg transition-colors ${preset === p.key ? 'bg-blue-50 text-blue-700 font-semibold' : 'text-gray-700 hover:bg-gray-50'}`}>
                {p.label}{preset === p.key && <Check size={15} />}
              </button>
            ))}
          </div>
          <div className="border-t border-gray-100 mx-3" />
          <div className="p-3 space-y-2">
            <p className="text-xs font-semibold text-gray-400 uppercase tracking-wide">Custom date range</p>
            <div className="grid grid-cols-2 gap-2">
              <div><label className="text-xs text-gray-500 block mb-0.5">From</label>
                <input type="text" inputMode="numeric" placeholder="dd-mm-yyyy" value={cf} onChange={e => setCf(e.target.value)} className="w-full px-2 py-1.5 text-xs border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-400" /></div>
              <div><label className="text-xs text-gray-500 block mb-0.5">To</label>
                <input type="text" inputMode="numeric" placeholder="dd-mm-yyyy" value={ct} onChange={e => setCt(e.target.value)} className="w-full px-2 py-1.5 text-xs border border-gray-200 rounded-lg focus:outline-none focus:ring-2 focus:ring-blue-400" /></div>
            </div>
            <button disabled={!parseDmy(cf) || !parseDmy(ct) || parseDmy(cf) > parseDmy(ct)} onClick={() => { onCustom(parseDmy(cf), parseDmy(ct)); setOpen(false) }}
              className="w-full py-2 text-sm font-semibold bg-blue-600 text-white rounded-lg disabled:opacity-40 hover:bg-blue-700">
              Apply custom range
            </button>
          </div>
        </div>
      )}
    </div>
  )
}

const STAGES: { key: string; label: string }[] = [
  { key: 'FABRICATION', label: 'Fabrication' },
  { key: 'FABRICATION_TESTING', label: 'Fab. Testing' },
  { key: 'MOULDING', label: 'Moulding' },
  { key: 'SPINNING', label: 'Spinning' },
  { key: 'DEMOULDING', label: 'Demoulding' },
  { key: 'CURING_1', label: 'Curing 1' },
  { key: 'WINDING', label: 'Winding' },
  { key: 'WINDING_2', label: 'Winding 2' },
  { key: 'COATING', label: 'Coating' },
  { key: 'COATING_2', label: 'Coating 2' },
  { key: 'CURING_2', label: 'Curing 2' },
  { key: 'FINAL_TESTING', label: 'Final Testing' },
]

function Delta({ cur, prev, invert = false }: { cur: number; prev: number; invert?: boolean }) {
  if (!prev && !cur) return <span className="text-xs text-gray-400 flex items-center gap-1"><Minus size={12} /> no data</span>
  if (!prev) return <span className="text-xs text-gray-400">no earlier period data</span>
  const d = ((cur - prev) / prev) * 100
  const good = invert ? d <= 0 : d >= 0
  const Icon = d >= 0 ? TrendingUp : TrendingDown
  return (
    <span className={`text-xs font-semibold flex items-center gap-1 ${good ? 'text-emerald-600' : 'text-red-600'}`}>
      <Icon size={13} /> {d >= 0 ? '+' : ''}{d.toFixed(0)}% <span className="font-normal text-gray-400">vs previous period</span>
    </span>
  )
}

function Tile({ icon, label, value, sub, accent, children }: {
  icon: React.ReactNode; label: string; value: string; sub?: string; accent: string; children?: React.ReactNode
}) {
  return (
    <div className="bg-white rounded-2xl border border-gray-100 shadow-sm p-5 flex flex-col gap-2">
      <div className="flex items-center gap-2.5">
        <div className="w-9 h-9 rounded-xl flex items-center justify-center text-white" style={{ background: accent }}>{icon}</div>
        <p className="text-xs font-semibold text-gray-500 uppercase tracking-wide">{label}</p>
      </div>
      <p className="text-3xl font-extrabold text-gray-900 tabular-nums leading-none">{value}</p>
      {sub && <p className="text-xs text-gray-500">{sub}</p>}
      {children}
    </div>
  )
}

function Section({ title, hint, children }: { title: string; hint?: string; children: React.ReactNode }) {
  return (
    <section className="mt-8">
      <div className="mb-3">
        <h2 className="text-base font-bold text-gray-900">{title}</h2>
        {hint && <p className="text-xs text-gray-500">{hint}</p>}
      </div>
      {children}
    </section>
  )
}

function Card({ title, children, className = '' }: { title?: string; children: React.ReactNode; className?: string }) {
  return (
    <div className={`bg-white rounded-2xl border border-gray-100 shadow-sm p-5 ${className}`}>
      {title && <p className="text-sm font-semibold text-gray-800 mb-3">{title}</p>}
      {children}
    </div>
  )
}

function Bar100({ value, color }: { value: number; color: string }) {
  return (
    <div className="h-2 rounded-full bg-gray-100 overflow-hidden">
      <div className="h-full rounded-full" style={{ width: `${Math.min(100, Math.max(0, value))}%`, background: color }} />
    </div>
  )
}

// ─── page ───────────────────────────────────────────────────────────────────
export default function KpiDashboardPage() {
  const navigate = useNavigate()
  const [preset, setPreset] = useState<PresetKey | 'custom'>('this_month')
  const [{ from, to }, setRange] = useState(() => resolvePreset('this_month'))

  const { data, isLoading, isError, isFetching } = useQuery({
    queryKey: ['kpi-dashboard', from, to],
    queryFn: () => kpiApi.dashboard(from, to).then(r => r.data.data),
    refetchInterval: 5 * 60 * 1000,
  })

  const p = data?.production, dsp = data?.dispatch, s = data?.sales, c = data?.costs, m = data?.materials

  const stageMap: Record<string, any> = {}
  ;(p?.stages ?? []).forEach((x: any) => { stageMap[x.stage] = x })
  const stageData = STAGES.filter(st => stageMap[st.key]).map(st => ({ name: st.label, Completed: stageMap[st.key].completed }))
  const ft = stageMap['FINAL_TESTING']?.completed ?? 0
  const totalProcessed = (p?.stages ?? []).reduce((t: number, x: any) => t + x.processed, 0)
  const totalRejected = (p?.stages ?? []).reduce((t: number, x: any) => t + x.rejected, 0)
  const rejectPct = pct(totalRejected, totalProcessed)
  const fulfil = pct(p?.openProduced ?? 0, p?.openPlanned ?? 0)
  const series = (p?.series ?? []).map((d: any) => ({ ...d, label: dmy(d.date).slice(0, 5) }))
  const periodDays = data?.days ?? 1

  return (
    <div className="p-6 w-full">
      {/* header */}
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <button onClick={() => navigate('/dashboard')} className="p-2 rounded-lg text-gray-400 hover:text-gray-700 hover:bg-gray-100" title="Back to dashboard">
            <ArrowLeft size={18} />
          </button>
          <div>
            <h1 className="text-2xl font-extrabold text-gray-900 tracking-tight">KPI Dashboard</h1>
            <p className="text-sm text-gray-500">P&amp;P Pipe Products: production, dispatch, sales, cash and material at a glance</p>
          </div>
        </div>
        <div className="flex items-center gap-3">
          {isFetching && <Loader2 size={16} className="animate-spin text-gray-400" />}
          <PeriodDropdown from={from} to={to} preset={preset}
            onPreset={k => { setPreset(k); setRange(resolvePreset(k)) }}
            onCustom={(f, t) => { setPreset('custom'); setRange({ from: f, to: t }) }} />
        </div>
      </div>
      {data && (
        <div className="mt-3 flex flex-wrap items-stretch gap-3">
          <div className="rounded-xl border border-blue-200 bg-blue-50 px-4 py-2.5">
            <div className="text-[11px] font-bold uppercase tracking-wider text-blue-600">Showing</div>
            <div className="text-base font-bold text-blue-950" style={{ fontFamily: 'Georgia, "Times New Roman", serif' }}>
              {longDate(data.from)} <span className="font-normal text-blue-400 mx-1">to</span> {longDate(data.to)}
            </div>
            <div className="text-xs text-blue-700">{periodDays} day{periodDays > 1 ? 's' : ''}</div>
          </div>
          <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-2.5">
            <div className="text-[11px] font-bold uppercase tracking-wider text-amber-700">Compared with</div>
            <div className="text-base font-bold text-amber-950" style={{ fontFamily: 'Georgia, "Times New Roman", serif' }}>
              {longDate(data.prevFrom)} <span className="font-normal text-amber-400 mx-1">to</span> {longDate(data.prevTo)}
            </div>
            <div className="text-xs text-amber-700">the {periodDays} days just before</div>
          </div>
        </div>
      )}

      {isLoading && <div className="flex justify-center py-24"><Loader2 className="animate-spin text-gray-400" /></div>}
      {isError && <div className="mt-8 p-4 rounded-xl bg-red-50 text-red-700 text-sm flex items-center gap-2"><AlertTriangle size={16} /> Could not load KPI data. You may not have access to reports.</div>}

      {data && (
        <>
          {/* headline tiles */}
          <Section title="Headline KPIs" hint="Pipes produced means pipes that passed Final Testing.">
            <div className="grid grid-cols-1 sm:grid-cols-2 xl:grid-cols-4 gap-4">
              <Tile icon={<Factory size={18} />} label="Pipes produced" value={num(ft)} accent="#1d4ed8"
                sub={`${(ft / periodDays).toFixed(1)} pipes per day`}>
                <Delta cur={ft} prev={p.prevFinalTesting} />
              </Tile>
              <Tile icon={<Truck size={18} />} label="Pipes dispatched" value={num(dsp.pipes)} accent="#0f766e"
                sub={`${num(dsp.loadings)} loadings, ${num(dsp.vehicles)} vehicles`}>
                <Delta cur={dsp.pipes} prev={dsp.prevPipes} />
              </Tile>
              <Tile icon={<IndianRupee size={18} />} label="Invoiced" value={money(s.invoiced)} accent="#7c3aed"
                sub={`${num(s.invoices)} invoices`}>
                <Delta cur={s.invoiced} prev={s.prevInvoiced} />
              </Tile>
              <Tile icon={<Wallet size={18} />} label="Collected" value={money(s.collected)} accent="#059669"
                sub={s.invoiced > 0 ? `${pct(s.collected, s.invoiced).toFixed(0)}% of invoiced in this period` : 'payments received in this period'} />
              <Tile icon={<Receipt size={18} />} label="Receivable" value={money(s.receivable)} accent="#ea580c"
                sub={`${money(s.overdue)} overdue (${num(s.overdueInvoices)} invoices)`} />
              <Tile icon={<ClipboardList size={18} />} label="Open order fulfilment" value={`${fulfil.toFixed(0)}%`} accent="#0369a1"
                sub={`${num(p.openProduced)} of ${num(p.openPlanned)} pipes on ${num(p.openOrders)} open orders`}>
                <Bar100 value={fulfil} color="#0369a1" />
              </Tile>
              <Tile icon={<ShieldAlert size={18} />} label="Rejection rate" value={`${rejectPct.toFixed(1)}%`} accent={rejectPct > 2 ? '#dc2626' : '#16a34a'}
                sub={`${num(totalRejected)} rejected of ${num(totalProcessed)} processed`} />
              <Tile icon={<Boxes size={18} />} label="Finished pipes in stock" value={num(p.finishedPipes)} accent="#334155"
                sub={`${num(p.wipPipes)} more pipes in production stages`} />
            </div>
          </Section>

          {/* production */}
          <Section title="Production" hint="Pipes completed at each stage, and the daily trend.">
            <div className="grid grid-cols-1 xl:grid-cols-2 gap-4">
              <Card title="Output by stage">
                {stageData.length === 0 ? <p className="text-sm text-gray-400 py-10 text-center">No production entries in this period.</p> : (
                  <div style={{ height: 300 }}>
                    <ResponsiveContainer>
                      <BarChart data={stageData} margin={{ left: -10, right: 8 }}>
                        <CartesianGrid strokeDasharray="3 3" vertical={false} />
                        <XAxis dataKey="name" tick={{ fontSize: 11 }} interval={0} angle={-30} textAnchor="end" height={60} />
                        <YAxis tick={{ fontSize: 11 }} allowDecimals={false} />
                        <Tooltip />
                        <Bar dataKey="Completed" fill="#1d4ed8" radius={[4, 4, 0, 0]} />
                      </BarChart>
                    </ResponsiveContainer>
                  </div>
                )}
              </Card>
              <Card title="Daily trend: fabrication, final testing and loading">
                <div style={{ height: 300 }}>
                  <ResponsiveContainer>
                    <AreaChart data={series} margin={{ left: -10, right: 8 }}>
                      <CartesianGrid strokeDasharray="3 3" vertical={false} />
                      <XAxis dataKey="label" tick={{ fontSize: 11 }} minTickGap={16} />
                      <YAxis tick={{ fontSize: 11 }} allowDecimals={false} />
                      <Tooltip />
                      <Legend />
                      <Area type="monotone" dataKey="fabrication" name="Fabricated" stroke="#f59e0b" fill="#f59e0b" fillOpacity={0.15} />
                      <Area type="monotone" dataKey="finalTesting" name="Final tested" stroke="#1d4ed8" fill="#1d4ed8" fillOpacity={0.2} />
                      <Area type="monotone" dataKey="loaded" name="Loaded" stroke="#0f766e" fill="#0f766e" fillOpacity={0.15} />
                    </AreaChart>
                  </ResponsiveContainer>
                </div>
              </Card>
            </div>
          </Section>

          {/* orders */}
          <Section title="Open production orders" hint="Progress is pipes passed at Final Testing against the planned quantity. Ordered by planned end date.">
            <Card>
              {p.orders.length === 0 ? <p className="text-sm text-gray-400 py-6 text-center">No open production orders.</p> : (
                <div className="overflow-x-auto">
                  <table className="w-full text-sm">
                    <thead>
                      <tr className="text-left text-xs text-gray-500 border-b">
                        <th className="py-2 pr-4 font-semibold">Order</th>
                        <th className="py-2 pr-4 font-semibold">Dia (mm)</th>
                        <th className="py-2 pr-4 font-semibold">Status</th>
                        <th className="py-2 pr-4 font-semibold text-right">Planned</th>
                        <th className="py-2 pr-4 font-semibold text-right">Produced</th>
                        <th className="py-2 pr-4 font-semibold w-56">Progress</th>
                        <th className="py-2 font-semibold">Planned end</th>
                      </tr>
                    </thead>
                    <tbody>
                      {p.orders.map((o: any) => {
                        const pc = pct(o.produced, o.planned)
                        const late = o.endDate && o.endDate < iso(new Date()) && pc < 100
                        return (
                          <tr key={o.poNumber} className="border-b last:border-0">
                            <td className="py-2.5 pr-4 font-mono text-xs">{o.poNumber}</td>
                            <td className="py-2.5 pr-4">{o.diameterMm}</td>
                            <td className="py-2.5 pr-4"><span className={`px-2 py-0.5 rounded-full text-xs font-medium ${o.status === 'IN_PROGRESS' ? 'bg-blue-50 text-blue-700' : 'bg-gray-100 text-gray-600'}`}>{o.status === 'IN_PROGRESS' ? 'In progress' : 'Planned'}</span></td>
                            <td className="py-2.5 pr-4 text-right tabular-nums">{num(o.planned)}</td>
                            <td className="py-2.5 pr-4 text-right tabular-nums">{num(o.produced)}</td>
                            <td className="py-2.5 pr-4">
                              <div className="flex items-center gap-2"><div className="flex-1"><Bar100 value={pc} color={pc >= 100 ? '#16a34a' : '#1d4ed8'} /></div><span className="text-xs tabular-nums w-10 text-right">{pc.toFixed(0)}%</span></div>
                            </td>
                            <td className={`py-2.5 text-xs ${late ? 'text-red-600 font-semibold' : 'text-gray-500'}`}>{o.endDate ? dmy(o.endDate) : 'not set'}{late ? ' (late)' : ''}</td>
                          </tr>
                        )
                      })}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>
          </Section>

          {/* dispatch + sales */}
          <div className="grid grid-cols-1 xl:grid-cols-2 gap-x-4">
            <Section title="Dispatch" hint="From loading records.">
              <Card>
                <div className="grid grid-cols-3 gap-4 text-center mb-4">
                  <div><p className="text-2xl font-extrabold tabular-nums">{num(dsp.loadings)}</p><p className="text-xs text-gray-500">loadings</p></div>
                  <div><p className="text-2xl font-extrabold tabular-nums">{num(dsp.pipes)}</p><p className="text-xs text-gray-500">pipes loaded</p></div>
                  <div><p className="text-2xl font-extrabold tabular-nums">{pct(dsp.invoiced, dsp.loadings).toFixed(0)}%</p><p className="text-xs text-gray-500">loadings invoiced</p></div>
                </div>
                <p className="text-xs font-semibold text-gray-500 uppercase tracking-wide mb-2">Top customers by pipes loaded</p>
                {dsp.topCustomers.length === 0 ? <p className="text-sm text-gray-400">No loadings in this period.</p> : (
                  <div style={{ height: Math.max(120, dsp.topCustomers.length * 40) }}>
                    <ResponsiveContainer>
                      <BarChart data={dsp.topCustomers} layout="vertical" margin={{ left: 10, right: 16 }}>
                        <XAxis type="number" tick={{ fontSize: 11 }} allowDecimals={false} />
                        <YAxis type="category" dataKey="name" width={150} tick={{ fontSize: 11 }} />
                        <Tooltip />
                        <Bar dataKey="qty" name="Pipes" fill="#0f766e" radius={[0, 4, 4, 0]} />
                      </BarChart>
                    </ResponsiveContainer>
                  </div>
                )}
              </Card>
            </Section>

            <Section title="Sales and cash" hint="Orders, invoices and money position.">
              <Card>
                <div className="grid grid-cols-2 gap-4">
                  {[
                    ['New sales orders', `${num(s.newOrders)}`, `worth ${money(s.newOrderValue)}`],
                    ['Open order book', money(s.openOrderValue), `${num(s.openOrders)} orders not yet delivered`],
                    ['Receivable', money(s.receivable), `${money(s.overdue)} overdue`],
                    ['Payable to suppliers', money(c.payable), `${money(c.payableOverdue)} overdue`],
                    ['Purchases billed', money(c.purchased), `${num(c.purchaseBills)} bills`],
                    ['Expenses', money(c.expenses), 'recorded in this period'],
                  ].map(([l, v, sub]) => (
                    <div key={l} className="rounded-xl bg-gray-50 p-3">
                      <p className="text-xs text-gray-500">{l}</p>
                      <p className="text-lg font-bold text-gray-900 tabular-nums">{v}</p>
                      <p className="text-xs text-gray-400">{sub}</p>
                    </div>
                  ))}
                </div>
                <div className="mt-4">
                  <div className="flex justify-between text-xs text-gray-500 mb-1"><span>Receivable vs payable</span><span>net {money(s.receivable - c.payable)}</span></div>
                  <div className="h-3 rounded-full overflow-hidden flex bg-gray-100">
                    <div style={{ width: `${pct(s.receivable, s.receivable + c.payable)}%`, background: '#ea580c' }} title="Receivable" />
                    <div style={{ width: `${pct(c.payable, s.receivable + c.payable)}%`, background: '#64748b' }} title="Payable" />
                  </div>
                  <div className="flex justify-between text-[11px] text-gray-500 mt-1"><span>Receivable {money(s.receivable)}</span><span>Payable {money(c.payable)}</span></div>
                </div>
              </Card>
            </Section>
          </div>

          {/* materials */}
          <Section title="Raw material" hint="Cement is shown in tonnes. Low-stock items are raw materials at or below their reorder level.">
            <div className="grid grid-cols-1 xl:grid-cols-3 gap-4">
              <Tile icon={<Package size={18} />} label="Silo cement: core" value={`${(m.siloCoreKg / 1000).toFixed(1)} t`} accent="#475569" sub="available for spinning" />
              <Tile icon={<Package size={18} />} label="Silo cement: coating" value={`${(m.siloCoatingKg / 1000).toFixed(1)} t`} accent="#475569"
                sub={`${(m.cementUsedKg / 1000).toFixed(1)} t of silo cement used in this period`} />
              <Tile icon={<AlertTriangle size={18} />} label="Low-stock materials" value={num(m.lowCount)} accent={m.lowCount > 0 ? '#dc2626' : '#16a34a'}
                sub={`${num(m.cementBags)} cement bags on hand`} />
            </div>
            {m.low.length > 0 && (
              <Card className="mt-4" title="Most below reorder level">
                <div className="grid grid-cols-1 md:grid-cols-2 gap-x-8">
                  {m.low.map((x: any) => (
                    <div key={x.name} className="flex justify-between py-1.5 border-b border-gray-50 text-sm">
                      <span className="text-gray-700 truncate pr-3">{x.name}</span>
                      <span className="tabular-nums text-red-600 font-medium whitespace-nowrap">{Number(x.onHand).toFixed(0)} / {x.reorder}</span>
                    </div>
                  ))}
                </div>
              </Card>
            )}
          </Section>
        </>
      )}
    </div>
  )
}
