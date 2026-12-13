import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:intl/intl.dart';

import '../../services/api_service.dart';
import '../../widgets/date_filter_dropdown.dart';

class ContractorCostsScreen extends ConsumerStatefulWidget {
  const ContractorCostsScreen({super.key});

  @override
  ConsumerState<ContractorCostsScreen> createState() =>
      _ContractorCostsScreenState();
}

class _ContractorCostsScreenState
    extends ConsumerState<ContractorCostsScreen> {
  static const _color = Color(0xFF4F46E5);
  static const _colorDark = Color(0xFF3730A3);

  BizDateFilter _dateFilter = BizDateFilter(
    preset: 'this_month',
    from: bizResolveFrom('this_month'),
    to: bizResolveTo('this_month'),
  );
  final LayerLink _layerLink = LayerLink();
  OverlayEntry? _dateOverlay;

  List<dynamic> _contractorRows = [];
  List<dynamic> _spinningEntries = [];
  List<dynamic> _assignments = [];
  bool _loading = true;
  String? _error;

  final _fmt = NumberFormat('#,##,##0.00', 'en_IN');
  final _dfmt = DateFormat('dd MMM yy');
  final _dfmtFull = DateFormat('yyyy-MM-dd');

  void _closeDateOverlay() {
    _dateOverlay?.remove();
    _dateOverlay = null;
  }

  void _toggleDateOverlay() {
    if (_dateOverlay != null) { _closeDateOverlay(); return; }
    final entry = OverlayEntry(
      builder: (_) => BizDateDropdown(
        layerLink: _layerLink,
        filter: _dateFilter,
        onApply: (f) {
          _closeDateOverlay();
          setState(() => _dateFilter = f);
          _load();
        },
        onDismiss: _closeDateOverlay,
      ),
    );
    Overlay.of(context).insert(entry);
    _dateOverlay = entry;
  }

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _closeDateOverlay();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final from = _dfmtFull.format(_dateFilter.from ?? bizResolveFrom('this_month'));
      final to = _dfmtFull.format(_dateFilter.to ?? DateTime.now());
      final results = await Future.wait([
        ApiService().getContractorCosts(from: from, to: to),
        ApiService().getSpinningEntries(from: from, to: to),
        ApiService().getContractorProcessAssignments(),
      ]);
      setState(() {
        _contractorRows = results[0];
        _spinningEntries = results[1];
        _assignments = results[2];
        _loading = false;
      });
    } catch (e) {
      setState(() {
        _loading = false;
        _error = e.toString();
      });
    }
  }


  Map<String, dynamic>? _currentAssignment(String processType) {
    final list = _assignments.where((a) => a['processType'] == processType).toList();
    if (list.isEmpty) return null;
    list.sort((a, b) {
      final da = DateTime.tryParse(a['commencedAt'] ?? '') ?? DateTime(2000);
      final db = DateTime.tryParse(b['commencedAt'] ?? '') ?? DateTime(2000);
      return db.compareTo(da);
    });
    return list.first as Map<String, dynamic>;
  }

  String _contractorName(Map<String, dynamic>? assignment) {
    if (assignment == null) return 'Unknown';
    final c = assignment['contractor'];
    if (c is Map) return c['name'] ?? '#${assignment['contractorId']}';
    return '#${assignment['contractorId'] ?? '?'}';
  }

  double _parseD(dynamic v) {
    if (v == null) return 0;
    return double.tryParse(v.toString()) ?? 0;
  }

  List<Map<String, dynamic>> get _fabRows => _contractorRows
      .where((r) => (r['fabPipesCompleted'] ?? 0) > 0)
      .map<Map<String, dynamic>>((r) => Map<String, dynamic>.from(r))
      .toList();

  List<Map<String, dynamic>> get _coatRows => _contractorRows
      .where((r) => (r['coatPipesCompleted'] ?? 0) > 0)
      .map<Map<String, dynamic>>((r) => Map<String, dynamic>.from(r))
      .toList();

  double get _totalFab => _fabRows.fold(0, (s, r) => s + _parseD(r['fabCost']));
  double get _totalCoat => _coatRows.fold(0, (s, r) => s + _parseD(r['coatCost']));

  List<Map<String, dynamic>> _spinByBed(String bedSize) {
    final entries = _spinningEntries.where((e) => e['bedSize'] == bedSize);
    final grouped = <String, Map<String, dynamic>>{};
    for (final e in entries) {
      final key = e['pipeConfig']?.toString() ?? '';
      if (grouped.containsKey(key)) {
        grouped[key]!['pipesCompleted'] =
            (_parseD(grouped[key]!['pipesCompleted']) + _parseD(e['pipesCompleted'])).toInt();
      } else {
        grouped[key] = Map<String, dynamic>.from(e);
      }
    }
    return grouped.values.toList();
  }

  double _spinTotalByBed(String bedSize) => _spinByBed(bedSize)
      .fold(0, (s, e) => s + _parseD(e['pipesCompleted']) * _parseD(e['ratePerPipe']));

  Map<String, dynamic>? _spinAssignment(String processType) {
    final list = _assignments
        .where((a) => a['processType'] == processType)
        .map((a) => Map<String, dynamic>.from(a))
        .toList();
    if (list.isEmpty) return null;
    list.sort((a, b) {
      final da = DateTime.tryParse(a['commencedAt'] ?? '') ?? DateTime(2000);
      final db = DateTime.tryParse(b['commencedAt'] ?? '') ?? DateTime(2000);
      return db.compareTo(da);
    });
    return list.first;
  }

  double get _totalSpin => _spinningEntries.fold(
      0, (s, e) => s + _parseD(e['pipesCompleted']) * _parseD(e['ratePerPipe']));

  double get _grandTotal => _totalFab + _totalCoat + _totalSpin;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: Colors.white,
      body: CustomScrollView(
        slivers: [
          SliverAppBar(
            pinned: true,
            toolbarHeight: 62,
            backgroundColor: _color,
            foregroundColor: Colors.white,
            elevation: 0,
            scrolledUnderElevation: 0,
            leading: IconButton(
              icon: const Icon(Icons.arrow_back),
              onPressed: () => Navigator.of(context).pop(),
            ),
            title: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisSize: MainAxisSize.min,
              children: [
                const Text('Contractor Costs',
                    style: TextStyle(
                        fontSize: 15,
                        fontWeight: FontWeight.w800,
                        letterSpacing: -0.3,
                        color: Colors.white)),
                const SizedBox(height: 2),
                Text(
                  '${_dfmt.format(_dateFilter.from ?? bizResolveFrom("this_month"))}  –  ${_dfmt.format(_dateFilter.to ?? DateTime.now())}',
                  style: const TextStyle(
                      fontSize: 13,
                      color: Colors.white,
                      fontWeight: FontWeight.w500),
                ),
              ],
            ),
            actions: [
              CompositedTransformTarget(
                link: _layerLink,
                child: GestureDetector(
                  onTap: _toggleDateOverlay,
                  child: Container(
                    margin: const EdgeInsets.only(right: 12),
                    padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                    decoration: BoxDecoration(
                      color: Colors.white.withValues(alpha: 0.15),
                      borderRadius: BorderRadius.circular(16),
                      border: Border.all(color: Colors.white.withValues(alpha: 0.25)),
                    ),
                    child: Row(mainAxisSize: MainAxisSize.min, children: [
                      const Icon(Icons.calendar_today_outlined, size: 13, color: Colors.white),
                      const SizedBox(width: 5),
                      Text(
                        _dateFilter.isActive ? _dateFilter.label : 'Change',
                        style: const TextStyle(color: Colors.white, fontSize: 11, fontWeight: FontWeight.w600),
                      ),
                      const SizedBox(width: 3),
                      const Icon(Icons.keyboard_arrow_down, size: 14, color: Colors.white),
                    ]),
                  ),
                ),
              ),
            ],
          ),
          if (_loading)
            const SliverFillRemaining(
              child: Center(child: CircularProgressIndicator()),
            )
          else if (_error != null)
            SliverFillRemaining(
              child: Center(
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  Icon(Icons.error_outline,
                      size: 40, color: Colors.red.shade300),
                  const SizedBox(height: 8),
                  Text(_error!,
                      textAlign: TextAlign.center,
                      style: const TextStyle(color: Colors.red)),
                  const SizedBox(height: 12),
                  TextButton(onPressed: _load, child: const Text('Retry')),
                ]),
              ),
            )
          else
            SliverList(
              delegate: SliverChildListDelegate([
                const SizedBox(height: 16),
                _buildFabSection(),
                const SizedBox(height: 16),
                _buildCoatSection(),
                const SizedBox(height: 16),
                _buildSpinSection('SMALL_BED', 'SPINNING_SMALL_BED', 'Spinning — Small Bed'),
                const SizedBox(height: 16),
                _buildSpinSection('LARGE_BED', 'SPINNING_LARGE_BED', 'Spinning — Large Bed'),
                const SizedBox(height: 16),
                _buildGrandTotal(),
                const SizedBox(height: 20),
                _buildStageReportLinks(),
                const SizedBox(height: 32),
              ]),
            ),
        ],
      ),
    );
  }

  Widget _buildFabSection() {
    final assignment = _currentAssignment('FABRICATION');
    return _Section(
      color: const Color(0xFF3B82F6),
      label: 'Fabrication',
      contractorName: _contractorName(assignment),
      total: _totalFab,
      useDarkText: true,
      onViewReport: () => context.push('/production/reports/fabrication'),
      child: _fabRows.isEmpty
          ? _emptyRow('No fabrication entries')
          : Column(
              children: _fabRows
                  .map((r) => _FabRow(r: r, fmt: _fmt))
                  .toList(),
            ),
    );
  }

  Widget _buildCoatSection() {
    final assignment = _currentAssignment('COATING');
    return _Section(
      color: const Color(0xFF3B82F6),
      label: 'Coating',
      contractorName: _contractorName(assignment),
      total: _totalCoat,
      useDarkText: true,
      onViewReport: () => context.push('/production/reports/coating'),
      child: _coatRows.isEmpty
          ? _emptyRow('No coating entries')
          : Column(
              children: _coatRows
                  .map((r) => _CoatRow(r: r, fmt: _fmt))
                  .toList(),
            ),
    );
  }

  Widget _buildSpinSection(String bedSize, String processType, String label) {
    final assignment = _spinAssignment(processType);
    final entries = _spinByBed(bedSize);
    final total = _spinTotalByBed(bedSize);
    return _Section(
      color: const Color(0xFF3B82F6),
      label: label,
      contractorName: assignment != null ? _contractorName(assignment) : 'Unassigned',
      total: total,
      useDarkText: true,
      onViewReport: () => context.push('/production/reports/spinning'),
      child: entries.isEmpty
          ? _emptyRow('No entries')
          : Column(
              children: entries.map((e) => _SpinEntryRow(e: e, fmt: _fmt)).toList(),
            ),
    );
  }

  Widget _buildStageReportLinks() {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Padding(
            padding: EdgeInsets.only(left: 4, bottom: 8),
            child: Text('STAGE REPORTS',
                style: TextStyle(
                    fontSize: 10,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 1.3,
                    color: Color(0xFF94A3B8))),
          ),
          _stageReportTile('Winding 2 Report', 'WINDING_2',
              Icons.loop_outlined, '/production/reports/winding2'),
          const SizedBox(height: 8),
          _stageReportTile('Coating 2 Report', 'COATING_2',
              Icons.format_paint_outlined, '/production/reports/coating2'),
        ],
      ),
    );
  }

  Widget _stageReportTile(
      String title, String processType, IconData icon, String route) {
    final assignment = _currentAssignment(processType);
    return InkWell(
      borderRadius: BorderRadius.circular(14),
      onTap: () => context.push(route),
      child: Container(
        padding: const EdgeInsets.all(14),
        decoration: BoxDecoration(
          color: Colors.white,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: const Color(0xFFE2E8F0)),
        ),
        child: Row(
          children: [
            Container(
              width: 38,
              height: 38,
              decoration: BoxDecoration(
                color: const Color(0xFF3B82F6).withValues(alpha: 0.10),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Icon(icon, size: 20, color: const Color(0xFF1D4ED8)),
            ),
            const SizedBox(width: 12),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title,
                      style: const TextStyle(
                          fontSize: 14,
                          fontWeight: FontWeight.w700,
                          color: Color(0xFF0F172A))),
                  const SizedBox(height: 2),
                  Text(
                      assignment != null
                          ? _contractorName(assignment)
                          : 'Unassigned',
                      style: const TextStyle(
                          fontSize: 11, color: Color(0xFF94A3B8))),
                ],
              ),
            ),
            const Icon(Icons.chevron_right, color: Color(0xFF94A3B8)),
          ],
        ),
      ),
    );
  }

  Widget _buildGrandTotal() {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          gradient: const LinearGradient(
            colors: [_color, _colorDark],
            begin: Alignment.topLeft,
            end: Alignment.bottomRight,
          ),
          borderRadius: BorderRadius.circular(14),
        ),
        child: Row(
          children: [
            const Expanded(
              child: Text('Grand Total',
                  style: TextStyle(
                      fontSize: 14,
                      fontWeight: FontWeight.w700,
                      color: Colors.white)),
            ),
            Text('₹ ${_fmt.format(_grandTotal)}',
                style: const TextStyle(
                    fontSize: 16,
                    fontWeight: FontWeight.w800,
                    color: Colors.white)),
          ],
        ),
      ),
    );
  }

  Widget _emptyRow(String msg) => Padding(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
        child: Text(msg,
            style:
                const TextStyle(color: Color(0xFF94A3B8), fontSize: 12)),
      );
}

