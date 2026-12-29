import '../../utils/parse.dart' as p;
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:intl/intl.dart';

import '../../providers/auth_provider.dart';
import '../../services/api_service.dart';

// ---- Debtors Screen ----

class DebtorsScreen extends ConsumerStatefulWidget {
  const DebtorsScreen({super.key});

  @override
  ConsumerState<DebtorsScreen> createState() => _DebtorsScreenState();
}

class _DebtorsScreenState extends ConsumerState<DebtorsScreen> {
  static const _color = Color(0xFF7C3AED); // web violet-600
  static const _colorDark = Color(0xFF2563EB); // web blue-600

  List<dynamic> _items = [];
  bool _loading = true;
  String? _error;
  bool _showSearch = false;
  String _query = '';
  final _searchCtrl = TextEditingController();
  final Set<int> _expanded = {};
  DateTimeRange _range = DateTimeRange(
    start: DateTime.now().subtract(const Duration(days: 30)),
    end: DateTime.now(),
  );
  final _fmt = NumberFormat.currency(locale: 'en_IN', symbol: '₹', decimalDigits: 0);

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() { _loading = true; _error = null; });
    try {
      final from = DateFormat('yyyy-MM-dd').format(_range.start);
      final to = DateFormat('yyyy-MM-dd').format(_range.end);
      final outletId = ref.read(authProvider).user?.outletId ?? 0;
      final data = await ApiService().getDebtorsLedger(from, to, outletId);
      setState(() { _items = data; _loading = false; });
    } catch (e) {
      setState(() { _loading = false; _error = e.toString(); });
    }
  }

  Future<void> _pickRange() async {
    final picked = await showDateRangePicker(
      context: context,
      firstDate: DateTime(2020),
      lastDate: DateTime.now(),
      initialDateRange: _range,
    );
    if (picked != null) {
      setState(() => _range = picked);
      _load();
    }
  }

  List<dynamic> get _filtered {
    if (_query.isEmpty) return _items;
    final q = _query.toLowerCase();
    return _items.where((item) =>
      (item['customerName'] ?? item['name'] ?? '').toString().toLowerCase().contains(q) ||
      (item['phone'] ?? '').toString().contains(q) ||
      (item['gstin'] ?? '').toString().toLowerCase().contains(q)
    ).toList();
  }

  double get _totalDue      => _items.fold(0.0, (sum, item) => sum + p.d(item['outstanding'] ?? item['outstandingAmount']));
  double get _totalInvoiced => _items.fold(0.0, (sum, item) => sum + p.d(item['totalInvoiced'] ?? item['totalBilled']));
  double get _totalPaid     => _items.fold(0.0, (sum, item) => sum + p.d(item['totalPaid']));

  @override
  Widget build(BuildContext context) {
    final filtered = _filtered;
    return Scaffold(
      backgroundColor: const Color(0xFFF9FAFB),
      body: CustomScrollView(slivers: [
        SliverAppBar(
          pinned: true,
          expandedHeight: 120,
          toolbarHeight: 46,
          backgroundColor: Colors.transparent,
          foregroundColor: Colors.white,
          elevation: 0,
          scrolledUnderElevation: 0,
          leading: IconButton(
            icon: const Icon(Icons.arrow_back),
            onPressed: () => Navigator.pop(context),
          ),
          title: const Text(
            'Debtors Ledger',
            style: TextStyle(fontFamily: 'Roboto', fontSize: 16, fontWeight: FontWeight.w500, color: Colors.white),
          ),
          actions: [
            IconButton(icon: const Icon(Icons.date_range, color: Colors.white), onPressed: _pickRange),
            IconButton(icon: const Icon(Icons.refresh, color: Colors.white), onPressed: _load),
          ],
          flexibleSpace: FlexibleSpaceBar(
            collapseMode: CollapseMode.pin,
            background: Container(
              decoration: const BoxDecoration(
                gradient: LinearGradient(
                  colors: [_color, _colorDark],
                  begin: Alignment.topLeft,
                  end: Alignment.bottomRight,
                ),
              ),
              child: Stack(children: [
                Align(
                  alignment: Alignment.bottomLeft,
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(6, 0, 6, 10),
                    child: Row(children: [
                      _hStat('${_items.length}', 'Parties'),
                      _hStat(_fmt.format(_totalInvoiced), 'Invoiced'),
                      _hStat(_fmt.format(_totalPaid), 'Received'),
                      _hStat(_fmt.format(_totalDue), 'Outstanding'),
                    ]),
                  ),
                ),
              ]),
            ),
          ),
        ),
        if (_loading)
          const SliverFillRemaining(child: Center(child: CircularProgressIndicator()))
        else if (_error != null)
          SliverFillRemaining(
            child: Center(child: Column(mainAxisSize: MainAxisSize.min, children: [
              const Icon(Icons.error_outline, size: 48, color: Colors.red),
              const SizedBox(height: 12),
              Text(_error!),
              const SizedBox(height: 16),
              FilledButton(onPressed: _load,
                style: FilledButton.styleFrom(backgroundColor: _color),
                child: const Text('Retry')),
            ])),
          )
        else if (filtered.isEmpty)
          SliverFillRemaining(
            child: Center(child: Column(mainAxisSize: MainAxisSize.min, children: [
              Icon(Icons.account_balance_wallet_outlined, size: 48, color: Colors.grey.shade300),
              const SizedBox(height: 12),
              Text(
                _query.isNotEmpty ? 'No debtors match your search' : 'No debtors in this period',
                style: TextStyle(color: Colors.grey.shade500, fontWeight: FontWeight.w600),
              ),
            ])),
          )
        else
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(12, 4, 12, 100),
            sliver: SliverList(
              delegate: SliverChildBuilderDelegate(
                (ctx, i) => _DebtorCard(
                  item: filtered[i] as Map<String, dynamic>,
                  fmt: _fmt,
                  color: _color,
                  expanded: _expanded.contains(i),
                  onToggle: () => setState(() {
                    if (_expanded.contains(i)) _expanded.remove(i);
                    else _expanded.add(i);
                  }),
                ),
                childCount: filtered.length,
              ),
            ),
          ),
      ]),
      bottomNavigationBar: _buildFloatingNav(),
    );
  }

  Widget _buildFloatingNav() {
    return Container(
      color: Colors.transparent,
      child: SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 6, 20, 14),
            child: Container(
              height: 64,
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: BorderRadius.circular(32),
                boxShadow: [
                  BoxShadow(color: Colors.black.withValues(alpha: 0.13), blurRadius: 24, spreadRadius: -2, offset: const Offset(0, 6)),
                  BoxShadow(color: _color.withValues(alpha: 0.12), blurRadius: 40, offset: const Offset(0, 10)),
                ],
              ),
              clipBehavior: Clip.hardEdge,
              child: AnimatedSwitcher(
                duration: const Duration(milliseconds: 260),
                transitionBuilder: (child, anim) => FadeTransition(opacity: anim, child: child),
                child: _showSearch ? _buildSearchExpanded() : _buildNavItems(),
              ),
            ),
          ),
        ]),
      ),
    );
  }

  Widget _buildSearchExpanded() {
    return Row(key: const ValueKey('dsearch'), children: [
      Container(
        margin: const EdgeInsets.all(8),
        width: 48, height: 48,
        decoration: const BoxDecoration(
          gradient: LinearGradient(colors: [_color, _colorDark], begin: Alignment.topLeft, end: Alignment.bottomRight),
          borderRadius: BorderRadius.all(Radius.circular(24)),
        ),
        child: const Icon(Icons.search, color: Colors.white, size: 20),
      ),
      Expanded(
        child: TextField(
          controller: _searchCtrl,
          autofocus: true,
          style: const TextStyle(fontSize: 14, color: Color(0xFF1E293B)),
          onChanged: (v) => setState(() => _query = v),
          decoration: InputDecoration(
            hintText: 'Search debtors…',
            hintStyle: TextStyle(color: Colors.grey.shade400, fontSize: 13),
            border: InputBorder.none, isDense: true,
          ),
        ),
      ),
      GestureDetector(
        onTap: () => setState(() { _showSearch = false; _query = ''; _searchCtrl.clear(); }),
        child: Container(
          margin: const EdgeInsets.all(10),
          width: 40, height: 40,
          decoration: BoxDecoration(color: Colors.grey.shade100, borderRadius: BorderRadius.circular(20)),
          child: const Icon(Icons.close, size: 18, color: Color(0xFF64748B)),
        ),
      ),
    ]);
  }

  Widget _buildNavItems() {
    return Row(key: const ValueKey('dnav'), children: [
      _floatItem(icon: Icons.search, label: 'Search', active: false, onTap: () => setState(() => _showSearch = true)),
      _floatItem(icon: Icons.account_balance_wallet_outlined, label: 'All', active: true, onTap: () {}),
    ]);
  }

  Widget _floatItem({required IconData icon, required String label, required bool active, required VoidCallback onTap}) {
    return Expanded(
      child: GestureDetector(
        onTap: onTap,
        behavior: HitTestBehavior.opaque,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 220),
          curve: Curves.easeInOut,
          margin: const EdgeInsets.all(6),
          decoration: active
              ? const BoxDecoration(
                  gradient: LinearGradient(colors: [_color, _colorDark], begin: Alignment.topLeft, end: Alignment.bottomRight),
                  borderRadius: BorderRadius.all(Radius.circular(26)))
              : null,
          child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
            Icon(icon, size: 22, color: active ? Colors.white : const Color(0xFF94A3B8)),
            const SizedBox(height: 3),
            Text(label, style: TextStyle(
              fontSize: 9.5,
              fontWeight: active ? FontWeight.w700 : FontWeight.w500,
              color: active ? Colors.white : const Color(0xFF94A3B8),
              letterSpacing: 0.2,
            )),
          ]),
        ),
      ),
    );
  }

  Widget _hStat(String value, String label) => Expanded(
    child: Column(mainAxisSize: MainAxisSize.min, children: [
      FittedBox(fit: BoxFit.scaleDown, child: Text(value, style: const TextStyle(fontFamily: 'Roboto', fontSize: 14.5, fontWeight: FontWeight.w500, color: Colors.white))),
      const SizedBox(height: 2),
      Text(label, style: const TextStyle(fontFamily: 'Roboto', fontSize: 11, fontWeight: FontWeight.w400, color: Color(0xFFE5E7EB)), textAlign: TextAlign.center),
    ]),
  );
}

