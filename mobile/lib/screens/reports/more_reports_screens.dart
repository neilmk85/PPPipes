import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../providers/auth_provider.dart';
import '../../services/api_service.dart';
import '../../utils/parse.dart' as p;
import '../../widgets/date_filter_dropdown.dart';

const _ink = Color(0xFF111827);
const _muted = Color(0xFF6B7280);
const _line = Color(0xFFE5E7EB);
const _hdr1 = Color(0xFF7C3AED);
const _hdr2 = Color(0xFF2563EB);

/// Shared shell: header, date menu, search, list. Used by the reports below.
class _DateReportScreen extends StatefulWidget {
  final String title;
  final String searchHint;
  final Future<List<dynamic>> Function(String from, String to) fetch;
  final String Function(Map<String, dynamic>) searchText;
  final List<(String, String)> Function(List<Map<String, dynamic>>) stats;
  final Widget Function(Map<String, dynamic>) rowBuilder;
  final String emptyText;

  const _DateReportScreen({
    required this.title,
    required this.searchHint,
    required this.fetch,
    required this.searchText,
    required this.stats,
    required this.rowBuilder,
    required this.emptyText,
  });

  @override
  State<_DateReportScreen> createState() => _DateReportScreenState();
}

class _DateReportScreenState extends State<_DateReportScreen> {
  List<Map<String, dynamic>> _rows = [];
  bool _loading = true;
  String? _error;
  String _query = '';
  BizDateFilter _dateFilter = BizDateFilter(
    preset: 'this_month',
    from: bizResolveFrom('this_month'),
    to: bizResolveTo('this_month'),
  );
  final LayerLink _layerLink = LayerLink();
  OverlayEntry? _overlayEntry;

  String get _from => DateFormat('yyyy-MM-dd').format(_dateFilter.from ?? bizResolveFrom('this_month'));
  String get _to => DateFormat('yyyy-MM-dd').format(_dateFilter.to ?? DateTime.now());

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _overlayEntry?.remove();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() { _loading = true; _error = null; });
    try {
      final raw = await widget.fetch(_from, _to);
      setState(() {
        _rows = raw.map<Map<String, dynamic>>((r) => Map<String, dynamic>.from(r as Map)).toList();
        _loading = false;
      });
    } catch (e) {
      setState(() { _loading = false; _error = e.toString(); });
    }
  }

  void _toggleDropdown() {
    if (_overlayEntry != null) { _dismiss(); return; }
    _overlayEntry = OverlayEntry(
      builder: (_) => BizDateDropdown(
        layerLink: _layerLink,
        filter: _dateFilter,
        onApply: (f) {
          setState(() => _dateFilter = f.isActive
              ? f
              : BizDateFilter(preset: 'this_month', from: bizResolveFrom('this_month'), to: bizResolveTo('this_month')));
          _dismiss();
          _load();
        },
        onDismiss: _dismiss,
      ),
    );
    Overlay.of(context).insert(_overlayEntry!);
  }

  void _dismiss() { _overlayEntry?.remove(); _overlayEntry = null; }

  List<Map<String, dynamic>> get _shown {
    final q = _query.trim().toLowerCase();
    if (q.isEmpty) return _rows;
    return _rows.where((r) => widget.searchText(r).toLowerCase().contains(q)).toList();
  }

  @override
  Widget build(BuildContext context) {
    final shown = _shown;
    final stats = widget.stats(shown);
    return Scaffold(
      backgroundColor: const Color(0xFFF9FAFB),
      appBar: AppBar(
        backgroundColor: _hdr1,
        foregroundColor: Colors.white,
        elevation: 0,
        toolbarHeight: 52,
        flexibleSpace: Container(
          decoration: const BoxDecoration(
            gradient: LinearGradient(colors: [_hdr1, _hdr2], begin: Alignment.topLeft, end: Alignment.bottomRight),
          ),
        ),
        title: Text(widget.title,
            style: const TextStyle(fontFamily: 'Roboto', fontSize: 16, fontWeight: FontWeight.w500, color: Colors.white)),
        actions: [
          CompositedTransformTarget(
            link: _layerLink,
            child: GestureDetector(
              onTap: _toggleDropdown,
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                const Icon(Icons.calendar_today_outlined, size: 14, color: Colors.white),
                const SizedBox(width: 5),
                Text(_dateFilter.label,
                    style: const TextStyle(fontSize: 12, color: Colors.white, fontWeight: FontWeight.w500)),
              ]),
            ),
          ),
          IconButton(icon: const Icon(Icons.refresh), onPressed: _load),
        ],
        bottom: PreferredSize(
          preferredSize: const Size.fromHeight(86),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 10),
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              Row(children: [
                for (final s in stats)
                  Expanded(
                    child: Column(mainAxisSize: MainAxisSize.min, children: [
                      FittedBox(
                        fit: BoxFit.scaleDown,
                        child: Text(s.$1,
                            style: const TextStyle(fontFamily: 'Roboto', fontSize: 14.5, fontWeight: FontWeight.w500, color: Colors.white)),
                      ),
                      const SizedBox(height: 2),
                      Text(s.$2,
                          style: const TextStyle(fontFamily: 'Roboto', fontSize: 11, color: Color(0xFFE5E7EB))),
                    ]),
                  ),
              ]),
              const SizedBox(height: 10),
              SizedBox(
                height: 38,
                child: TextField(
                  onChanged: (v) => setState(() => _query = v),
                  style: const TextStyle(fontSize: 13),
                  decoration: InputDecoration(
                    hintText: widget.searchHint,
                    prefixIcon: const Icon(Icons.search, size: 18),
                    filled: true,
                    fillColor: Colors.white,
                    contentPadding: EdgeInsets.zero,
                    border: OutlineInputBorder(borderRadius: BorderRadius.circular(8), borderSide: BorderSide.none),
                  ),
                ),
              ),
            ]),
          ),
        ),
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _error != null
              ? Center(child: Padding(
                  padding: const EdgeInsets.all(24),
                  child: Text('Could not load the report.\n$_error', textAlign: TextAlign.center)))
              : shown.isEmpty
                  ? Center(child: Text(widget.emptyText, style: const TextStyle(color: _muted)))
                  : RefreshIndicator(
                      onRefresh: _load,
                      child: ListView.builder(
                        padding: const EdgeInsets.fromLTRB(12, 12, 12, 24),
                        itemCount: shown.length,
                        itemBuilder: (_, i) => widget.rowBuilder(shown[i]),
                      ),
                    ),
    );
  }
}