// ─── Section ────────────────────────────────────────────────────────────────

class _Section extends StatelessWidget {
  final Color color;
  final String label;
  final String? contractorName;
  final double total;
  final Widget child;
  final VoidCallback? onViewReport;
  final bool useDarkText;

  const _Section({
    required this.color,
    required this.label,
    required this.contractorName,
    required this.total,
    required this.child,
    this.onViewReport,
    this.useDarkText = false,
  });

  @override
  Widget build(BuildContext context) {
    final fmt = NumberFormat('#,##,##0.00', 'en_IN');
    const labelColor = Color(0xFF4B5563);
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16),
      child: GestureDetector(
        onTap: onViewReport,
        child: Container(
          decoration: BoxDecoration(
            color: Colors.white,
            borderRadius: BorderRadius.circular(16),
            boxShadow: [
              BoxShadow(
                  color: Colors.black.withValues(alpha: 0.06),
                  blurRadius: 12,
                  offset: const Offset(0, 3)),
            ],
          ),
          clipBehavior: Clip.hardEdge,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Container(
                padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
                decoration: BoxDecoration(
                  color: color.withValues(alpha: 0.08),
                  border: Border(bottom: BorderSide(color: color.withValues(alpha: 0.15), width: 1)),
                ),
                child: Row(
                  children: [
                    Container(
                      width: 3,
                      height: 18,
                      decoration: BoxDecoration(
                          color: color, borderRadius: BorderRadius.circular(2)),
                    ),
                    const SizedBox(width: 10),
                    Expanded(
                      child: RichText(
                        overflow: TextOverflow.ellipsis,
                        text: TextSpan(children: [
                          TextSpan(
                            text: label,
                            style: TextStyle(
                                fontSize: 16,
                                fontWeight: FontWeight.w800,
                                color: color,
                                letterSpacing: -0.3),
                          ),
                          if (contractorName != null) ...[
                            TextSpan(
                              text: '  •  ',
                              style: TextStyle(
                                  fontSize: 12,
                                  color: color.withValues(alpha: 0.5)),
                            ),
                            TextSpan(
                              text: contractorName,
                              style: const TextStyle(
                                  fontSize: 14,
                                  fontWeight: FontWeight.w700,
                                  color: Color(0xFF0F172A)),
                            ),
                          ],
                        ]),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Text('₹ ${fmt.format(total)}',
                        style: const TextStyle(
                            fontSize: 14,
                            fontWeight: FontWeight.w800,
                            color: labelColor)),
                  ],
                ),
              ),
              child,
            ],
          ),
        ),
      ),
    );
  }
}

