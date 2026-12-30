// One permission per report. Used by Settings → Permissions → Reports tab,
// the sidebar and the mobile app.

export interface ReportPerm {
  key: string
  label: string
  desc: string
  /** Permission that used to cover this report before it got its own checkbox. */
  legacy?: string
}

/** Saved with a role once its report permissions have been set per report. */
export const REPORTS_MARKER = 'REPORTS_GRANULAR'

export const REPORT_PERMISSIONS: ReportPerm[] = [
  { key: 'VIEW_REPORTS',             label: 'Reports Overview',      desc: 'Reports landing page and sales summary' },
  { key: 'VIEW_DAYBOOK_REPORT',      label: 'Day Book',              desc: 'Daily transaction journal' },
  { key: 'VIEW_LEDGER_REPORT',       label: 'Ledger',                desc: 'Account-wise ledger with drill-down' },
  { key: 'VIEW_DEBTORS_REPORT',      label: 'Debtors',               desc: 'Customer outstanding receivables' },
  { key: 'VIEW_CREDITORS_REPORT',    label: 'Creditors',             desc: 'Vendor outstanding payables' },
  { key: 'VIEW_SALES_REPORT',        label: 'Sales',                 desc: 'Sales reports and sales by customer' },
  { key: 'VIEW_PURCHASE_REPORT',     label: 'Purchases',             desc: 'Purchase reports and purchases by supplier' },
  { key: 'VIEW_PAYMENT_REPORT',      label: 'Payments',              desc: 'Payment collection report' },
  { key: 'VIEW_INVENTORY_REPORT',    label: 'Inventory',             desc: 'Inventory valuation report' },
  { key: 'VIEW_STOCK_STATEMENT',     label: 'Stock Statement',       desc: 'Opening, inward, outward and closing stock', legacy: 'VIEW_INVENTORY_REPORT' },
  { key: 'VIEW_GST_REPORT',          label: 'GST Reports',           desc: 'GSTR-1 and GSTR-3B' },
  { key: 'VIEW_HSN_REPORT',          label: 'HSN Reports',           desc: 'HSN sales and purchase summary', legacy: 'VIEW_GST_REPORT' },
  { key: 'VIEW_TDS_REPORT',          label: 'TDS',                   desc: 'TDS report', legacy: 'VIEW_GST_REPORT' },
  { key: 'VIEW_LABOUR_REPORT',       label: 'Labour Report',         desc: 'Daily labour, overtime and cost', legacy: 'VIEW_REPORTS' },
  { key: 'VIEW_MAINTENANCE_REPORT',  label: 'Maintenance Report',    desc: 'Maintenance costs report', legacy: 'VIEW_REPORTS' },
  { key: 'VIEW_SCRAP_REPORT',        label: 'Scrap Report',          desc: 'Discarded and scrap material report', legacy: 'VIEW_REPORTS' },
  { key: 'VIEW_VEHICLES_REPORT',     label: 'Vehicles Report',       desc: 'Vehicle running and cost report', legacy: 'VIEW_TRANSPORT_REPORT' },
  { key: 'VIEW_TRANSPORT_REPORT',    label: 'Transport',             desc: 'Transport report' },
  { key: 'VIEW_CONTRACTOR_REPORT',   label: 'Contractor Reports',    desc: 'Fabrication, spinning and coating contractor reports, date wise', legacy: 'VIEW_PRODUCTION_REPORTS' },
  { key: 'VIEW_PRODUCTION_REPORTS',  label: 'Production Reports',    desc: 'Fabrication, coating and spinning reports' },
  { key: 'VIEW_PRODUCTION_ANALYSIS', label: 'Production Analysis',   desc: 'Production analysis dashboard' },
]

export const REPORT_KEYS = REPORT_PERMISSIONS.map(r => r.key)

/** Roles saved before per-report permissions keep their current access. */
export function expandLegacyReportPerms(perms: string[]): string[] {
  if (perms.includes(REPORTS_MARKER)) return perms
  const out = new Set(perms)
  for (const r of REPORT_PERMISSIONS) {
    if (r.legacy && perms.includes(r.legacy)) out.add(r.key)
  }
  return [...out]
}