// ---- Creditor Screen ----

class CreditorScreen extends ConsumerStatefulWidget {
  const CreditorScreen({super.key});

  @override
  ConsumerState<CreditorScreen> createState() => _CreditorScreenState();
}

class _CreditorScreenState extends ConsumerState<CreditorScreen> {
  static const _color = Color(0xFF7C3AED); // web violet-600
  static const _colorDark = Color(0xFF2563EB); // web blue-600

  List<dynamic> _items = [];
  bool _loading = true;
  String? _error;
  bool _showSearch = false;
  String _query = '';
  final _searchCtrl = TextEditingController();
  final Set<int> _expanded = {};
  DateTimeRange _range = DateTimeRange(
    start: DateTime.now().subtract(const Duration(days: 30)),
    end: DateTime.now(),
  );
  final _fmt = NumberFormat.currency(locale: 'en_IN', symbol: '₹', decimalDigits: 0);

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    setState(() { _loading = true; _error = null; });
    try {
      final from = DateFormat('yyyy-MM-dd').format(_range.start);
      final to = DateFormat('yyyy-MM-dd').format(_range.end);
      final outletId = ref.read(authProvider).user?.outletId ?? 0;
      final data = await ApiService().getCreditorsLedger(from, to, outletId);
      setState(() { _items = data; _loading = false; });
    } catch (e) {
      setState(() { _loading = false; _error = e.toString(); });
    }
  }

  Future<void> _pickRange() async {
    final picked = await showDateRangePicker(
      context: context,
      firstDate: DateTime(2020),
      lastDate: DateTime.now(),
      initialDateRange: _range,
    );
    if (picked != null) {
      setState(() => _range = picked);
      _load();
    }
  }

  List<dynamic> get _filtered {
    if (_query.isEmpty) return _items;
    final q = _query.toLowerCase();
    return _items.where((item) =>
      (item['vendorName'] ?? item['supplierName'] ?? item['name'] ?? '').toString().toLowerCase().contains(q) ||
      (item['phone'] ?? '').toString().contains(q) ||
      (item['gstin'] ?? '').toString().toLowerCase().contains(q)
    ).toList();
  }

  double get _totalDue     => _items.fold(0.0, (sum, item) => sum + p.d(item['outstanding'] ?? item['outstandingAmount']));
  double get _totalBilled  => _items.fold(0.0, (sum, item) => sum + p.d(item['totalBilled']));
  double get _totalPaid    => _items.fold(0.0, (sum, item) => sum + p.d(item['totalPaid']));

  @override
  Widget build(BuildContext context) {
    final filtered = _filtered;
    return Scaffold(
      backgroundColor: const Color(0xFFF9FAFB),
      body: CustomScrollView(slivers: [
        SliverAppBar(
          pinned: true,
          expandedHeight: 120,
          toolbarHeight: 46,
          backgroundColor: Colors.transparent,
          foregroundColor: Colors.white,
          elevation: 0,
          scrolledUnderElevation: 0,
          leading: IconButton(
            icon: const Icon(Icons.arrow_back),
            onPressed: () => Navigator.pop(context),
          ),
          title: const Text(
            'Creditors Ledger',
            style: TextStyle(fontFamily: 'Roboto', fontSize: 16, fontWeight: FontWeight.w500, color: Colors.white),
          ),
          actions: [
            IconButton(icon: const Icon(Icons.date_range, color: Colors.white), onPressed: _pickRange),
            IconButton(icon: const Icon(Icons.refresh, color: Colors.white), onPressed: _load),
          ],
          flexibleSpace: FlexibleSpaceBar(
            collapseMode: CollapseMode.pin,
            background: Container(
              decoration: const BoxDecoration(
                gradient: LinearGradient(
                  colors: [_color, _colorDark],
                  begin: Alignment.topLeft,
                  end: Alignment.bottomRight,
                ),
              ),
              child: Stack(children: [
                Align(
                  alignment: Alignment.bottomLeft,
                  child: Padding(
                    padding: const EdgeInsets.fromLTRB(6, 0, 6, 10),
                    child: Row(children: [
                      _hStat('${_items.length}', 'Parties'),
                      _hStat(_fmt.format(_totalBilled), 'Billed'),
                      _hStat(_fmt.format(_totalPaid), 'Paid'),
                      _hStat(_fmt.format(_totalDue), 'Outstanding'),
                    ]),
                  ),
                ),
              ]),
            ),
          ),
        ),
        if (_loading)
          const SliverFillRemaining(child: Center(child: CircularProgressIndicator()))
        else if (_error != null)
          SliverFillRemaining(
            child: Center(child: Column(mainAxisSize: MainAxisSize.min, children: [
              const Icon(Icons.error_outline, size: 48, color: Colors.red),
              const SizedBox(height: 12),
              Text(_error!),
              const SizedBox(height: 16),
              FilledButton(onPressed: _load,
                style: FilledButton.styleFrom(backgroundColor: _color),
                child: const Text('Retry')),
            ])),
          )
        else if (filtered.isEmpty)
          SliverFillRemaining(
            child: Center(child: Column(mainAxisSize: MainAxisSize.min, children: [
              Icon(Icons.account_balance_wallet_outlined, size: 48, color: Colors.grey.shade300),
              const SizedBox(height: 12),
              Text(
                _query.isNotEmpty ? 'No creditors match your search' : 'No creditors in this period',
                style: TextStyle(color: Colors.grey.shade500, fontWeight: FontWeight.w600),
              ),
            ])),
          )
        else
          SliverPadding(
            padding: const EdgeInsets.fromLTRB(12, 4, 12, 100),
            sliver: SliverList(
              delegate: SliverChildBuilderDelegate(
                (ctx, i) => _CreditorCard(
                  item: filtered[i] as Map<String, dynamic>,
                  fmt: _fmt,
                  color: _color,
                  expanded: _expanded.contains(i),
                  onToggle: () => setState(() {
                    if (_expanded.contains(i)) _expanded.remove(i);
                    else _expanded.add(i);
                  }),
                ),
                childCount: filtered.length,
              ),
            ),
          ),
      ]),
      bottomNavigationBar: _buildFloatingNav(),
    );
  }

  Widget _buildFloatingNav() {
    return Container(
      color: Colors.transparent,
      child: SafeArea(
        child: Column(mainAxisSize: MainAxisSize.min, children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 6, 20, 14),
            child: Container(
              height: 64,
              decoration: BoxDecoration(
                color: Colors.white,
                borderRadius: BorderRadius.circular(32),
                boxShadow: [
                  BoxShadow(color: Colors.black.withValues(alpha: 0.13), blurRadius: 24, spreadRadius: -2, offset: const Offset(0, 6)),
                  BoxShadow(color: _color.withValues(alpha: 0.12), blurRadius: 40, offset: const Offset(0, 10)),
                ],
              ),
              clipBehavior: Clip.hardEdge,
              child: AnimatedSwitcher(
                duration: const Duration(milliseconds: 260),
                transitionBuilder: (child, anim) => FadeTransition(opacity: anim, child: child),
                child: _showSearch ? _buildSearchExpanded() : _buildNavItems(),
              ),
            ),
          ),
        ]),
      ),
    );
  }

  Widget _buildSearchExpanded() {
    return Row(key: const ValueKey('csearch'), children: [
      Container(
        margin: const EdgeInsets.all(8),
        width: 48, height: 48,
        decoration: const BoxDecoration(
          gradient: LinearGradient(colors: [_color, _colorDark], begin: Alignment.topLeft, end: Alignment.bottomRight),
          borderRadius: BorderRadius.all(Radius.circular(24)),
        ),
        child: const Icon(Icons.search, color: Colors.white, size: 20),
      ),
      Expanded(
        child: TextField(
          controller: _searchCtrl,
          autofocus: true,
          style: const TextStyle(fontSize: 14, color: Color(0xFF1E293B)),
          onChanged: (v) => setState(() => _query = v),
          decoration: InputDecoration(
            hintText: 'Search creditors…',
            hintStyle: TextStyle(color: Colors.grey.shade400, fontSize: 13),
            border: InputBorder.none, isDense: true,
          ),
        ),
      ),
      GestureDetector(
        onTap: () => setState(() { _showSearch = false; _query = ''; _searchCtrl.clear(); }),
        child: Container(
          margin: const EdgeInsets.all(10),
          width: 40, height: 40,
          decoration: BoxDecoration(color: Colors.grey.shade100, borderRadius: BorderRadius.circular(20)),
          child: const Icon(Icons.close, size: 18, color: Color(0xFF64748B)),
        ),
      ),
    ]);
  }

  Widget _buildNavItems() {
    return Row(key: const ValueKey('cnav'), children: [
      _floatItem(icon: Icons.search, label: 'Search', active: false, onTap: () => setState(() => _showSearch = true)),
      _floatItem(icon: Icons.account_balance_wallet_outlined, label: 'All', active: true, onTap: () {}),
    ]);
  }

  Widget _floatItem({required IconData icon, required String label, required bool active, required VoidCallback onTap}) {
    return Expanded(
      child: GestureDetector(
        onTap: onTap,
        behavior: HitTestBehavior.opaque,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 220),
          curve: Curves.easeInOut,
          margin: const EdgeInsets.all(6),
          decoration: active
              ? const BoxDecoration(
                  gradient: LinearGradient(colors: [_color, _colorDark], begin: Alignment.topLeft, end: Alignment.bottomRight),
                  borderRadius: BorderRadius.all(Radius.circular(26)))
              : null,
          child: Column(mainAxisAlignment: MainAxisAlignment.center, children: [
            Icon(icon, size: 22, color: active ? Colors.white : const Color(0xFF94A3B8)),
            const SizedBox(height: 3),
            Text(label, style: TextStyle(
              fontSize: 9.5,
              fontWeight: active ? FontWeight.w700 : FontWeight.w500,
              color: active ? Colors.white : const Color(0xFF94A3B8),
              letterSpacing: 0.2,
            )),
          ]),
        ),
      ),
    );
  }

  Widget _hStat(String value, String label) => Expanded(
    child: Column(mainAxisSize: MainAxisSize.min, children: [
      FittedBox(fit: BoxFit.scaleDown, child: Text(value, style: const TextStyle(fontFamily: 'Roboto', fontSize: 14.5, fontWeight: FontWeight.w500, color: Colors.white))),
      const SizedBox(height: 2),
      Text(label, style: const TextStyle(fontFamily: 'Roboto', fontSize: 11, fontWeight: FontWeight.w400, color: Color(0xFFE5E7EB)), textAlign: TextAlign.center),
    ]),
  );
}

