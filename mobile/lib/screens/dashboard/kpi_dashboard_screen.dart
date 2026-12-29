import 'package:fl_chart/fl_chart.dart';
import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../services/api_service.dart';
import '../../utils/parse.dart' as p;

const _blue = Color(0xFF1D4ED8);
const _stages = <String, String>{
  'FABRICATION': 'Fabrication', 'FABRICATION_TESTING': 'Fab. Testing', 'MOULDING': 'Moulding',
  'SPINNING': 'Spinning', 'DEMOULDING': 'Demoulding', 'CURING_1': 'Curing 1', 'WINDING': 'Winding',
  'WINDING_2': 'Winding 2', 'COATING': 'Coating', 'COATING_2': 'Coating 2', 'CURING_2': 'Curing 2',
  'FINAL_TESTING': 'Final Testing',
};
const _presets = <String, String>{
  'today': 'Today', 'yesterday': 'Yesterday', 'this_week': 'This Week', 'last_week': 'Last Week',
  'this_month': 'This Month', 'last_month': 'Last Month', 'this_quarter': 'This Quarter', 'this_year': 'This Year',
};

DateTimeRange _resolve(String k) {
  final n = DateTime.now();
  final t = DateTime(n.year, n.month, n.day);
  DateTime weekStart(DateTime d) => d.subtract(Duration(days: d.weekday - 1));
  switch (k) {
    case 'today': return DateTimeRange(start: t, end: t);
    case 'yesterday': final y = t.subtract(const Duration(days: 1)); return DateTimeRange(start: y, end: y);
    case 'this_week': return DateTimeRange(start: weekStart(t), end: t);
    case 'last_week':
      final e = weekStart(t).subtract(const Duration(days: 1));
      return DateTimeRange(start: e.subtract(const Duration(days: 6)), end: e);
    case 'last_month': return DateTimeRange(start: DateTime(t.year, t.month - 1, 1), end: DateTime(t.year, t.month, 0));
    case 'this_quarter': return DateTimeRange(start: DateTime(t.year, (t.month - 1) ~/ 3 * 3 + 1, 1), end: t);
    case 'this_year': return DateTimeRange(start: DateTime(t.year, 1, 1), end: t);
    default: return DateTimeRange(start: DateTime(t.year, t.month, 1), end: t);
  }
}

String _money(num v) {
  final a = v.abs();
  if (a >= 1e7) return '₹${(v / 1e7).toStringAsFixed(2)} Cr';
  if (a >= 1e5) return '₹${(v / 1e5).toStringAsFixed(2)} L';
  return '₹${NumberFormat.decimalPattern('en_IN').format(v.round())}';
}
String _n(num v) => NumberFormat.decimalPattern('en_IN').format(v.round());
String _longDate(String? iso) {
  final d = DateTime.tryParse(iso ?? '');
  return d == null ? (iso ?? '') : DateFormat('dd MMM yyyy').format(d);
}
String _dmy(String? iso) {
  final d = DateTime.tryParse(iso ?? '');
  return d == null ? (iso ?? '') : DateFormat('dd-MM-yyyy').format(d);
}
double _pct(num a, num b) => b <= 0 ? 0 : a / b * 100;

class KpiDashboardScreen extends StatefulWidget {
  const KpiDashboardScreen({super.key});
  @override
  State<KpiDashboardScreen> createState() => _KpiDashboardScreenState();
}

class _KpiDashboardScreenState extends State<KpiDashboardScreen> {
  String _preset = 'this_month';
  late DateTimeRange _range = _resolve('this_month');
  Map<String, dynamic>? _data;
  bool _loading = true;
  String? _error;

  @override
  void initState() { super.initState(); _load(); }

  Future<void> _load() async {
    setState(() { _loading = true; _error = null; });
    try {
      final f = DateFormat('yyyy-MM-dd');
      final d = await ApiService().getKpiDashboard(f.format(_range.start), f.format(_range.end));
      if (mounted) setState(() { _data = d; _loading = false; });
    } catch (e) {
      if (mounted) setState(() { _loading = false; _error = 'Could not load the KPI data. Pull down to retry.'; });
    }
  }

