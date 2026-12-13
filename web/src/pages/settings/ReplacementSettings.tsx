import { useState } from 'react'
import { Plus, Pencil, Trash2, Play, Square, Copy, Check, X, UserCheck, UserX, RefreshCw } from 'lucide-react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import toast from 'react-hot-toast'
import { userReplacementApi, staffApi } from '@/services/api'

interface TempCredentials {
  tempEmail: string
  tempPassword: string
  leaveUserName: string
  replacementUserName: string
}

export default function ReplacementSettings() {
  const qc = useQueryClient()

  const [showForm, setShowForm] = useState(false)
  const [editing, setEditing] = useState<any>(null)
  const [leaveUserId, setLeaveUserId] = useState('')
  const [replacementUserId, setReplacementUserId] = useState('')
  const [activatedCreds, setActivatedCreds] = useState<TempCredentials | null>(null)
  const [copiedField, setCopiedField] = useState<'email' | 'pass' | null>(null)

  const { data: listData, isLoading } = useQuery({
    queryKey: ['user-replacements'],
    queryFn: () => userReplacementApi.getAll(),
  })

  const { data: usersData } = useQuery({
    queryKey: ['staff-all'],
    queryFn: () => staffApi.getAll({ size: 500 }),
  })

  const replacements: any[] = listData?.data?.data ?? []
  const users: any[] = (usersData?.data?.data as any)?.content ?? usersData?.data?.data ?? []

  const createMutation = useMutation({
    mutationFn: (d: any) => userReplacementApi.create(d),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['user-replacements'] }); resetForm(); toast.success('Replacement pairing created') },
    onError: (e: any) => toast.error(e?.response?.data?.message ?? 'Failed to create'),
  })

  const updateMutation = useMutation({
    mutationFn: ({ id, d }: any) => userReplacementApi.update(id, d),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['user-replacements'] }); resetForm(); toast.success('Replacement pairing updated') },
    onError: (e: any) => toast.error(e?.response?.data?.message ?? 'Failed to update'),
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => userReplacementApi.delete(id),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['user-replacements'] }); setActivatedCreds(null); toast.success('Pairing deleted') },
    onError: (e: any) => toast.error(e?.response?.data?.message ?? 'Failed to delete'),
  })

  const activateMutation = useMutation({
    mutationFn: (id: number) => userReplacementApi.activate(id),
    onSuccess: (res, id) => {
      qc.invalidateQueries({ queryKey: ['user-replacements'] })
      const d = res.data?.data
      setActivatedCreds({
        tempEmail: d.tempEmail,
        tempPassword: d.tempPassword,
        leaveUserName: d.leaveUserName,
        replacementUserName: d.replacementUserName,
      })
      toast.success('Replacement activated')
    },
    onError: (e: any) => toast.error(e?.response?.data?.message ?? 'Failed to activate'),
  })

  const deactivateMutation = useMutation({
    mutationFn: (id: number) => userReplacementApi.deactivate(id),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ['user-replacements'] }); setActivatedCreds(null); toast.success('Replacement deactivated — temp credentials are now invalid') },
    onError: (e: any) => toast.error(e?.response?.data?.message ?? 'Failed to deactivate'),
  })

  function resetForm() { setShowForm(false); setEditing(null); setLeaveUserId(''); setReplacementUserId('') }

  function openEdit(r: any) {
    setEditing(r)
    setLeaveUserId(String(r.leaveUserId))
    setReplacementUserId(String(r.replacementUserId))
    setShowForm(true)
  }

  function handleSubmit() {
    if (!leaveUserId || !replacementUserId) return toast.error('Please select both users')
    const d = { leaveUserId: Number(leaveUserId), replacementUserId: Number(replacementUserId) }
    if (editing) updateMutation.mutate({ id: editing.id, d })
    else createMutation.mutate(d)
  }

  async function copyToClipboard(text: string, field: 'email' | 'pass') {
    await navigator.clipboard.writeText(text)
    setCopiedField(field)
    setTimeout(() => setCopiedField(null), 2000)
  }

  const busy = createMutation.isPending || updateMutation.isPending

  return (
    <div className="space-y-6">

      {/* Header */}
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-base font-semibold text-gray-800">User Replacements</h2>
          <p className="text-xs text-gray-500 mt-0.5">
            Pair a user with their stand-in. When the user goes on leave, activate the pairing —
            the system generates temporary login credentials for the replacement.
          </p>
        </div>
        {!showForm && (
          <button onClick={() => setShowForm(true)}
            className="flex items-center gap-1.5 px-3.5 py-2 bg-violet-600 text-white text-xs font-semibold rounded-lg hover:bg-violet-700 transition-colors">
            <Plus size={13} /> Add Pairing
          </button>
        )}
      </div>

      {/* Add / Edit form */}
      {showForm && (
        <div className="bg-violet-50 border border-violet-200 rounded-xl p-4 space-y-3">
          <p className="text-xs font-semibold text-violet-700">{editing ? 'Edit Pairing' : 'New Pairing'}</p>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">User on Leave</label>
              <select value={leaveUserId} onChange={e => setLeaveUserId(e.target.value)}
                className="w-full border border-gray-300 rounded-lg text-xs px-3 py-2 focus:outline-none focus:ring-2 focus:ring-violet-400 bg-white">
                <option value="">Select user…</option>
                {users.map((u: any) => (
                  <option key={u.id} value={u.id}>{u.name} ({u.email})</option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs font-medium text-gray-600 mb-1">Replacement (stand-in)</label>
              <select value={replacementUserId} onChange={e => setReplacementUserId(e.target.value)}
                className="w-full border border-gray-300 rounded-lg text-xs px-3 py-2 focus:outline-none focus:ring-2 focus:ring-violet-400 bg-white">
                <option value="">Select user…</option>
                {users.filter((u: any) => String(u.id) !== leaveUserId).map((u: any) => (
                  <option key={u.id} value={u.id}>{u.name} ({u.email})</option>
                ))}
              </select>
            </div>
          </div>
          <div className="flex gap-2 pt-1">
            <button onClick={handleSubmit} disabled={busy}
              className="flex items-center gap-1.5 px-4 py-1.5 bg-violet-600 text-white text-xs font-semibold rounded-lg hover:bg-violet-700 disabled:opacity-60 transition-colors">
              {busy ? <RefreshCw size={12} className="animate-spin" /> : <Check size={12} />}
              {editing ? 'Save Changes' : 'Create Pairing'}
            </button>
            <button onClick={resetForm}
              className="flex items-center gap-1.5 px-3.5 py-1.5 border border-gray-300 text-gray-600 text-xs font-semibold rounded-lg hover:bg-gray-50 transition-colors">
              <X size={12} /> Cancel
            </button>
          </div>
        </div>
      )}

      {/* Temp credentials modal */}
      {activatedCreds && (
        <div className="bg-amber-50 border border-amber-300 rounded-xl p-4 space-y-3">
          <div className="flex items-start justify-between">
            <div>
              <p className="text-sm font-semibold text-amber-800">Replacement Activated</p>
              <p className="text-xs text-amber-700 mt-0.5">
                Share these credentials with <span className="font-semibold">{activatedCreds.replacementUserName}</span> so they
                can log in on behalf of <span className="font-semibold">{activatedCreds.leaveUserName}</span>.
                These credentials will stop working as soon as you deactivate the replacement.
              </p>
            </div>
            <button onClick={() => setActivatedCreds(null)} className="text-amber-400 hover:text-amber-700">
              <X size={14} />
            </button>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div className="bg-white border border-amber-200 rounded-lg p-3">
              <p className="text-[10px] font-semibold text-gray-500 uppercase tracking-wide mb-1">Temp Email / Username</p>
              <div className="flex items-center justify-between gap-2">
                <code className="text-xs text-gray-800 break-all">{activatedCreds.tempEmail}</code>
                <button onClick={() => copyToClipboard(activatedCreds.tempEmail, 'email')}
                  className="flex-shrink-0 text-gray-400 hover:text-violet-600 transition-colors">
                  {copiedField === 'email' ? <Check size={13} className="text-green-500" /> : <Copy size={13} />}
                </button>
              </div>
            </div>
            <div className="bg-white border border-amber-200 rounded-lg p-3">
              <p className="text-[10px] font-semibold text-gray-500 uppercase tracking-wide mb-1">Temp Password</p>
              <div className="flex items-center justify-between gap-2">
                <code className="text-xs font-mono text-gray-800">{activatedCreds.tempPassword}</code>
                <button onClick={() => copyToClipboard(activatedCreds.tempPassword, 'pass')}
                  className="flex-shrink-0 text-gray-400 hover:text-violet-600 transition-colors">
                  {copiedField === 'pass' ? <Check size={13} className="text-green-500" /> : <Copy size={13} />}
                </button>
              </div>
            </div>
          </div>
          <p className="text-[10px] text-amber-600">
            Note: This is the only time the password is shown. Once you close this panel, it cannot be retrieved — only regenerated by deactivating and activating again.
          </p>
        </div>
      )}

      {/* List */}
      {isLoading ? (
        <div className="flex justify-center py-10">
          <RefreshCw size={18} className="animate-spin text-gray-400" />
        </div>
      ) : replacements.length === 0 ? (
        <div className="text-center py-12 text-gray-400">
          <UserCheck size={32} className="mx-auto mb-2 opacity-40" />
          <p className="text-sm">No replacement pairings yet</p>
          <p className="text-xs mt-1">Add a pairing above to get started</p>
        </div>
      ) : (
        <div className="space-y-2">
          {replacements.map((r: any) => (
            <div key={r.id}
              className={`flex items-center gap-4 px-4 py-3 rounded-xl border transition-all ${
                r.isActive
                  ? 'bg-green-50 border-green-200'
                  : 'bg-white border-gray-200'
              }`}>

              {/* Status dot */}
              <div className={`w-2 h-2 rounded-full flex-shrink-0 ${r.isActive ? 'bg-green-500' : 'bg-gray-300'}`} />

              {/* Names */}
              <div className="flex-1 min-w-0">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="text-xs font-semibold text-gray-800">{r.leaveUserName}</span>
                  <span className="text-[10px] text-gray-400 bg-gray-100 px-2 py-0.5 rounded-full">on leave</span>
                  <span className="text-xs text-gray-400">→</span>
                  <span className="text-xs font-semibold text-violet-700">{r.replacementUserName}</span>
                  <span className="text-[10px] text-violet-500 bg-violet-50 px-2 py-0.5 rounded-full">replacement</span>
                  {r.isActive && (
                    <span className="text-[10px] font-semibold text-green-700 bg-green-100 px-2 py-0.5 rounded-full">
                      ACTIVE
                    </span>
                  )}
                </div>
                {r.isActive && r.activatedAt && (
                  <p className="text-[10px] text-gray-400 mt-0.5">
                    Active since {new Date(r.activatedAt).toLocaleString('en-IN', { dateStyle: 'medium', timeStyle: 'short' })}
                  </p>
                )}
              </div>

              {/* Actions */}
              <div className="flex items-center gap-1.5 flex-shrink-0">
                {!r.isActive && (
                  <>
                    <button
                      onClick={() => openEdit(r)}
                      className="p-1.5 text-gray-400 hover:text-violet-600 hover:bg-violet-50 rounded-lg transition-colors"
                      title="Edit pairing">
                      <Pencil size={13} />
                    </button>
                    <button
                      onClick={() => { if (confirm(`Delete pairing: ${r.leaveUserName} → ${r.replacementUserName}?`)) deleteMutation.mutate(r.id) }}
                      className="p-1.5 text-gray-400 hover:text-red-500 hover:bg-red-50 rounded-lg transition-colors"
                      title="Delete pairing">
                      <Trash2 size={13} />
                    </button>
                  </>
                )}

                {r.isActive ? (
                  <button
                    onClick={() => { if (confirm(`Deactivate replacement for ${r.leaveUserName}? Temp credentials will stop working immediately.`)) deactivateMutation.mutate(r.id) }}
                    disabled={deactivateMutation.isPending}
                    className="flex items-center gap-1 px-3 py-1.5 bg-red-500 text-white text-xs font-semibold rounded-lg hover:bg-red-600 disabled:opacity-60 transition-colors">
                    <Square size={11} /> Deactivate
                  </button>
                ) : (
                  <button
                    onClick={() => activateMutation.mutate(r.id)}
                    disabled={activateMutation.isPending}
                    className="flex items-center gap-1 px-3 py-1.5 bg-green-600 text-white text-xs font-semibold rounded-lg hover:bg-green-700 disabled:opacity-60 transition-colors">
                    <Play size={11} /> Activate
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