// ---- Shared Party Card with Aging ----

String _agingLabel(int days) {
  if (days <= 0)  return 'Current';
  if (days <= 30) return '1-30d';
  if (days <= 60) return '31-60d';
  if (days <= 90) return '61-90d';
  return '90+ d';
}

// ---- Sober party card (shared by Debtors and Creditors) ----

const _ink    = Color(0xFF111827); // near-black text
const _body   = Color(0xFF374151); // dark gray
const _muted  = Color(0xFF6B7280); // mid gray
const _line   = Color(0xFFE5E7EB); // light gray border

class _PartyCard extends StatelessWidget {
  final String name;
  final String? phone;
  final double outstanding;
  final String amountLabel;
  final double billed;
  final String billedLabel;
  final double paid;
  final List<(String, double)> aging;
  final List<Widget> rows;
  final String rowsTitle;
  final NumberFormat fmt;
  final bool expanded;
  final VoidCallback onToggle;

  const _PartyCard({
    required this.name,
    required this.phone,
    required this.outstanding,
    required this.amountLabel,
    required this.billed,
    required this.billedLabel,
    required this.paid,
    required this.aging,
    required this.rows,
    required this.rowsTitle,
    required this.fmt,
    required this.expanded,
    required this.onToggle,
  });

  @override
  Widget build(BuildContext context) {
    final agingText = aging.where((a) => a.$2 > 0).map((a) => '${a.$1} ${fmt.format(a.$2)}').join('   ·   ');
    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(6),
        border: Border.all(color: _line),
      ),
      child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
        InkWell(
          onTap: rows.isNotEmpty ? onToggle : null,
          borderRadius: BorderRadius.circular(6),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(14, 12, 12, 12),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                Expanded(
                  child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Text(name, style: const TextStyle(fontWeight: FontWeight.w600, fontSize: 14.5, color: _ink)),
                    if (phone != null && phone!.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 2),
                        child: Text(phone!, style: const TextStyle(fontSize: 12, color: _muted)),
                      ),
                  ]),
                ),
                const SizedBox(width: 8),
                Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
                  Text(fmt.format(outstanding),
                      style: const TextStyle(fontWeight: FontWeight.w700, fontSize: 15, color: _ink)),
                  Text(amountLabel, style: const TextStyle(fontSize: 11, color: _muted)),
                ]),
                if (rows.isNotEmpty)
                  Icon(expanded ? Icons.expand_less : Icons.expand_more, color: _muted, size: 20),
              ]),
              if (billed > 0 || paid > 0) ...[
                const SizedBox(height: 8),
                Text('$billedLabel ${fmt.format(billed)}   ·   Paid ${fmt.format(paid)}',
                    style: const TextStyle(fontSize: 12.5, color: _body)),
              ],
              if (agingText.isNotEmpty) ...[
                const SizedBox(height: 4),
                Text('Aging: $agingText', style: const TextStyle(fontSize: 12, color: _muted)),
              ],
            ]),
          ),
        ),
        if (expanded && rows.isNotEmpty) ...[
          const Divider(height: 1, color: _line),
          Padding(
            padding: const EdgeInsets.fromLTRB(14, 8, 12, 10),
            child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
              Text(rowsTitle, style: const TextStyle(fontSize: 11.5, fontWeight: FontWeight.w600, color: _muted)),
              const SizedBox(height: 4),
              ...rows,
            ]),
          ),
        ],
      ]),
    );
  }
}