class _FabRow extends StatelessWidget {
  final Map<String, dynamic> r;
  final NumberFormat fmt;
  const _FabRow({required this.r, required this.fmt});

  double _d(dynamic v) => double.tryParse(v?.toString() ?? '0') ?? 0;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0xFFF1F5F9), width: 1)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(r['pipeConfig'] ?? '',
                        style: const TextStyle(
                            fontSize: 13, fontWeight: FontWeight.w700,
                            color: Color(0xFF1E293B))),
                    const SizedBox(height: 3),
                    Text("₹ ${_d(r['fabRateKg']).toStringAsFixed(2)}/kg",
                        style: const TextStyle(
                            fontSize: 11, color: Color(0xFF94A3B8))),
                  ],
                ),
              ),
              Text("₹ ${fmt.format(_d(r['fabCost']))}",
                  style: const TextStyle(
                      fontSize: 15, fontWeight: FontWeight.w800,
                      color: Color(0xFF0F172A))),
            ],
          ),
          const SizedBox(height: 14),
          Row(
            children: [
              _chip('${r['fabPipesCompleted']} pipes', 'Fabricated',
                  const Color(0xFFDBEAFE), const Color(0xFF1D4ED8)),
              const SizedBox(width: 8),
              _chip('${_d(r['fabKgPerPipe']).toStringAsFixed(1)} kg', 'Per Pipe',
                  const Color(0xFFE2E8F0), const Color(0xFF334155)),
            ],
          ),
        ],
      ),
    );
  }

  Widget _chip(String val, String lbl, Color bg, Color fg) => Expanded(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Text(val,
            textAlign: TextAlign.center,
            style: TextStyle(
                fontSize: 13, fontWeight: FontWeight.w700, color: fg)),
        Text(lbl,
            textAlign: TextAlign.center,
            style: const TextStyle(fontSize: 11, color: Color(0xFF94A3B8))),
      ],
    ),
  );
}