Widget _card({required Widget child}) => Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(14, 12, 14, 12),
      width: double.infinity,
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(6),
        border: Border.all(color: _line),
      ),
      child: child,
    );

Widget _kv(String k, String v, {bool bold = false}) => Expanded(
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Text(k, style: const TextStyle(fontSize: 11, color: _muted)),
        const SizedBox(height: 2),
        Text(v,
            style: TextStyle(fontSize: 12.5, color: _ink, fontWeight: bold ? FontWeight.w700 : FontWeight.w500),
            overflow: TextOverflow.ellipsis),
      ]),
    );

final _money0 = NumberFormat.currency(locale: 'en_IN', symbol: '₹', decimalDigits: 0);
final _qty = NumberFormat('#,##,##0.##', 'en_IN');

// ── Stock Statement ──────────────────────────────────────────────────────────

class StockStatementScreen extends StatelessWidget {
  const StockStatementScreen({super.key});

  @override
  Widget build(BuildContext context) => _DateReportScreen(
        title: 'Stock Statement',
        searchHint: 'Search product',
        emptyText: 'No stock movement in this period.',
        fetch: (from, to) => ApiService().getStockStatement(from, to),
        searchText: (r) => '${r['productName'] ?? ''}',
        stats: (rows) => [
          ('${rows.length}', 'Products'),
          (_money0.format(rows.fold<double>(0, (s, r) => s + p.d(r['closingAmount']))), 'Closing value'),
        ],
        rowBuilder: (r) {
          final uom = '${r['uom'] ?? ''}';
          String q(String k) => '${_qty.format(p.d(r[k]))} $uom';
          return _card(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(
                  child: Text('${r['productName'] ?? ''}',
                      style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14, color: _ink)),
                ),
                Text(_money0.format(p.d(r['closingAmount'])),
                    style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14, color: _ink)),
              ]),
              const SizedBox(height: 8),
              Row(children: [
                _kv('Opening', q('openingQty')),
                _kv('Inward', q('inwardQty')),
                _kv('Outward', q('outwardQty')),
                _kv('Closing', q('closingQty'), bold: true),
              ]),
            ]),
          );
        },
      );
}

// ── Purchases by Supplier ────────────────────────────────────────────────────

class PurchaseBySupplierScreen extends ConsumerWidget {
  const PurchaseBySupplierScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final outletId = ref.read(authProvider).user?.outletId ?? 0;
    return _DateReportScreen(
      title: 'Purchases by Supplier',
      searchHint: 'Search supplier',
      emptyText: 'No purchases in this period.',
      fetch: (from, to) => ApiService().getPurchaseBySupplier(outletId, from, to),
      searchText: (r) => '${r['supplierName'] ?? ''}',
      stats: (rows) => [
        ('${rows.length}', 'Suppliers'),
        (_money0.format(rows.fold<double>(0, (s, r) => s + p.d(r['totalValue']))), 'Purchased'),
        (_money0.format(rows.fold<double>(0, (s, r) => s + p.d(r['outstanding']))), 'Outstanding'),
      ],
      rowBuilder: (r) => _card(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(
              child: Text('${r['supplierName'] ?? ''}',
                  style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14, color: _ink)),
            ),
            Text(_money0.format(p.d(r['totalValue'])),
                style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14, color: _ink)),
          ]),
          const SizedBox(height: 8),
          Row(children: [
            _kv('Orders', '${r['orderCount'] ?? 0}'),
            _kv('Received', '${r['received'] ?? 0}'),
            _kv('Pending', '${r['pending'] ?? 0}'),
            _kv('Outstanding', _money0.format(p.d(r['outstanding'])), bold: true),
          ]),
        ]),
      ),
    );
  }
}