class _DebtorCard extends StatelessWidget {
  final Map<String, dynamic> item;
  final NumberFormat fmt;
  final Color color;
  final bool expanded;
  final VoidCallback onToggle;

  const _DebtorCard({
    required this.item,
    required this.fmt,
    required this.color,
    required this.expanded,
    required this.onToggle,
  });

  @override
  Widget build(BuildContext context) {
    final invoices = (item['invoices'] as List?) ?? [];
    return _PartyCard(
      name: '${item['customerName'] ?? item['name'] ?? 'Unknown'}',
      phone: item['phone']?.toString(),
      outstanding: p.d(item['outstanding'] ?? item['outstandingAmount']),
      amountLabel: 'Receivable',
      billed: p.d(item['totalInvoiced'] ?? item['totalBilled']),
      billedLabel: 'Invoiced',
      paid: p.d(item['totalPaid']),
      aging: [
        ('Current', p.d(item['current'])),
        ('1-30d', p.d(item['days1_30'])),
        ('31-60d', p.d(item['days31_60'])),
        ('61-90d', p.d(item['days61_90'])),
        ('90+d', p.d(item['days90plus'])),
      ],
      rows: [for (final i in invoices) _InvoiceRow(inv: i as Map<String, dynamic>, fmt: fmt)],
      rowsTitle: 'Invoices',
      fmt: fmt,
      expanded: expanded,
      onToggle: onToggle,
    );
  }
}