// ─── Coat Row ─────────────────────────────────────────────────────────────────

class _CoatRow extends StatelessWidget {
  final Map<String, dynamic> r;
  final NumberFormat fmt;
  const _CoatRow({required this.r, required this.fmt});

  double _d(dynamic v) => double.tryParse(v?.toString() ?? '0') ?? 0;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0xFFF1F5F9), width: 1)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(r['pipeConfig'] ?? '',
                        style: const TextStyle(
                            fontSize: 13, fontWeight: FontWeight.w700,
                            color: Color(0xFF1E293B))),
                    const SizedBox(height: 3),
                    Text("₹ ${_d(r['coatRatePerPipe']).toStringAsFixed(2)}/pipe",
                        style: const TextStyle(
                            fontSize: 11, color: Color(0xFF94A3B8))),
                  ],
                ),
              ),
              Text("₹ ${fmt.format(_d(r['coatCost']))}",
                  style: const TextStyle(
                      fontSize: 15, fontWeight: FontWeight.w800,
                      color: Color(0xFF0F172A))),
            ],
          ),
          const SizedBox(height: 14),
          Row(
            children: [
              _chip('${r['coatPipesCompleted']} pipes', 'Coated',
                  const Color(0xFFD1FAE5), const Color(0xFF065F46)),
            ],
          ),
        ],
      ),
    );
  }

  Widget _chip(String val, String lbl, Color bg, Color fg) => Expanded(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Text(val,
            textAlign: TextAlign.center,
            style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700, color: fg)),
        Text(lbl,
            textAlign: TextAlign.center,
            style: const TextStyle(fontSize: 11, color: Color(0xFF94A3B8))),
      ],
    ),
  );
}

