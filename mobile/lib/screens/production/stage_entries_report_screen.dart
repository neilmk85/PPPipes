import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../providers/auth_provider.dart';
import '../../services/api_service.dart';
import '../../widgets/date_filter_dropdown.dart';

/// Production-entry report for a single stage (used for Winding 2 and Coating 2).
/// Lists every entry in the chosen period with processed / completed / rejected
/// pipes, and shows the contractor currently assigned to the process.
class StageEntriesReportScreen extends ConsumerStatefulWidget {
  final String stageType;
  final String title;
  final String processLabel;
  final Color color;
  final Color colorDark;

  const StageEntriesReportScreen({
    super.key,
    required this.stageType,
    required this.title,
    required this.processLabel,
    required this.color,
    required this.colorDark,
  });

  @override
  ConsumerState<StageEntriesReportScreen> createState() =>
      _StageEntriesReportScreenState();
}

class _StageEntriesReportScreenState
    extends ConsumerState<StageEntriesReportScreen> {
  List<Map<String, dynamic>> _rows = [];
  String _contractorName = '—';
  bool _loading = true;
  String? _error;

  BizDateFilter _dateFilter = BizDateFilter(
    preset: 'this_month',
    from: bizResolveFrom('this_month'),
    to: bizResolveTo('this_month'),
  );
  final LayerLink _layerLink = LayerLink();
  OverlayEntry? _overlayEntry;

  final _fmtInt = NumberFormat('#,##,##0', 'en_IN');
  final _dfmt = DateFormat('dd MMM yy');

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
    setState(() {
      _loading = true;
      _error = null;
    });
    try {
      final from = DateFormat('yyyy-MM-dd')
          .format(_dateFilter.from ?? bizResolveFrom('this_month'));
      final to =
          DateFormat('yyyy-MM-dd').format(_dateFilter.to ?? DateTime.now());
      final results = await Future.wait([
        ApiService().getProductionEntries(
            stageType: widget.stageType, from: from, to: to, size: 1000),
        ApiService().getContractorProcessAssignments(),
      ]);
      if (!mounted) return;
      setState(() {
        _rows = results[0]
            .map<Map<String, dynamic>>((r) => Map<String, dynamic>.from(r as Map))
            .toList();
        _contractorName = _currentContractorName(results[1]);
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = e.toString();
      });
    }
  }

  String _currentContractorName(List<dynamic> assignments) {
    final list = assignments
        .where((a) => a['processType'] == widget.stageType)
        .toList();
    if (list.isEmpty) return '—';
    list.sort((a, b) {
      final da = DateTime.tryParse(a['commencedAt']?.toString() ?? '') ??
          DateTime(2000);
      final db = DateTime.tryParse(b['commencedAt']?.toString() ?? '') ??
          DateTime(2000);
      return db.compareTo(da);
    });
    final c = list.first['contractor'];
    if (c is Map && c['name'] != null) return c['name'].toString();
    return '#${list.first['contractorId'] ?? '?'}';
  }

  void _toggleDropdown() {
    if (_overlayEntry != null) {
      _dismiss();
      return;
    }
    _overlayEntry = OverlayEntry(
      builder: (_) => BizDateDropdown(
        layerLink: _layerLink,
        filter: _dateFilter,
        onApply: (f) {
          setState(() => _dateFilter = f);
          _dismiss();
          _load();
        },
        onDismiss: _dismiss,
      ),
    );
    Overlay.of(context).insert(_overlayEntry!);
  }

  void _dismiss() {
    _overlayEntry?.remove();
    _overlayEntry = null;
  }

  int _n(dynamic v) => (v is num) ? v.toInt() : int.tryParse('${v ?? 0}') ?? 0;

  int get _totalCompleted =>
      _rows.fold(0, (s, r) => s + _n(r['pipesCompleted']));
  int get _totalRejected => _rows.fold(0, (s, r) => s + _n(r['pipesRejected']));

  @override
  Widget build(BuildContext context) {
    final perms = ref.watch(authProvider).user?.permissions ?? [];
    final canView = perms.isEmpty || perms.contains('VIEW_CONTRACTOR_COSTS');

    return Scaffold(
      backgroundColor: Colors.white,
      body: CustomScrollView(
        slivers: [
          SliverAppBar(
            pinned: true,
            toolbarHeight: 52,
            backgroundColor: widget.color,
            foregroundColor: Colors.white,
            elevation: 0,
            scrolledUnderElevation: 0,
            leading: IconButton(
              icon: const Icon(Icons.arrow_back),
              onPressed: () => Navigator.of(context).pop(),
            ),
            title: Text(widget.title,
                style: const TextStyle(
                    fontSize: 15,
                    fontWeight: FontWeight.w800,
                    letterSpacing: -0.3,
                    color: Colors.white)),
            actions: [
              CompositedTransformTarget(
                link: _layerLink,
                child: GestureDetector(
                  onTap: _toggleDropdown,
                  child: Padding(
                    padding: const EdgeInsets.only(right: 14),
                    child: Row(mainAxisSize: MainAxisSize.min, children: [
                      const Icon(Icons.calendar_today_outlined,
                          size: 14, color: Colors.white70),
                      const SizedBox(width: 5),
                      Text(
                        '${DateFormat('dd MMM').format(_dateFilter.from ?? bizResolveFrom('this_month'))}  –  ${DateFormat('dd MMM').format(_dateFilter.to ?? DateTime.now())}',
                        style: const TextStyle(
                            fontSize: 11,
                            color: Colors.white70,
                            fontWeight: FontWeight.w500),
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
                  Icon(Icons.error_outline,
                      size: 40, color: Colors.red.shade300),
                  const SizedBox(height: 8),
                  Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 24),
                    child: Text(_error!,
                        textAlign: TextAlign.center,
                        style: const TextStyle(color: Colors.red)),
                  ),
                  const SizedBox(height: 12),
                  TextButton(onPressed: _load, child: const Text('Retry')),
                ]),
              ),
            )
          else ...[
            SliverToBoxAdapter(child: _buildStats()),
            if (_rows.isEmpty)
              SliverFillRemaining(
                child: Center(
                  child: Text(
                      'No ${widget.processLabel} entries in this period',
                      style: const TextStyle(color: Color(0xFF94A3B8))),
                ),
              )
            else ...[
              SliverList(
                delegate: SliverChildBuilderDelegate(
                  (ctx, i) => _buildRow(_rows[i]),
                  childCount: _rows.length,
                ),
              ),
              SliverToBoxAdapter(child: _buildTotal()),
            ],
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
        gradient: LinearGradient(
            colors: [widget.color, widget.colorDark],
            begin: Alignment.topLeft,
            end: Alignment.bottomRight),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Row(
        children: [
          _summaryCell('Pipes Completed', _fmtInt.format(_totalCompleted),
              large: true),
          _vdiv,
          _summaryCell('Entries', '${_rows.length}'),
          _vdiv,
          _summaryCell('Contractor', _contractorName, small: true),
        ],
      ),
    );
  }

  Widget _summaryCell(String label, String value,
          {bool large = false, bool small = false}) =>
      Expanded(
        child: Column(children: [
          Text(value,
              textAlign: TextAlign.center,
              maxLines: 2,
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                  color: Colors.white,
                  fontSize: large ? 16 : (small ? 11.5 : 13),
                  fontWeight: FontWeight.w800)),
          const SizedBox(height: 2),
          Text(label,
              style: const TextStyle(color: Colors.white60, fontSize: 10)),
        ]),
      );

  Widget get _vdiv => Container(
      width: 1,
      height: 32,
      color: Colors.white24,
      margin: const EdgeInsets.symmetric(horizontal: 8));

  Widget _buildRow(Map<String, dynamic> r) {
    final dt = DateTime.tryParse('${r['entryDate'] ?? ''}');
    final order = r['productionOrder'];
    final cfg = r['pipeConfig'];
    final po = (order is Map ? order['poNumber'] : null)?.toString() ?? '—';
    final name = (cfg is Map ? cfg['name'] : null)?.toString() ?? '—';
    final dia = cfg is Map ? cfg['diameterMm'] : null;

    return Container(
      margin: const EdgeInsets.fromLTRB(16, 6, 16, 6),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(14),
        boxShadow: [
          BoxShadow(
              color: Colors.black.withValues(alpha: 0.05),
              blurRadius: 8,
              offset: const Offset(0, 2)),
        ],
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 14, 14, 10),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Text(dt != null ? _dfmt.format(dt) : '',
                        style: const TextStyle(
                            fontSize: 11, color: Color(0xFF94A3B8))),
                    const Spacer(),
                    Text(po,
                        style: TextStyle(
                            fontSize: 11,
                            fontWeight: FontWeight.w700,
                            color: widget.color)),
                  ],
                ),
                const SizedBox(height: 6),
                Text(name,
                    style: const TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w700,
                        color: Color(0xFF0F172A))),
                if (dia != null)
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text('Dia $dia mm',
                        style: const TextStyle(
                            fontSize: 11, color: Color(0xFF94A3B8))),
                  ),
              ],
            ),
          ),
          Container(
            decoration: const BoxDecoration(
              border: Border(
                top: BorderSide(color: Color(0xFFF1F5F9), width: 1),
              ),
            ),
            padding: const EdgeInsets.symmetric(vertical: 10),
            child: Row(
              children: [
                _stat('${_n(r['pipesProcessed'])}', 'Processed',
                    const Color(0xFF0F172A)),
                _divider,
                _stat('${_n(r['pipesCompleted'])}', 'Completed', widget.color),
                _divider,
                _stat('${_n(r['pipesRejected'])}', 'Rejected',
                    const Color(0xFFEF4444)),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildTotal() {
    return Container(
      margin: const EdgeInsets.fromLTRB(16, 10, 16, 0),
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
      decoration: BoxDecoration(
        color: widget.color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(14),
      ),
      child: Row(
        children: [
          const Text('Total Pipes Completed',
              style: TextStyle(
                  fontSize: 13,
                  fontWeight: FontWeight.w700,
                  color: Color(0xFF0F172A))),
          const Spacer(),
          Text(_fmtInt.format(_totalCompleted),
              style: TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w800,
                  color: widget.colorDark)),
          if (_totalRejected > 0) ...[
            const SizedBox(width: 10),
            Text('${_fmtInt.format(_totalRejected)} rejected',
                style: const TextStyle(
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                    color: Color(0xFFEF4444))),
          ],
        ],
      ),
    );
  }

  Widget _stat(String val, String lbl, Color valColor) => Expanded(
        child: Column(children: [
          Text(val,
              style: TextStyle(
                  fontSize: 15, fontWeight: FontWeight.w700, color: valColor)),
          const SizedBox(height: 3),
          Text(lbl,
              style: const TextStyle(fontSize: 11, color: Color(0xFF94A3B8))),
        ]),
      );

  Widget get _divider =>
      Container(width: 1, height: 28, color: const Color(0xFFE2E8F0));
}