class _CreditorCard extends StatelessWidget {
  final Map<String, dynamic> item;
  final NumberFormat fmt;
  final Color color;
  final bool expanded;
  final VoidCallback onToggle;

  const _CreditorCard({
    required this.item,
    required this.fmt,
    required this.color,
    required this.expanded,
    required this.onToggle,
  });

  @override
  Widget build(BuildContext context) {
    final bills = (item['bills'] as List?) ?? [];
    return _PartyCard(
      name: '${item['vendorName'] ?? item['supplierName'] ?? item['name'] ?? 'Unknown'}',
      phone: item['phone']?.toString(),
      outstanding: p.d(item['outstanding'] ?? item['outstandingAmount']),
      amountLabel: 'Payable',
      billed: p.d(item['totalBilled']),
      billedLabel: 'Billed',
      paid: p.d(item['totalPaid']),
      aging: [
        ('Current', p.d(item['current'])),
        ('1-30d', p.d(item['days1_30'])),
        ('31-60d', p.d(item['days31_60'])),
        ('61-90d', p.d(item['days61_90'])),
        ('90+d', p.d(item['days90plus'])),
      ],
      rows: [for (final b in bills) _BillRow(bill: b as Map<String, dynamic>, fmt: fmt)],
      rowsTitle: 'Bills',
      fmt: fmt,
      expanded: expanded,
      onToggle: onToggle,
    );
  }
}