  Future<void> _pickPeriod() async {
    final choice = await showModalBottomSheet<String>(
      context: context,
      showDragHandle: true,
      builder: (ctx) => SafeArea(child: ListView(shrinkWrap: true, children: [
        for (final e in _presets.entries)
          ListTile(
            title: Text(e.value),
            trailing: _preset == e.key ? const Icon(Icons.check, color: _blue) : null,
            onTap: () => Navigator.pop(ctx, e.key),
          ),
        const Divider(height: 1),
        ListTile(
          leading: const Icon(Icons.date_range),
          title: const Text('Custom date range'),
          trailing: _preset == 'custom' ? const Icon(Icons.check, color: _blue) : null,
          onTap: () => Navigator.pop(ctx, 'custom'),
        ),
      ])),
    );
    if (choice == null) return;
    if (choice == 'custom') {
      final r = await showDateRangePicker(
        context: context, firstDate: DateTime(2020), lastDate: DateTime.now(), initialDateRange: _range);
      if (r == null) return;
      setState(() { _preset = 'custom'; _range = r; });
    } else {
      setState(() { _preset = choice; _range = _resolve(choice); });
    }
    _load();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: const Color(0xFFF8FAFC),
      appBar: AppBar(
        title: const Text('KPI Dashboard', style: TextStyle(fontWeight: FontWeight.w800)),
        backgroundColor: Colors.white,
        foregroundColor: const Color(0xFF111827),
        elevation: 0,
        actions: [IconButton(onPressed: _load, icon: const Icon(Icons.refresh))],
      ),
      body: RefreshIndicator(
        onRefresh: _load,
        child: ListView(padding: const EdgeInsets.all(12), children: [
          _periodButton(),
          const SizedBox(height: 10),
          if (_data != null) _periodCard(),
          const SizedBox(height: 12),
          if (_loading && _data == null)
            const Padding(padding: EdgeInsets.only(top: 80), child: Center(child: CircularProgressIndicator()))
          else if (_error != null && _data == null)
            Padding(padding: const EdgeInsets.only(top: 60), child: Center(child: Text(_error!, textAlign: TextAlign.center)))
          else if (_data != null) ..._content(),
        ]),
      ),
    );
  }

  Widget _periodButton() {
    final label = _preset == 'custom' ? 'Custom range' : _presets[_preset]!;
    return OutlinedButton(
      onPressed: _pickPeriod,
      style: OutlinedButton.styleFrom(
        foregroundColor: const Color(0xFF1F2937), backgroundColor: Colors.white,
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
        side: BorderSide(color: Colors.grey.shade300),
      ),
      child: Row(children: [
        const Icon(Icons.calendar_today, size: 16),
        const SizedBox(width: 8),
        Text(label, style: const TextStyle(fontWeight: FontWeight.w700)),
        const SizedBox(width: 8),
        Expanded(child: Text('${_dmy(DateFormat('yyyy-MM-dd').format(_range.start))} to ${_dmy(DateFormat('yyyy-MM-dd').format(_range.end))}',
            style: TextStyle(fontSize: 12, color: Colors.grey.shade600), overflow: TextOverflow.ellipsis)),
        const Icon(Icons.keyboard_arrow_down),
      ]),
    );
  }

  Widget _periodCard() {
    final d = _data!;
    final days = p.i(d['days']);
    Widget col(String lbl, String a, String b, String foot) => Expanded(child: Padding(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(lbl, style: const TextStyle(fontSize: 10, fontWeight: FontWeight.w800, letterSpacing: 1, color: Color(0xFF2563EB))),
        const SizedBox(height: 2),
        Text(a, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w800, color: Color(0xFF172554))),
        Text(b, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w800, color: Color(0xFF172554))),
        Text(foot, style: const TextStyle(fontSize: 11, color: Color(0xFF1D4ED8))),
      ]),
    ));
    return Container(
      decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(12),
          border: Border.all(color: const Color(0xFFBFDBFE))),
      child: IntrinsicHeight(child: Row(children: [
        col('SHOWING', _longDate(d['from']?.toString()), 'to ${_longDate(d['to']?.toString())}', '$days day${days > 1 ? 's' : ''}'),
        const VerticalDivider(width: 1, thickness: 1, color: Color(0xFFBFDBFE), indent: 8, endIndent: 8),
        col('COMPARED WITH', _longDate(d['prevFrom']?.toString()), 'to ${_longDate(d['prevTo']?.toString())}', 'the $days days before'),
      ])),
    );
  }

  Widget _delta(num cur, num prev) {
    if (prev == 0) return Text('no data to compare', style: TextStyle(fontSize: 11, color: Colors.grey.shade500));
    final v = (cur - prev) / prev * 100;
    final up = v >= 0;
    return Row(mainAxisSize: MainAxisSize.min, children: [
      Icon(up ? Icons.trending_up : Icons.trending_down, size: 14, color: up ? Colors.green.shade700 : Colors.red.shade700),
      const SizedBox(width: 3),
      Text('${up ? '+' : ''}${v.toStringAsFixed(0)}%', style: TextStyle(fontSize: 11, fontWeight: FontWeight.w700, color: up ? Colors.green.shade700 : Colors.red.shade700)),
      Text(' vs previous', style: TextStyle(fontSize: 11, color: Colors.grey.shade500)),
    ]);
  }

  Widget _tile(IconData icon, Color c, String label, String value, String sub, {Widget? foot}) {
    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(14), border: Border.all(color: Colors.grey.shade200)),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          Container(padding: const EdgeInsets.all(6), decoration: BoxDecoration(color: c, borderRadius: BorderRadius.circular(8)),
              child: Icon(icon, size: 15, color: Colors.white)),
          const SizedBox(width: 8),
          Expanded(child: Text(label.toUpperCase(), style: TextStyle(fontSize: 10, fontWeight: FontWeight.w700, letterSpacing: .5, color: Colors.grey.shade600), overflow: TextOverflow.ellipsis)),
        ]),
        const SizedBox(height: 8),
        FittedBox(fit: BoxFit.scaleDown, alignment: Alignment.centerLeft,
            child: Text(value, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w800, color: Color(0xFF111827)))),
        const SizedBox(height: 2),
        Text(sub, style: TextStyle(fontSize: 11, color: Colors.grey.shade600), maxLines: 2, overflow: TextOverflow.ellipsis),
        if (foot != null) ...[const SizedBox(height: 3), foot],
      ]),
    );
  }

  Widget _section(String title, String? hint, Widget child) => Padding(
    padding: const EdgeInsets.only(top: 18),
    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Text(title, style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w800)),
      if (hint != null) Padding(padding: const EdgeInsets.only(top: 2), child: Text(hint, style: TextStyle(fontSize: 11, color: Colors.grey.shade600))),
      const SizedBox(height: 8),
      child,
    ]),
  );

  Widget _card(Widget child) => Container(
    width: double.infinity, padding: const EdgeInsets.all(12),
    decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(14), border: Border.all(color: Colors.grey.shade200)),
    child: child,
  );

  List<Widget> _content() {
    final pr = Map<String, dynamic>.from(_data!['production'] ?? {});
    final dsp = Map<String, dynamic>.from(_data!['dispatch'] ?? {});
    final s = Map<String, dynamic>.from(_data!['sales'] ?? {});
    final c = Map<String, dynamic>.from(_data!['costs'] ?? {});
    final m = Map<String, dynamic>.from(_data!['materials'] ?? {});
    final stages = (pr['stages'] as List? ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    final byStage = {for (final x in stages) x['stage'].toString(): x};
    final ft = p.i(byStage['FINAL_TESTING']?['completed']);
    final processed = stages.fold<int>(0, (t, x) => t + p.i(x['processed']));
    final rejected = stages.fold<int>(0, (t, x) => t + p.i(x['rejected']));
    final fulfil = _pct(p.i(pr['openProduced']), p.i(pr['openPlanned']));
    final days = p.i(_data!['days']).clamp(1, 9999);

    final tiles = <Widget>[
      _tile(Icons.factory, _blue, 'Pipes produced', _n(ft), '${(ft / days).toStringAsFixed(1)} pipes per day', foot: _delta(ft, p.i(pr['prevFinalTesting']))),
      _tile(Icons.local_shipping, const Color(0xFF0F766E), 'Pipes dispatched', _n(p.i(dsp['pipes'])), '${_n(p.i(dsp['loadings']))} loadings, ${_n(p.i(dsp['vehicles']))} vehicles', foot: _delta(p.i(dsp['pipes']), p.i(dsp['prevPipes']))),
      _tile(Icons.currency_rupee, const Color(0xFF7C3AED), 'Invoiced', _money(p.d(s['invoiced'])), '${_n(p.i(s['invoices']))} invoices'),
      _tile(Icons.account_balance_wallet, const Color(0xFF059669), 'Collected', _money(p.d(s['collected'])), 'payments received in this period'),
      _tile(Icons.receipt_long, const Color(0xFFEA580C), 'Receivable', _money(p.d(s['receivable'])), '${_money(p.d(s['overdue']))} overdue (${_n(p.i(s['overdueInvoices']))} invoices)'),
      _tile(Icons.assignment, const Color(0xFF0369A1), 'Open order fulfilment', '${fulfil.toStringAsFixed(0)}%', '${_n(p.i(pr['openProduced']))} of ${_n(p.i(pr['openPlanned']))} pipes, ${_n(p.i(pr['openOrders']))} open orders'),
      _tile(Icons.shield, const Color(0xFFDC2626), 'Rejection rate', '${_pct(rejected, processed).toStringAsFixed(1)}%', '$rejected rejected of ${_n(processed)} processed'),
      _tile(Icons.inventory_2, const Color(0xFF334155), 'Finished pipes in stock', _n(p.i(pr['finishedPipes'])), '${_n(p.i(pr['wipPipes']))} more in production stages'),
    ];

    final series = (pr['series'] as List? ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    final orders = (pr['orders'] as List? ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    final top = (dsp['topCustomers'] as List? ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    final low = (m['low'] as List? ?? []).map((e) => Map<String, dynamic>.from(e)).toList();
    final recv = p.d(s['receivable']), pay = p.d(c['payable']);

    return [
      _section('Headline KPIs', 'Pipes produced means pipes that passed Final Testing.',
        GridView.count(
          crossAxisCount: 2, shrinkWrap: true, physics: const NeverScrollableScrollPhysics(),
          mainAxisSpacing: 10, crossAxisSpacing: 10, childAspectRatio: 1.08, children: tiles)),
      _section('Production', 'Pipes completed at each stage, and the daily trend.', Column(children: [
        _card(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text('Output by stage', style: TextStyle(fontWeight: FontWeight.w700)),
          const SizedBox(height: 10),
          for (final e in _stages.entries)
            if (byStage.containsKey(e.key)) _barRow(e.value, p.i(byStage[e.key]!['completed']),
                stages.fold<int>(0, (mx, x) => p.i(x['completed']) > mx ? p.i(x['completed']) : mx)),
        ])),
        const SizedBox(height: 10),
        _card(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          const Text('Daily trend', style: TextStyle(fontWeight: FontWeight.w700)),
          const SizedBox(height: 6),
          Wrap(spacing: 12, children: const [_Legend(Color(0xFFF59E0B), 'Fabricated'), _Legend(_blue, 'Final tested'), _Legend(Color(0xFF0F766E), 'Loaded')]),
          const SizedBox(height: 10),
          SizedBox(height: 170, child: series.isEmpty ? const Center(child: Text('No data')) : _trend(series)),
        ])),
      ])),
      _section('Open production orders', 'Progress is pipes passed at Final Testing against the planned quantity.',
        orders.isEmpty ? _card(const Text('No open production orders.')) : Column(children: orders.map(_orderCard).toList())),
      _section('Dispatch', null, _card(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Row(children: [
          _mini(_n(p.i(dsp['loadings'])), 'loadings'),
          _mini(_n(p.i(dsp['pipes'])), 'pipes loaded'),
          _mini('${_pct(p.i(dsp['invoiced']), p.i(dsp['loadings'])).toStringAsFixed(0)}%', 'invoiced'),
        ]),
        const SizedBox(height: 12),
        const Text('Top customers by pipes loaded', style: TextStyle(fontWeight: FontWeight.w700, fontSize: 13)),
        const SizedBox(height: 6),
        if (top.isEmpty) Text('No loadings in this period.', style: TextStyle(color: Colors.grey.shade600))
        else for (final t in top) _barRow(t['name'].toString(), p.i(t['qty']), top.fold<int>(0, (mx, x) => p.i(x['qty']) > mx ? p.i(x['qty']) : mx), color: const Color(0xFF0F766E)),
      ]))),
      _section('Sales and cash', null, _card(Column(children: [
        _kv('New sales orders', _n(p.i(s['newOrders'])), 'worth ${_money(p.d(s['newOrderValue']))}'),
        _kv('Open order book', _money(p.d(s['openOrderValue'])), '${_n(p.i(s['openOrders']))} orders not yet delivered'),
        _kv('Receivable', _money(recv), '${_money(p.d(s['overdue']))} overdue'),
        _kv('Payable to suppliers', _money(pay), '${_money(p.d(c['payableOverdue']))} overdue'),
        _kv('Purchases billed', _money(p.d(c['purchased'])), '${_n(p.i(c['purchaseBills']))} bills'),
        _kv('Expenses', _money(p.d(c['expenses'])), 'recorded in this period', last: true),
        const SizedBox(height: 12),
        Row(mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
          Text('Receivable vs payable', style: TextStyle(fontSize: 11, color: Colors.grey.shade600)),
          Text('net ${_money(recv - pay)}', style: TextStyle(fontSize: 11, color: Colors.grey.shade600)),
        ]),
        const SizedBox(height: 4),
        ClipRRect(borderRadius: BorderRadius.circular(8), child: SizedBox(height: 10, child: Row(children: [
          Expanded(flex: (_pct(recv, recv + pay) * 10).round().clamp(0, 1000), child: Container(color: const Color(0xFFEA580C))),
          Expanded(flex: (_pct(pay, recv + pay) * 10).round().clamp(0, 1000), child: Container(color: const Color(0xFF64748B))),
        ]))),
        const SizedBox(height: 4),
        Row(mainAxisAlignment: MainAxisAlignment.spaceBetween, children: [
          Text('Receivable ${_money(recv)}', style: TextStyle(fontSize: 11, color: Colors.grey.shade600)),
          Text('Payable ${_money(pay)}', style: TextStyle(fontSize: 11, color: Colors.grey.shade600)),
        ]),
      ]))),
      _section('Raw material', 'Cement is shown in tonnes. Low stock means at or below the reorder level.', Column(children: [
        GridView.count(crossAxisCount: 2, shrinkWrap: true, physics: const NeverScrollableScrollPhysics(), mainAxisSpacing: 10, crossAxisSpacing: 10, childAspectRatio: 1.25, children: [
          _tile(Icons.inventory, const Color(0xFF475569), 'Silo cement: core', '${(p.d(m['siloCoreKg']) / 1000).toStringAsFixed(1)} t', 'available for spinning'),
          _tile(Icons.inventory, const Color(0xFF475569), 'Silo cement: coating', '${(p.d(m['siloCoatingKg']) / 1000).toStringAsFixed(1)} t', '${(p.d(m['cementUsedKg']) / 1000).toStringAsFixed(1)} t used in this period'),
        ]),
        const SizedBox(height: 10),
        _tile(Icons.warning_amber, p.i(m['lowCount']) > 0 ? const Color(0xFFDC2626) : const Color(0xFF16A34A), 'Low-stock materials', _n(p.i(m['lowCount'])), '${_n(p.i(m['cementBags']))} cement bags on hand'),
        if (low.isNotEmpty) ...[
          const SizedBox(height: 10),
          _card(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
            const Text('Most below reorder level', style: TextStyle(fontWeight: FontWeight.w700)),
            const SizedBox(height: 6),
            for (final x in low) Padding(padding: const EdgeInsets.symmetric(vertical: 4), child: Row(children: [
              Expanded(child: Text(x['name'].toString(), overflow: TextOverflow.ellipsis)),
              Text('${p.d(x['onHand']).toStringAsFixed(0)} / ${p.i(x['reorder'])}', style: const TextStyle(color: Color(0xFFDC2626), fontWeight: FontWeight.w600)),
            ])),
          ])),
        ],
      ])),
      const SizedBox(height: 24),
    ];
  }

  Widget _barRow(String label, int v, int max, {Color color = _blue}) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 3),
    child: Row(children: [
      SizedBox(width: 92, child: Text(label, style: const TextStyle(fontSize: 12), overflow: TextOverflow.ellipsis)),
      Expanded(child: ClipRRect(borderRadius: BorderRadius.circular(4), child: LinearProgressIndicator(
          value: max <= 0 ? 0 : v / max, minHeight: 12, backgroundColor: Colors.grey.shade100, color: color))),
      SizedBox(width: 48, child: Text(_n(v), textAlign: TextAlign.right, style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w700))),
    ]),
  );

  Widget _trend(List<Map<String, dynamic>> series) {
    LineChartBarData line(String k, Color c) => LineChartBarData(
      spots: [for (var i = 0; i < series.length; i++) FlSpot(i.toDouble(), p.d(series[i][k]))],
      isCurved: true, color: c, barWidth: 2, dotData: const FlDotData(show: false),
    );
    return LineChart(LineChartData(
      gridData: const FlGridData(drawVerticalLine: false),
      borderData: FlBorderData(show: false),
      titlesData: FlTitlesData(
        topTitles: const AxisTitles(), rightTitles: const AxisTitles(),
        leftTitles: const AxisTitles(sideTitles: SideTitles(showTitles: true, reservedSize: 34)),
        bottomTitles: AxisTitles(sideTitles: SideTitles(
          showTitles: true, reservedSize: 22, interval: (series.length / 4).ceilToDouble().clamp(1, 999),
          getTitlesWidget: (v, _) {
            final i = v.toInt();
            if (i < 0 || i >= series.length) return const SizedBox();
            final d = DateTime.tryParse(series[i]['date'].toString());
            return Padding(padding: const EdgeInsets.only(top: 4), child: Text(d == null ? '' : DateFormat('dd-MM').format(d), style: const TextStyle(fontSize: 10)));
          },
        )),
      ),
      lineBarsData: [line('fabrication', const Color(0xFFF59E0B)), line('finalTesting', _blue), line('loaded', const Color(0xFF0F766E))],
    ));
  }

  Widget _orderCard(Map<String, dynamic> o) {
    final planned = p.i(o['planned']), produced = p.i(o['produced']);
    final pc = _pct(produced, planned);
    final end = o['endDate']?.toString();
    final endD = DateTime.tryParse(end ?? '');
    final late = endD != null && endD.isBefore(DateTime.now().subtract(const Duration(days: 1))) && pc < 100;
    return Padding(padding: const EdgeInsets.only(bottom: 8), child: _card(Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
      Row(children: [
        Expanded(child: Text('${o['poNumber'] ?? '-'}  ·  ${o['diameterMm']} mm', style: const TextStyle(fontWeight: FontWeight.w700))),
        Text(_n(produced) + ' / ' + _n(planned), style: const TextStyle(fontWeight: FontWeight.w700)),
      ]),
      const SizedBox(height: 6),
      ClipRRect(borderRadius: BorderRadius.circular(4), child: LinearProgressIndicator(
          value: (pc / 100).clamp(0, 1).toDouble(), minHeight: 8, backgroundColor: Colors.grey.shade100, color: late ? Colors.red : _blue)),
      const SizedBox(height: 4),
      Text('${pc.toStringAsFixed(0)}% done · planned end ${end == null ? 'not set' : _dmy(end)}${late ? ' (late)' : ''}',
          style: TextStyle(fontSize: 11, color: late ? Colors.red.shade700 : Colors.grey.shade600, fontWeight: late ? FontWeight.w700 : FontWeight.w400)),
    ])));
  }

  Widget _mini(String v, String l) => Expanded(child: Column(children: [
    Text(v, style: const TextStyle(fontSize: 22, fontWeight: FontWeight.w800)),
    Text(l, style: TextStyle(fontSize: 11, color: Colors.grey.shade600)),
  ]));

  Widget _kv(String l, String v, String sub, {bool last = false}) => Container(
    padding: const EdgeInsets.symmetric(vertical: 8),
    decoration: BoxDecoration(border: last ? null : Border(bottom: BorderSide(color: Colors.grey.shade100))),
    child: Row(children: [
      Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(l, style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600)),
        Text(sub, style: TextStyle(fontSize: 11, color: Colors.grey.shade500)),
      ])),
      Text(v, style: const TextStyle(fontSize: 15, fontWeight: FontWeight.w800)),
    ]),
  );
}

class _Legend extends StatelessWidget {
  final Color c; final String t;
  const _Legend(this.c, this.t);
  @override
  Widget build(BuildContext context) => Row(mainAxisSize: MainAxisSize.min, children: [
    Container(width: 10, height: 10, decoration: BoxDecoration(color: c, shape: BoxShape.circle)),
    const SizedBox(width: 4), Text(t, style: const TextStyle(fontSize: 11)),
  ]);
}
