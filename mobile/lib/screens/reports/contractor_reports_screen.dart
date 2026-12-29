import 'dart:io';

import 'package:flutter/material.dart';
import 'package:intl/intl.dart';
import 'package:path_provider/path_provider.dart';
import 'package:share_plus/share_plus.dart';

import '../../services/api_service.dart';
import '../../widgets/date_filter_dropdown.dart';

/// Production contractor reports (Fabrication, Spinning, Coating), date wise,
/// with CSV export.
class ContractorReportsScreen extends StatefulWidget {
  const ContractorReportsScreen({super.key});

  @override
  State<ContractorReportsScreen> createState() => _ContractorReportsScreenState();
}

class _ContractorReportsScreenState extends State<ContractorReportsScreen> {
  static const _color = Color(0xFF0E7490);
  static const _labels = {'FABRICATION': 'Fabrication', 'SPINNING': 'Spinning', 'COATING': 'Coating'};

  List<Map<String, dynamic>> _all = [];
  bool _loading = true;
  String? _error;
  String _tab = 'ALL';
  String _who = '';

  BizDateFilter _dateFilter = BizDateFilter(
    preset: 'this_month',
    from: bizResolveFrom('this_month'),
    to: bizResolveTo('this_month'),
  );
  final LayerLink _layerLink = LayerLink();
  OverlayEntry? _overlayEntry;

  final _money = NumberFormat('#,##,##0.00', 'en_IN');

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

  String get _from => DateFormat('yyyy-MM-dd').format(_dateFilter.from ?? bizResolveFrom('this_month'));
  String get _to => DateFormat('yyyy-MM-dd').format(_dateFilter.to ?? DateTime.now());