// ─── Spin Entry Row ───────────────────────────────────────────────────────────

class _SpinEntryRow extends StatelessWidget {
  final Map<String, dynamic> e;
  final NumberFormat fmt;
  const _SpinEntryRow({required this.e, required this.fmt});

  double _d(dynamic v) => double.tryParse(v?.toString() ?? '0') ?? 0;

  @override
  Widget build(BuildContext context) {
    final cost = _d(e['pipesCompleted']) * _d(e['ratePerPipe']);
    return Container(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
      decoration: const BoxDecoration(
        border: Border(bottom: BorderSide(color: Color(0xFFF1F5F9), width: 1)),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(e['pipeConfig'] ?? '',
                        style: const TextStyle(
                            fontSize: 13, fontWeight: FontWeight.w700,
                            color: Color(0xFF1E293B))),
                    const SizedBox(height: 3),
                    Text("\u20B9\u2009${_d(e['ratePerPipe']).toStringAsFixed(2)}/pipe",
                        style: const TextStyle(
                            fontSize: 11, color: Color(0xFF94A3B8))),
                  ],
                ),
              ),
              Text('\u20B9\u2009${fmt.format(cost)}',
                  style: const TextStyle(
                      fontSize: 15, fontWeight: FontWeight.w800,
                      color: Color(0xFF0F172A))),
            ],
          ),
          const SizedBox(height: 14),
          Row(children: [
            _chip('${e['pipesCompleted']} pipes', 'Spun', const Color(0xFF92400E)),
          ]),
        ],
      ),
    );
  }

  Widget _chip(String val, String lbl, Color fg) => Expanded(
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Text(val,
            textAlign: TextAlign.center,
            style: TextStyle(fontSize: 13, fontWeight: FontWeight.w700, color: fg)),
        Text(lbl,
            textAlign: TextAlign.center,
            style: const TextStyle(fontSize: 11, color: Color(0xFF94A3B8))),
      ],
    ),
  );
}