class _InvoiceRow extends StatelessWidget {
  final Map<String, dynamic> inv;
  final NumberFormat fmt;
  const _InvoiceRow({required this.inv, required this.fmt});

  @override
  Widget build(BuildContext context) {
    final no = inv['invoiceNumber'] ?? inv['invoiceNo'] ?? inv['refNo'] ?? '';
    final date = _shortDate(inv['issueDate'] ?? inv['date'] ?? '');
    final due = _shortDate(inv['dueDate'] ?? '');
    final outstanding = p.d(inv['outstanding'] ?? inv['outstandingAmount']);
    final total = p.d(inv['totalAmount'] ?? inv['amount']);
    final days = (inv['daysOverdue'] as num?)?.toInt() ?? 0;

    return Container(
      padding: const EdgeInsets.symmetric(vertical: 7),
      decoration: const BoxDecoration(border: Border(top: BorderSide(color: _line))),
      child: Row(children: [
        Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(no, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600, color: _ink)),
          const SizedBox(height: 2),
          Text('$date${due.isNotEmpty ? ' · Due $due' : ''}${days > 0 ? ' · ${_agingLabel(days)}' : ''}',
              style: const TextStyle(fontSize: 11.5, color: _muted)),
        ])),
        Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
          Text(fmt.format(outstanding),
              style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: _ink)),
          if (total > outstanding)
            Text('of ${fmt.format(total)}', style: const TextStyle(fontSize: 11, color: _muted)),
        ]),
      ]),
    );
  }

  String _shortDate(String raw) {
    if (raw.isEmpty) return '';
    try {
      final d = DateTime.parse(raw);
      return DateFormat('d MMM yy').format(d);
    } catch (_) {
      return raw.length >= 10 ? raw.substring(0, 10) : raw;
    }
  }
}

