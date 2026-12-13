import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../providers/auth_provider.dart';
import '../../services/api_service.dart';
import '../../widgets/date_filter_dropdown.dart';

class FabricationReportScreen extends ConsumerStatefulWidget {
  const FabricationReportScreen({super.key});

  @override
  ConsumerState<FabricationReportScreen> createState() =>
      _FabricationReportScreenState();
}

class _FabricationReportScreenState
    extends ConsumerState<FabricationReportScreen> {
  static const _color = Color(0xFF3B82F6);
  static const _colorDark = Color(0xFF1D4ED8);

  List<Map<String, dynamic>> _rows = [];
  bool _loading = true;
  String? _error;

  BizDateFilter _dateFilter = BizDateFilter(
    preset: 'this_month',
    from: bizResolveFrom('this_month'),
    to: bizResolveTo('this_month'),
  );
  final LayerLink _layerLink = LayerLink();
  OverlayEntry? _overlayEntry;

  final _fmt = NumberFormat('#,##,##0.00', 'en_IN');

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
      final from = DateFormat('yyyy-MM-dd').format(
          _dateFilter.from ?? bizResolveFrom('this_month'));
      final to = DateFormat('yyyy-MM-dd').format(
          _dateFilter.to ?? DateTime.now());
      final raw = await ApiService().getContractorCosts(from: from, to: to);
      setState(() {
        _rows = raw
            .where((r) => (r['fabPipesCompleted'] ?? 0) > 0)
            .map<Map<String, dynamic>>((r) => Map<String, dynamic>.from(r))
            .toList();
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

  double get _total => _rows.fold(0, (s, r) => s + _d(r['fabCost']));
  int get _pipes => _rows.fold(0, (s, r) => s + (r['fabPipesCompleted'] as int? ?? 0));
  double get _rate {
    final row = _rows.firstWhere((r) => _d(r['fabRateKg']) > 0, orElse: () => {});
    return _d(row['fabRateKg']);
  }

  @override
  Widget build(BuildContext context) {
    final perms = ref.watch(authProvider).user?.permissions ?? [];
    final canView = perms.isEmpty || perms.contains('VIEW_CONTRACTOR_COSTS');

    return Scaffold(
      backgroundColor: const Color(0xFFF9FAFB),
      body: CustomScrollView(
        slivers: [
          SliverAppBar(
            pinned: true,
            toolbarHeight: 52,
            backgroundColor: _color,
            foregroundColor: Colors.white,
            elevation: 0,
            scrolledUnderElevation: 0,
            leading: IconButton(
              icon: const Icon(Icons.arrow_back),
              onPressed: () => Navigator.of(context).pop(),
            ),
            title: const Text('Fabrication Report',
                style: TextStyle(fontSize: 15, fontWeight: FontWeight.w800,
                    letterSpacing: -0.3, color: Colors.white)),
            actions: [
              CompositedTransformTarget(
                link: _layerLink,
                child: GestureDetector(
                  onTap: _toggleDropdown,
                  child: Padding(
                    padding: const EdgeInsets.only(right: 14),
                    child: Row(mainAxisSize: MainAxisSize.min, children: [
                      const Icon(Icons.calendar_today_outlined, size: 14, color: Colors.white70),
                      const SizedBox(width: 5),
                      Text(
                        '${DateFormat('dd MMM').format(_dateFilter.from ?? bizResolveFrom('this_month'))}  –  ${DateFormat('dd MMM').format(_dateFilter.to ?? DateTime.now())}',
                        style: const TextStyle(fontSize: 11, color: Colors.white70, fontWeight: FontWeight.w500),
                      ),
                    ]),
                  ),
                ),
              ),
            ],
          ),
          if (!canView)
            const SliverFillRemaining(
              child: Center(
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  Icon(Icons.lock_outline, size: 40, color: Color(0xFF94A3B8)),
                  SizedBox(height: 8),
                  Text('No access to contractor reports',
                      style: TextStyle(color: Color(0xFF64748B))),
                ]),
              ),
            )
          else if (_loading)
            const SliverFillRemaining(
                child: Center(child: CircularProgressIndicator()))
          else if (_error != null)
            SliverFillRemaining(
              child: Center(
                child: Column(mainAxisSize: MainAxisSize.min, children: [
                  Icon(Icons.error_outline, size: 40, color: Colors.red.shade300),
                  const SizedBox(height: 8),
                  Text(_error!, textAlign: TextAlign.center,
                      style: const TextStyle(color: Colors.red)),
                  const SizedBox(height: 12),
                  TextButton(onPressed: _load, child: const Text('Retry')),
                ]),
              ),
            )
          else ...[
            SliverToBoxAdapter(child: _buildStats()),
            if (_rows.isEmpty)
              const SliverFillRemaining(
                child: Center(
                  child: Text('No fabrication entries in this period',
                      style: TextStyle(color: Color(0xFF94A3B8))),
                ),
              )
            else
              SliverList(
                delegate: SliverChildBuilderDelegate(
                  (ctx, i) => _buildRow(ctx, _rows[i]),
                  childCount: _rows.length,
                ),
              ),
            const SliverToBoxAdapter(child: SizedBox(height: 24)),
          ],
        ],
      ),
    );
  }

  Widget _buildStats() {
    return Container(
      margin: const EdgeInsets.fromLTRB(16, 12, 16, 4),
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        gradient: const LinearGradient(colors: [_color, _colorDark],
            begin: Alignment.topLeft, end: Alignment.bottomRight),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Row(
        children: [
          _summaryCell('Total', '₹${_fmt.format(_total)}', large: true),
          _vdiv,
          _summaryCell('Pipes', '$_pipes'),
          _vdiv,
          _summaryCell('Rate', _rate > 0 ? '₹${_rate.toStringAsFixed(2)}/kg' : '—'),
        ],
      ),
    );
  }

  Widget _summaryCell(String label, String value, {bool large = false}) => Expanded(
        child: Column(children: [
          Text(value,
              style: TextStyle(
                  color: Colors.white,
                  fontSize: large ? 16 : 13,
                  fontWeight: FontWeight.w800)),
          const SizedBox(height: 2),
          Text(label,
              style: const TextStyle(color: Colors.white60, fontSize: 10)),
        ]),
      );

  Widget get _vdiv => Container(width: 1, height: 32, color: Colors.white24,
      margin: const EdgeInsets.symmetric(horizontal: 8));

  Widget _buildRow(BuildContext context, Map<String, dynamic> r) {
    final pipes = r['fabPipesCompleted'] as int? ?? 0;
    final kgPerPipe = _d(r['fabKgPerPipe']);
    final rateKg = _d(r['fabRateKg']);
    final cost = _d(r['fabCost']);
    final totalKg = kgPerPipe * pipes;

    return Container(
      margin: const EdgeInsets.fromLTRB(16, 6, 16, 6),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(14),
        boxShadow: [
          BoxShadow(color: Colors.black.withValues(alpha: 0.05),
              blurRadius: 8, offset: const Offset(0, 2)),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // ── Pipe name + diameter inline ──
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 14, 14, 10),
            child: RichText(
              text: TextSpan(children: [
                TextSpan(
                  text: r['pipeConfig'] ?? '',
                  style: const TextStyle(
                      fontSize: 14, fontWeight: FontWeight.w700,
                      color: Color(0xFF0F172A)),
                ),
                if (r['diameterMm'] != null)
                  TextSpan(
                    text: '  ⌀${r['diameterMm']}mm',
                    style: const TextStyle(
                        fontSize: 12, fontWeight: FontWeight.w500,
                        color: Color(0xFF94A3B8)),
                  ),
              ]),
            ),
          ),
          // ── Stats row ──
          Container(
            decoration: const BoxDecoration(
              border: Border.symmetric(
                horizontal: BorderSide(color: Color(0xFFF1F5F9), width: 1),
              ),
            ),
            padding: const EdgeInsets.symmetric(vertical: 10),
            child: Row(
              children: [
                _stat('$pipes', 'Pipes Fabricated'),
                _divider,
                _stat('${kgPerPipe.toStringAsFixed(1)} kg', 'Per Pipe'),
                _divider,
                _stat('${totalKg.toStringAsFixed(0)} kg', 'Total Weight'),
              ],
            ),
          ),
          // ── Cost row ──
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 10, 14, 14),
            child: Row(
              children: [
                          RichText(
                  text: TextSpan(children: [
                    TextSpan(
                      text: '₹ ${rateKg.toStringAsFixed(2)}/kg',
                      style: const TextStyle(
                          fontSize: 13, fontWeight: FontWeight.w700,
                          color: Color(0xFF374151)),
                    ),
                    const TextSpan(
                      text: '  ×  ',
                      style: TextStyle(fontSize: 13, color: Color(0xFF94A3B8)),
                    ),
                    TextSpan(
                      text: '${totalKg.toStringAsFixed(0)} kg',
                      style: const TextStyle(
                          fontSize: 13, fontWeight: FontWeight.w700,
                          color: Color(0xFF374151)),
                    ),
                  ]),
                ),
                const Spacer(),
                Text('₹ ${_fmt.format(cost)}',
                    style: const TextStyle(
                        fontSize: 15, fontWeight: FontWeight.w800,
                        color: Color(0xFF0F172A))),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _stat(String val, String lbl) => Expanded(
        child: Column(children: [
          Text(val,
              style: const TextStyle(
                  fontSize: 15, fontWeight: FontWeight.w700,
                  color: Color(0xFF0F172A))),
          const SizedBox(height: 3),
          Text(lbl,
              style: const TextStyle(fontSize: 11, color: Color(0xFF94A3B8))),
        ]),
      );

  Widget get _divider =>
      Container(width: 1, height: 28, color: const Color(0xFFE2E8F0));
}
