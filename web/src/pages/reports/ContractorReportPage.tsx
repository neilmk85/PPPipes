import { useMemo, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { format, startOfMonth, endOfMonth } from 'date-fns'
import { Download, HardHat } from 'lucide-react'
import { productionReportApi } from '@/services/api'
import { DateRangePicker } from '@/components/DateRangePicker'

interface Row {
  date: string; contractor: 'FABRICATION' | 'SPINNING' | 'COATING'
  contractorName: string; pipeConfig: string; diameterMm: number; bedType: string
  pipes: number; kgPerPipe: number | string; rate: number | string; amount: number | string
}

const LABEL: Record<string, string> = { FABRICATION: 'Fabrication', SPINNING: 'Spinning', COATING: 'Coating' }
type Tab = 'ALL' | 'FABRICATION' | 'SPINNING' | 'COATING'

const dmy = (iso: string) => { const [y, m, d] = iso.split('-'); return `${d}/${m}/${y}` }
const n2 = (v: number | string) => Number(v || 0).toLocaleString('en-IN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const bedLabel = (b: string) => b === 'LARGE_BED' ? 'Large bed' : b === 'SMALL_BED' ? 'Small bed' : b

function basis(r: Row) {
  if (r.contractor === 'FABRICATION') return `${n2(r.kgPerPipe)} kg/pipe × ₹${n2(r.rate)}/kg`
  if (r.contractor === 'SPINNING')    return `${bedLabel(r.bedType)} · ₹${n2(r.rate)}/pipe`
  return `₹${n2(r.rate)}/pipe`
}

function exportCsv(rows: Row[], from: string, to: string, tab: Tab, who: string) {
  const head = ['Date', 'Process', 'Contractor', 'Pipe', 'Pipes', 'Basis', 'Amount (Rs)']
  const body = rows.map(r => [dmy(r.date), LABEL[r.contractor], r.contractorName || '-', r.pipeConfig, r.pipes, basis(r), Number(r.amount).toFixed(2)])
  const total = rows.reduce((s, r) => s + Number(r.amount), 0)
  body.push(['', '', '', 'TOTAL', rows.reduce((s, r) => s + r.pipes, 0), '', total.toFixed(2)] as any)
  const csv = [head, ...body].map(r => r.map(c => `"${String(c).replace(/"/g, '""')}"`).join(',')).join('\n')
  const url = URL.createObjectURL(new Blob(['﻿' + csv], { type: 'text/csv' }))
  const a = document.createElement('a'); a.href = url
  a.download = `Contractor_Report_${tab === 'ALL' ? 'All' : LABEL[tab]}${who ? '_' + who.replace(/\s+/g, '') : ''}_${from}_to_${to}.csv`; a.click()
  URL.revokeObjectURL(url)
}

export default function ContractorReportPage() {
  const [from, setFrom] = useState(format(startOfMonth(new Date()), 'yyyy-MM-dd'))
  const [to, setTo]     = useState(format(endOfMonth(new Date()), 'yyyy-MM-dd'))
  const [tab, setTab]   = useState<Tab>('ALL')
  const [who, setWho]   = useState('')

  const { data: all = [], isFetching, isError } = useQuery<Row[]>({
    queryKey: ['contractor-datewise', from, to],
    queryFn: async () => (await productionReportApi.contractorDatewise({ fromDate: from, toDate: to })).data.data ?? [],
    staleTime: 0,
  })

  const byProcess = useMemo(() => tab === 'ALL' ? all : all.filter(r => r.contractor === tab), [all, tab])
  const names = useMemo(() => Array.from(new Set(byProcess.map(r => r.contractorName).filter(Boolean))).sort(), [byProcess])
  const rows = useMemo(() => who ? byProcess.filter(r => r.contractorName === who) : byProcess, [byProcess, who])
  const sum = (list: Row[]) => ({ pipes: list.reduce((s, r) => s + r.pipes, 0), amount: list.reduce((s, r) => s + Number(r.amount), 0) })
  const grand = sum(rows)

  return (
    <div className="min-h-screen bg-gray-50/60 p-6 space-y-5">
      <div className="bg-gradient-to-br from-blue-700 via-blue-600 to-cyan-600 rounded-2xl shadow-lg px-6 py-5">
        <div className="flex items-center justify-between gap-4 flex-wrap">
          <div>
          <div className="flex items-center gap-4">
            <div className="w-12 h-12 rounded-2xl bg-white/15 border border-white/20 flex items-center justify-center shrink-0">
              <HardHat size={24} className="text-white" />
            </div>
            <div>
              <h1 className="text-xl font-bold text-white">Contractor Reports</h1>
              <p className="text-sm text-white/70 mt-0.5">Production contractors, date wise: Fabrication, Spinning, Coating</p>
            </div>
          </div>
            <div className="flex gap-3 flex-wrap items-center mt-4">
              <DateRangePicker fromDate={from} toDate={to} onChange={(f, t) => { setFrom(f); setTo(t) }} />
              <select value={tab} onChange={e => { setTab(e.target.value as Tab); setWho('') }} aria-label="Process"
                className="rounded-xl border border-white/30 bg-white px-3 py-1.5 text-xs font-semibold text-gray-800">
                <option value="ALL">All processes</option>
                {(['FABRICATION', 'SPINNING', 'COATING'] as const).map(c => <option key={c} value={c}>{LABEL[c]}</option>)}
              </select>
              <select value={who} onChange={e => setWho(e.target.value)} aria-label="Contractor"
                className="rounded-xl border border-white/30 bg-white px-3 py-1.5 text-xs font-semibold text-gray-800 min-w-[170px]">
                <option value="">All contractors</option>
                {names.map(n => <option key={n} value={n}>{n}</option>)}
              </select>
            </div>
          </div>
          <div className="flex items-center gap-2.5 flex-wrap">
        <div className="flex flex-wrap gap-2 justify-end">
          {(['FABRICATION', 'SPINNING', 'COATING'] as const).map(c => {
            const s = sum(all.filter(r => r.contractor === c))
            return (
              <button key={c} onClick={() => { setTab(c); setWho('') }}
                className={`text-left rounded-xl border px-3 py-1.5 min-w-[112px] backdrop-blur-md transition-colors ${tab === c ? 'bg-white/30 border-white/60 shadow-inner' : 'bg-white/10 border-white/25 hover:bg-white/20'}`}>
                <p className="text-[10px] font-semibold text-white/70 uppercase tracking-wide">{LABEL[c]}</p>
                <p className="text-base font-bold text-white leading-tight mt-0.5">₹{n2(s.amount)}</p>
                <p className="text-[11px] text-white/60">{s.pipes.toLocaleString('en-IN')} pipes</p>
              </button>
            )
          })}
          <button onClick={() => { setTab('ALL'); setWho('') }}
            className={`text-left rounded-xl border px-3 py-1.5 min-w-[112px] backdrop-blur-md transition-colors ${tab === 'ALL' ? 'bg-white/30 border-white/60 shadow-inner' : 'bg-white/10 border-white/25 hover:bg-white/20'}`}>
            <p className="text-[10px] font-semibold text-white/70 uppercase tracking-wide">All contractors</p>
            <p className="text-base font-bold text-white leading-tight mt-0.5">₹{n2(sum(all).amount)}</p>
            <p className="text-[11px] text-white/60">{sum(all).pipes.toLocaleString('en-IN')} pipes</p>
          </button>
        </div>
          <button onClick={() => exportCsv(rows, from, to, tab, who)} disabled={rows.length === 0}
            className="flex items-center gap-1.5 bg-white/15 hover:bg-white/25 border border-white/20 text-white px-3.5 py-1.5 rounded-xl text-xs font-semibold disabled:opacity-50">
            <Download size={12} /> Export CSV
          </button>
          </div>
        </div>
      </div>

      <div className="bg-white rounded-2xl border border-gray-200 overflow-x-auto">
        <table className="w-full text-sm">
          <thead className="bg-gray-200 text-[10px] font-bold uppercase tracking-wide text-black">
            <tr>
              <th className="px-3 py-2.5 text-center">Date</th>
              <th className="px-3 py-2.5 text-center">Process</th>
              <th className="px-3 py-2.5 text-center">Contractor</th>
              <th className="px-3 py-2.5 text-center">Pipe</th>
              <th className="px-3 py-2.5 text-center">Pipes</th>
              <th className="px-3 py-2.5 text-center">Basis</th>
              <th className="px-3 py-2.5 text-center">Amount</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={i} className="border-t border-gray-100 hover:bg-gray-50/60">
                <td className="px-3 py-2 text-center whitespace-nowrap">{dmy(r.date)}</td>
                <td className="px-3 py-2 text-center">{LABEL[r.contractor]}</td>
                <td className="px-3 py-2 text-center whitespace-nowrap">{r.contractorName || '-'}</td>
                <td className="px-3 py-2 text-center whitespace-nowrap">{r.pipeConfig}</td>
                <td className="px-3 py-2 text-center tabular-nums">{r.pipes}</td>
                <td className="px-3 py-2 text-center text-gray-500 whitespace-nowrap">{basis(r)}</td>
                <td className="px-3 py-2 text-center tabular-nums font-medium">₹{n2(r.amount)}</td>
              </tr>
            ))}
            {rows.length === 0 && (
              <tr><td colSpan={7} className="px-3 py-10 text-center text-gray-400">
                {isFetching ? 'Loading…' : isError ? 'Could not load the report.' : 'No contractor work in this period.'}
              </td></tr>
            )}
          </tbody>
          {rows.length > 0 && (
            <tfoot className="bg-gray-50 font-semibold border-t border-gray-200">
              <tr>
                <td className="px-3 py-2.5 text-center" colSpan={4}>Total</td>
                <td className="px-3 py-2.5 text-center tabular-nums">{grand.pipes}</td>
                <td />
                <td className="px-3 py-2.5 text-center tabular-nums">₹{n2(grand.amount)}</td>
              </tr>
            </tfoot>
          )}
        </table>
      </div>
      <p className="text-xs text-gray-400">Amounts use the current contractor rates. Coating includes Coating 2 if used.</p>
    </div>
  )
}