class _BillRow extends StatelessWidget {
  final Map<String, dynamic> bill;
  final NumberFormat fmt;
  const _BillRow({required this.bill, required this.fmt});

  @override
  Widget build(BuildContext context) {
    final no = bill['billNumber'] ?? bill['billNo'] ?? bill['refNo'] ?? '';
    final date = _shortDate(bill['billDate'] ?? bill['date'] ?? '');
    final due = _shortDate(bill['dueDate'] ?? '');
    final outstanding = p.d(bill['outstanding'] ?? bill['outstandingAmount']);
    final total = p.d(bill['totalAmount'] ?? bill['amount']);
    final days = (bill['daysOverdue'] as num?)?.toInt() ?? 0;

    return Container(
      padding: const EdgeInsets.symmetric(vertical: 7),
      decoration: const BoxDecoration(border: Border(top: BorderSide(color: _line))),
      child: Row(children: [
        Expanded(child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
          Text(no, style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w600, color: _ink)),
          const SizedBox(height: 2),
          Text('$date${due.isNotEmpty ? ' · Due $due' : ''}${days > 0 ? ' · ${_agingLabel(days)}' : ''}',
              style: const TextStyle(fontSize: 11.5, color: _muted)),
        ])),
        Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
          Text(fmt.format(outstanding),
              style: const TextStyle(fontSize: 12.5, fontWeight: FontWeight.w700, color: _ink)),
          if (total > outstanding)
            Text('of ${fmt.format(total)}', style: const TextStyle(fontSize: 11, color: _muted)),
        ]),
      ]),
    );
  }

  String _shortDate(String raw) {
    if (raw.isEmpty) return '';
    try {
      final d = DateTime.parse(raw);
      return DateFormat('d MMM yy').format(d);
    } catch (_) {
      return raw.length >= 10 ? raw.substring(0, 10) : raw;
    }
  }
}