  Future<void> _load() async {
    setState(() { _loading = true; _error = null; });
    try {
      final raw = await ApiService().getContractorDatewise(from: _from, to: _to);
      setState(() {
        _all = raw.map<Map<String, dynamic>>((r) => Map<String, dynamic>.from(r)).toList();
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
        onApply: (f) { setState(() => _dateFilter = f); _dismiss(); _load(); },
        onDismiss: _dismiss,
      ),
    );
    Overlay.of(context).insert(_overlayEntry!);
  }

  void _dismiss() { _overlayEntry?.remove(); _overlayEntry = null; }

  double _d(dynamic v) => double.tryParse(v?.toString() ?? '0') ?? 0;
  int _i(dynamic v) => (v is num) ? v.toInt() : int.tryParse(v?.toString() ?? '0') ?? 0;

  List<Map<String, dynamic>> get _byProcess =>
      _tab == 'ALL' ? _all : _all.where((r) => r['contractor'] == _tab).toList();

  List<String> get _names {
    final n = _byProcess
        .map((r) => '${r['contractorName'] ?? ''}')
        .where((x) => x.isNotEmpty)
        .toSet()
        .toList()
      ..sort();
    return n;
  }

  List<Map<String, dynamic>> get _rows =>
      _who.isEmpty ? _byProcess : _byProcess.where((r) => r['contractorName'] == _who).toList();

  double _amount(List<Map<String, dynamic>> l) => l.fold(0.0, (s, r) => s + _d(r['amount']));
  int _pipes(List<Map<String, dynamic>> l) => l.fold(0, (s, r) => s + _i(r['pipes']));

  String _dmy(String iso) {
    final p = iso.split('-');
    return p.length == 3 ? '${p[2]}/${p[1]}/${p[0]}' : iso;
  }

  String _basis(Map<String, dynamic> r) {
    switch (r['contractor']) {
      case 'FABRICATION':
        return '${_money.format(_d(r['kgPerPipe']))} kg/pipe × ₹${_money.format(_d(r['rate']))}/kg';
      case 'SPINNING':
        final bed = r['bedType'] == 'LARGE_BED' ? 'Large bed' : r['bedType'] == 'SMALL_BED' ? 'Small bed' : '${r['bedType'] ?? ''}';
        return '$bed · ₹${_money.format(_d(r['rate']))}/pipe';
      default:
        return '₹${_money.format(_d(r['rate']))}/pipe';
    }
  }

  Future<void> _export() async {
    final rows = _rows;
    if (rows.isEmpty) return;
    String q(Object? v) => '"${v.toString().replaceAll('"', '""')}"';
    final b = StringBuffer('\uFEFF');
    b.writeln(['Date', 'Process', 'Contractor', 'Pipe', 'Pipes', 'Basis', 'Amount (Rs)'].map(q).join(','));
    for (final r in rows) {
      b.writeln([_dmy('${r['date']}'), _labels[r['contractor']] ?? r['contractor'], r['contractorName'] ?? '', r['pipeConfig'],
        _i(r['pipes']), _basis(r), _d(r['amount']).toStringAsFixed(2)].map(q).join(','));
    }
    b.writeln(['', '', '', 'TOTAL', _pipes(rows), '', _amount(rows).toStringAsFixed(2)].map(q).join(','));
    try {
      final dir = await getTemporaryDirectory();
      final name = 'Contractor_Report_${_tab == 'ALL' ? 'All' : _labels[_tab]}_${_from}_to_$_to.csv';
      final file = File('${dir.path}/$name');
      await file.writeAsString(b.toString());
      await Share.shareXFiles([XFile(file.path, mimeType: 'text/csv')], subject: name);
    } catch (e) {
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('Export failed: $e')));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    final rows = _rows;
    return Scaffold(
      backgroundColor: const Color(0xFFF9FAFB),
      appBar: AppBar(
        backgroundColor: _color,
        foregroundColor: Colors.white,
        elevation: 0,
        toolbarHeight: 52,
        title: const Text('Contractor Reports',
            style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800, color: Colors.white)),
        bottom: PreferredSize(
          preferredSize: const Size.fromHeight(122),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 0, 12, 8),
            child: Column(mainAxisSize: MainAxisSize.min, children: [
              Row(children: [
                for (final c in ['FABRICATION', 'SPINNING', 'COATING', 'ALL']) ...[
                  Expanded(child: _summary(c)),
                  if (c != 'ALL') const SizedBox(width: 6),
                ],
              ]),
              const SizedBox(height: 8),
              Row(children: [
              Expanded(child: _dropdown<String>(
                value: _tab,
                items: const {
                  'ALL': 'All processes',
                  'FABRICATION': 'Fabrication',
                  'SPINNING': 'Spinning',
                  'COATING': 'Coating',
                },
                onChanged: (v) => setState(() { _tab = v; _who = ''; }),
              )),
              const SizedBox(width: 8),
              Expanded(child: _dropdown<String>(
                value: _who,
                items: {'': 'All contractors', for (final n in _names) n: n},
                onChanged: (v) => setState(() => _who = v),
              )),
              ]),
            ]),
          ),
        ),
        actions: [
          CompositedTransformTarget(
            link: _layerLink,
            child: GestureDetector(
              onTap: _toggleDropdown,
              child: Row(mainAxisSize: MainAxisSize.min, children: [
                const Icon(Icons.calendar_today_outlined, size: 14, color: Colors.white70),
                const SizedBox(width: 5),
                Text(
                  '${DateFormat('dd MMM').format(_dateFilter.from ?? bizResolveFrom('this_month'))} – ${DateFormat('dd MMM').format(_dateFilter.to ?? DateTime.now())}',
                  style: const TextStyle(fontSize: 11, color: Colors.white70, fontWeight: FontWeight.w500),
                ),
              ]),
            ),
          ),
          IconButton(
            tooltip: 'Export CSV',
            icon: const Icon(Icons.file_download_outlined, size: 24),
            onPressed: rows.isEmpty ? null : _export,
          ),
        ],
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _error != null
              ? Center(child: Padding(
                  padding: const EdgeInsets.all(24),
                  child: Text('Could not load the report.\n$_error', textAlign: TextAlign.center)))
              : RefreshIndicator(
                  onRefresh: _load,
                  child: ListView(
                    padding: const EdgeInsets.fromLTRB(14, 14, 14, 24),
                    children: [
                      const SizedBox(height: 8),
                      if (rows.isEmpty)
                        const Padding(
                          padding: EdgeInsets.symmetric(vertical: 48),
                          child: Center(child: Text('No contractor work in this period.',
                              style: TextStyle(color: Colors.grey))),
                        )
                      else ...[
                        for (final r in rows) _rowCard(r),
                        const SizedBox(height: 4),
                        Container(
                          padding: const EdgeInsets.all(14),
                          decoration: BoxDecoration(
                            color: _color.withValues(alpha: 0.08),
                            borderRadius: BorderRadius.circular(12),
                          ),
                          child: Row(children: [
                            const Text('Total', style: TextStyle(fontWeight: FontWeight.w800)),
                            const Spacer(),
                            Text('${_pipes(rows)} pipes   ', style: const TextStyle(color: Colors.black54)),
                            Text('₹${_money.format(_amount(rows))}',
                                style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 15)),
                          ]),
                        ),
                      ],
                    ],
                  ),
                ),
    );
  }

  Widget _dropdown<T>({required T value, required Map<T, String> items, required ValueChanged<T> onChanged}) {
    return Container(
      height: 38,
      padding: const EdgeInsets.symmetric(horizontal: 10),
      decoration: BoxDecoration(color: Colors.white, borderRadius: BorderRadius.circular(10)),
      child: DropdownButtonHideUnderline(
        child: DropdownButton<T>(
          value: items.containsKey(value) ? value : items.keys.first,
          isExpanded: true,
          style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600, color: Colors.black87),
          items: [
            for (final e in items.entries)
              DropdownMenuItem<T>(value: e.key, child: Text(e.value, overflow: TextOverflow.ellipsis)),
          ],
          onChanged: (v) { if (v != null) onChanged(v); },
        ),
      ),
    );
  }

  Widget _summary(String c) {
    final l = c == 'ALL' ? _all : _all.where((r) => r['contractor'] == c).toList();
    final sel = _tab == c;
    return GestureDetector(
      onTap: () => setState(() { _tab = c; _who = ''; }),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 7, vertical: 6),
        decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: sel ? 0.30 : 0.14),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: Colors.white.withValues(alpha: sel ? 0.65 : 0.28)),
        ),
        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(c == 'ALL' ? 'ALL' : _labels[c]!.toUpperCase(),
              maxLines: 1,
              style: const TextStyle(fontSize: 8.5, color: Colors.white70, fontWeight: FontWeight.w700, letterSpacing: 0.3)),
          const SizedBox(height: 2),
          FittedBox(
            fit: BoxFit.scaleDown,
            alignment: Alignment.centerLeft,
            child: Text('₹${NumberFormat.decimalPattern('en_IN').format(_amount(l).round())}',
                style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w800, color: Colors.white)),
          ),
          Text('${_pipes(l)} pipes', style: const TextStyle(fontSize: 9, color: Colors.white70)),
        ]),
      ),
    );
  }

  Widget _rowCard(Map<String, dynamic> r) {
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: Colors.grey.shade200),
      ),
      child: Column(children: [
        Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Expanded(
            child: Text('${_dmy('${r['date']}')}  ·  ${_labels[r['contractor']] ?? r['contractor']}${(_who.isNotEmpty || (r['contractorName'] ?? '').toString().isEmpty) ? '' : '  ·  ${r['contractorName']}'}',
                style: const TextStyle(fontSize: 12, color: _color, fontWeight: FontWeight.w700)),
          ),
          const SizedBox(width: 8),
          Text('₹${_money.format(_d(r['amount']))}',
              style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 14)),
        ]),
        const SizedBox(height: 3),
        Align(
          alignment: Alignment.centerLeft,
          child: Text('${r['pipeConfig']}', style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 13)),
        ),
        const SizedBox(height: 8),
        Row(crossAxisAlignment: CrossAxisAlignment.center, children: [
          Expanded(
            child: Text(_basis(r), style: const TextStyle(fontSize: 13, fontWeight: FontWeight.w600, color: Color(0xFF4B5563))),
          ),
          const SizedBox(width: 8),
          Text('${_i(r['pipes'])} pipes',
              style: const TextStyle(fontWeight: FontWeight.w800, fontSize: 13, color: _color)),
        ]),
      ]),
    );
  }
}