// ── Sales by Customer ────────────────────────────────────────────────────────

class SalesByCustomerScreen extends ConsumerWidget {
  const SalesByCustomerScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final outletId = ref.read(authProvider).user?.outletId ?? 0;
    return _DateReportScreen(
      title: 'Sales by Customer',
      searchHint: 'Search customer',
      emptyText: 'No sales in this period.',
      fetch: (from, to) => ApiService().getSalesByCustomer(outletId, from, to),
      searchText: (r) => '${r['customerName'] ?? ''}',
      stats: (rows) => [
        ('${rows.length}', 'Customers'),
        ('${rows.fold<int>(0, (s, r) => s + (p.d(r['orderCount']).toInt()))}', 'Invoices'),
        (_money0.format(rows.fold<double>(0, (s, r) => s + p.d(r['totalSpend']))), 'Sales'),
      ],
      rowBuilder: (r) => _card(
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Row(children: [
            Expanded(
              child: Text('${r['customerName'] ?? ''}',
                  style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14, color: _ink)),
            ),
            Text(_money0.format(p.d(r['totalSpend'])),
                style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14, color: _ink)),
          ]),
          const SizedBox(height: 8),
          Row(children: [
            _kv('Invoices', '${r['orderCount'] ?? 0}'),
            _kv('Avg value', _money0.format(p.d(r['avgOrderValue']))),
            _kv('Discount', _money0.format(p.d(r['totalDiscount']))),
          ]),
        ]),
      ),
    );
  }
}

// ── Labour ───────────────────────────────────────────────────────────────────

class LabourReportScreen extends StatelessWidget {
  const LabourReportScreen({super.key});

  static double _day(Map<String, dynamic> r) {
    final rate = p.d(r['ratePerDay']);
    return rate > 0 ? rate * p.d(r['labourCount']) : 0;
  }

  static double _ot(Map<String, dynamic> r) {
    final h = p.d(r['overtimeHours']);
    final rate = p.d(r['overtimeRatePerHour']);
    return h > 0 && rate > 0 ? h * p.d(r['overtimeLabourCount']) * rate : 0;
  }

  static String _dmy(String d) {
    final x = d.length >= 10 ? d.substring(0, 10).split('-') : <String>[];
    return x.length == 3 ? '${x[2]}/${x[1]}/${x[0]}' : d;
  }

  @override
  Widget build(BuildContext context) => _DateReportScreen(
        title: 'Labour Report',
        searchHint: 'Search contractor or notes',
        emptyText: 'No labour entries in this period.',
        fetch: (from, to) => ApiService().getLabourReport(from, to),
        searchText: (r) => '${r['contractorName'] ?? ''} ${r['notes'] ?? ''}',
        stats: (rows) => [
          ('${rows.length}', 'Entries'),
          ('${rows.fold<int>(0, (s, r) => s + p.d(r['labourCount']).toInt())}', 'Labour days'),
          (_money0.format(rows.fold<double>(0, (s, r) => s + _day(r) + _ot(r))), 'Total cost'),
        ],
        rowBuilder: (r) {
          final ot = p.d(r['overtimeHours']);
          return _card(
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(children: [
                Expanded(
                  child: Text('${_dmy('${r['date'] ?? ''}')}  ·  ${r['contractorName'] ?? ''}',
                      style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14, color: _ink)),
                ),
                Text(_money0.format(_day(r) + _ot(r)),
                    style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 14, color: _ink)),
              ]),
              const SizedBox(height: 8),
              Row(children: [
                _kv('Labour', '${r['labourCount'] ?? 0}'),
                _kv('Rate / day', _money0.format(p.d(r['ratePerDay']))),
                _kv('Day cost', _money0.format(_day(r))),
                _kv('Overtime', ot > 0 ? '${_qty.format(ot)} h · ${_money0.format(_ot(r))}' : '—'),
              ]),
              if ('${r['notes'] ?? ''}'.trim().isNotEmpty) ...[
                const SizedBox(height: 6),
                Text('${r['notes']}', style: const TextStyle(fontSize: 12, color: _muted)),
              ],
            ]),
          );
        },
      );
}
