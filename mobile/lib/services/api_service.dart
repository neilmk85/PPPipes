import 'package:dio/dio.dart';
import '../models/models.dart';
import 'token_store.dart';

class LoginException implements Exception {
  final String message;
  const LoginException(this.message);
  @override
  String toString() => message;
}

class ApiService {
  static const String baseUrl = 'https://system.pppipeproducts.com/api';
  static final ApiService _instance = ApiService._internal();
  factory ApiService() => _instance;

  late final Dio _dio;
  final _storage = TokenStore.instance;

  ApiService._internal() {
    _dio = Dio(BaseOptions(
      baseUrl: baseUrl,
      connectTimeout: const Duration(seconds: 10),
      receiveTimeout: const Duration(seconds: 30),
      headers: {'Content-Type': 'application/json'},
    ));

    _dio.interceptors.add(InterceptorsWrapper(
      onRequest: (options, handler) async {
        final token = await _storage.read('accessToken');
        if (token != null) options.headers['Authorization'] = 'Bearer $token';
        handler.next(options);
      },
      onError: (error, handler) async {
        if (error.response?.statusCode == 401) {
          await _storage.deleteAll();
        }
        handler.next(error);
      },
    ));
  }

  // ---- Auth ----
  Future<AuthResponse> login(String email, String password) async {
    try {
      final res = await _dio.post('/auth/login', data: {'email': email, 'password': password});
      final auth = AuthResponse.fromJson(res.data['data']);
      await Future.wait([
        _storage.write('accessToken',  auth.accessToken),
        _storage.write('refreshToken', auth.refreshToken),
      ]).timeout(const Duration(seconds: 8), onTimeout: () => []);
      return auth;
    } on DioException catch (e) {
      final serverMsg = e.response?.data?['message'] as String?;
      if (serverMsg != null) throw LoginException(serverMsg);
      if (e.type == DioExceptionType.connectionTimeout ||
          e.type == DioExceptionType.receiveTimeout ||
          e.type == DioExceptionType.connectionError) {
        throw const LoginException('Unable to reach server. Check your connection.');
      }
      throw const LoginException('Login failed. Please try again.');
    }
  }

  Future<AuthResponse> getMe() async {
    final res = await _dio.get('/users/me');
    final data = Map<String, dynamic>.from(res.data['data'] as Map);
    final token = await _storage.read('accessToken') ?? '';
    final refresh = await _storage.read('refreshToken') ?? '';
    return AuthResponse(
      accessToken: token,
      refreshToken: refresh,
      userId: data['id'],
      name: data['name'],
      email: data['email'],
      roles: List<String>.from(data['roles'] ?? []),
      permissions: List<String>.from(data['permissions'] ?? []),
      outletId: data['outletId'],
      outletName: data['outlet'] != null ? data['outlet']['name'] as String? : null,
      cardPermissions: data['cardPermissions'] != null
          ? CardPermissions.fromJson(data['cardPermissions'])
          : null,
    );
  }

  Future<void> logout() async => await _storage.deleteAll();

  Future<bool> toggleOutOfOffice(bool value) async {
    final res = await _dio.patch('/users/me/out-of-office', data: {'outOfOffice': value});
    return res.data['data']?['outOfOffice'] as bool? ?? value;
  }

  // ---- Products ----
  Future<List<Product>> searchProducts(String query) async {
    final res = await _dio.get('/products/search', queryParameters: {'q': query});
    return (res.data['data'] as List).map((e) => Product.fromJson(e)).toList();
  }

  Future<Product?> getProductByBarcode(String barcode) async {
    try {
      final res = await _dio.get('/products/barcode/$barcode');
      return Product.fromJson(res.data['data']);
    } on DioException catch (e) {
      if (e.response?.statusCode == 404) return null;
      rethrow;
    }
  }

  Future<List<Product>> getProducts({int page = 0, int size = 50}) async {
    final res = await _dio.get('/products', queryParameters: {'page': page, 'size': size});
    final content = res.data['data']['content'] as List;
    return content.map((e) => Product.fromJson(e)).toList();
  }

  Future<List<Product>> getLowStockProducts(int outletId) async {
    final res = await _dio.get('/products/low-stock', queryParameters: {'outletId': outletId});
    return (res.data['data'] as List).map((e) => Product.fromJson(e)).toList();
  }

  Future<Map<String, dynamic>> getProductsPaged({int page = 0, int size = 30}) async {
    final res = await _dio.get('/products', queryParameters: {'page': page, 'size': size});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> adjustStock(Map<String, dynamic> data) async {
    await _dio.post('/inventory/adjustments', data: data);
  }

  Future<Product> getProductDetail(int productId) async {
    final res = await _dio.get('/products/$productId');
    return Product.fromJson(res.data['data']);
  }

  // ---- Customers ----
  Future<List<dynamic>> getAllCustomers({int size = 500}) async {
    final res = await _dio.get('/customers', queryParameters: {'size': size, 'page': 0});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<List<Customer>> searchCustomers(String query) async {
    final res = await _dio.get('/customers/search', queryParameters: {'q': query});
    return (res.data['data'] as List).map((e) => Customer.fromJson(e)).toList();
  }

  Future<Customer> getCustomerByPhone(String phone) async {
    final res = await _dio.get('/customers/phone/$phone');
    return Customer.fromJson(res.data['data']);
  }

  Future<Customer> createCustomer(Map<String, dynamic> data) async {
    final res = await _dio.post('/customers', data: data);
    return Customer.fromJson(res.data['data']);
  }

  Future<Customer> getCustomerById(int id) async {
    final res = await _dio.get('/customers/$id');
    return Customer.fromJson(res.data['data']);
  }

  Future<Customer> updateCustomer(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/customers/$id', data: data);
    return Customer.fromJson(res.data['data']);
  }

  Future<List<Order>> getOrdersByCustomer(int customerId, {int page = 0}) async {
    final res = await _dio.get('/orders/customer/$customerId',
        queryParameters: {'page': page, 'size': 20});
    final content = res.data['data']['content'] as List;
    return content.map((e) => Order.fromJson(e)).toList();
  }

  // ---- Orders ----
  Future<Order> checkout(Map<String, dynamic> data) async {
    final res = await _dio.post('/orders/checkout', data: data);
    return Order.fromJson(res.data['data']);
  }

  Future<List<Order>> getOrdersByOutlet(int outletId, {int page = 0}) async {
    final res = await _dio.get('/orders',
        queryParameters: {'outletId': outletId, 'page': page, 'size': 30});
    final data = res.data['data'];
    final content = _extractList(data);
    return content.map((e) => Order.fromJson(e)).toList();
  }

  Future<Order> cancelOrder(int orderId) async {
    final res = await _dio.post('/orders/$orderId/cancel');
    return Order.fromJson(res.data['data']);
  }

  Future<List<Order>> getOrdersByOutletPaged(int outletId, {int page = 0, int size = 20}) async {
    final res = await _dio.get('/orders',
        queryParameters: {'outletId': outletId, 'page': page, 'size': size});
    final data = res.data['data'];
    final content = _extractList(data);
    return content.map((e) => Order.fromJson(e)).toList();
  }

  Future<Map<String, dynamic>> getOrdersMeta(int outletId, {int page = 0, int size = 20}) async {
    final res = await _dio.get('/orders',
        queryParameters: {'outletId': outletId, 'page': page, 'size': size});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  /// Safely extracts a List from a paginated or plain response.
  List<dynamic> _extractList(dynamic data) {
    if (data == null) return [];
    if (data is List) return data;
    if (data is Map) {
      final content = data['content'] ?? data['items'] ?? data['data'];
      if (content is List) return content;
    }
    return [];
  }

  // ---- Inventory ----
  Future<List<Inventory>> getLowStock(int outletId) async {
    final res = await _dio.get('/inventory/low-stock', queryParameters: {'outletId': outletId});
    return (res.data['data'] as List).map((e) => Inventory.fromJson(e)).toList();
  }

  Future<List<dynamic>> getStockAcrossOutlets(int productId) async {
    final res = await _dio.get('/inventory/product/$productId/all-outlets');
    return res.data['data'] as List;
  }

  // ---- Coupons ----
  Future<Map<String, dynamic>> validateCoupon(String code, double cartTotal) async {
    final res = await _dio.get('/discounts/coupons/validate', queryParameters: {'code': code, 'cartTotal': cartTotal});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  // ---- Credit Notes ----
  Future<List<CreditNote>> getActiveCreditNotesByCustomer(int customerId) async {
    final res = await _dio.get('/credit-notes/customer/$customerId/active');
    return (res.data['data'] as List).map((e) => CreditNote.fromJson(e)).toList();
  }

  // ---- Reports ----
  Future<Map<String, dynamic>> getSalesSummary(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/sales-summary', queryParameters: {'outletId': outletId, 'from': from, 'to': to});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<List<dynamic>> getTopProducts(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/top-products', queryParameters: {'outletId': outletId, 'from': from, 'to': to});
    return res.data['data'] as List;
  }

  Future<List<dynamic>> getDailyTrend(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/daily-trend', queryParameters: {'outletId': outletId, 'from': from, 'to': to});
    return res.data['data'] as List;
  }

  // ---- Sales Orders (B2B) ----
  Future<List<dynamic>> getSalesOrders({int page = 0, int size = 20}) async {
    final res = await _dio.get('/sales-orders', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> getSalesOrderDetail(int id) async {
    final res = await _dio.get('/sales-orders/$id');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> createSalesOrder(Map<String, dynamic> data) async {
    final res = await _dio.post('/sales-orders', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> cancelSalesOrder(int id) async {
    final res = await _dio.patch('/sales-orders/$id/cancel');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> convertSalesOrderAllToPO(int id) async {
    final res = await _dio.post('/sales-orders/$id/convert-all');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  // ---- Purchase Orders ----
  Future<List<dynamic>> getPurchaseOrders({int page = 0, int size = 20, String? from, String? to}) async {
    final params = <String, dynamic>{'page': page, 'size': size, 'isDirect': 'false'};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/purchase-orders', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getDirectPurchases({int page = 0, int size = 20, String? from, String? to}) async {
    final params = <String, dynamic>{'page': page, 'size': size, 'isDirect': 'true'};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/purchase-orders', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createDirectPurchase(Map<String, dynamic> data) async {
    final res = await _dio.post('/purchase-orders/direct', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateDirectPurchase(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/purchase-orders/direct/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updatePOStatus(int id, String status) async {
    final res = await _dio.patch('/purchase-orders/$id/status', data: {'status': status});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  // ---- Expenses ----
  Future<List<dynamic>> getExpenses({int page = 0, int size = 20}) async {
    final res = await _dio.get('/expenses', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createExpense(Map<String, dynamic> data) async {
    final res = await _dio.post('/expenses', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<List<dynamic>> getExpenseCategories() async {
    final res = await _dio.get('/expense-categories');
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  // ---- Invoices ----
  Future<List<dynamic>> getInvoices({int page = 0, int size = 20}) async {
    final res = await _dio.get('/invoices', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> getInvoiceDetail(int id) async {
    final res = await _dio.get('/invoices/$id');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> getPurchaseBillDetail(int id) async {
    final res = await _dio.get('/purchase-bills/$id');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<String> getInvoiceNextNumber() async {
    final res = await _dio.get('/invoices/next-number');
    return res.data['data']?.toString() ?? '';
  }

  Future<Map<String, dynamic>> createInvoice(Map<String, dynamic> data) async {
    final res = await _dio.post('/invoices', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> updateInvoiceStatus(int id, String status) async {
    await _dio.patch('/invoices/$id/status', queryParameters: {'status': status});
  }

  Future<void> linkInvoiceToLoadingRecord(int recordId, int invoiceId, String invoiceNumber) async {
    await _dio.post('/business/loading-records/$recordId/link-invoice',
        data: {'invoiceId': invoiceId, 'invoiceNumber': invoiceNumber});
  }

  // ---- Shifts ----
  Future<Map<String, dynamic>> openShift(Map<String, dynamic> data) async {
    final res = await _dio.post('/shifts/open', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> closeShift(int shiftId, Map<String, dynamic> data) async {
    final res = await _dio.put('/shifts/$shiftId/close', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>?> getCurrentShift(int cashierId) async {
    try {
      final res = await _dio.get('/shifts/current/$cashierId');
      return res.data['data'] as Map<String, dynamic>?;
    } on DioException catch (e) {
      if (e.response?.statusCode == 404) return null;
      rethrow;
    }
  }

  // ---- Production ----
  Future<List<dynamic>> getProductionOrders({int page = 0, int size = 20, String? status}) async {
    final params = <String, dynamic>{'page': page, 'size': size};
    if (status != null) params['status'] = status;
    final res = await _dio.get('/production/orders', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getProductionOrderSummaries() async {
    final res = await _dio.get('/production/orders/summaries');
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createProductionEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/production/entries', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> getInventoryForProduct(int productId, int outletId) async {
    try {
      final res = await _dio.get('/inventory/product/$productId/outlet/$outletId');
      final data = res.data['data'];
      if (data is Map<String, dynamic>) return data;
      return {};
    } catch (_) {
      return {};
    }
  }

  Future<List<dynamic>> getEntriesByOrder(int orderId) async {
    final res = await _dio.get('/production/entries/by-order/$orderId');
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  // ---- Vendors ----
  Future<List<dynamic>> getVendors({int page = 0, int size = 30}) async {
    final res = await _dio.get('/vendors', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> getVendorDetail(int id) async {
    final res = await _dio.get('/vendors/$id');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  // ---- Business Operations ----
  Future<List<dynamic>> getCementBags({String? fromDate, String? toDate}) async {
    final params = <String, dynamic>{};
    if (fromDate != null) params['from'] = fromDate;
    if (toDate != null) params['to'] = toDate;
    final res = await _dio.get('/business/cement-bags', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createCementBag(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/cement-bags', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateCementBag(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/cement-bags/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteCementBag(int id) async {
    await _dio.delete('/business/cement-bags/$id');
  }

  Future<List<dynamic>> getMaintenanceEntries({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/maintenance', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createMaintenanceEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/maintenance', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateMaintenanceEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/maintenance/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteMaintenanceEntry(int id) async {
    await _dio.delete('/business/maintenance/$id');
  }

  Future<List<dynamic>> getStoreRoomMaterials({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/store-room-materials', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createStoreRoomMaterial(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/store-room-materials', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateStoreRoomMaterial(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/store-room-materials/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteStoreRoomMaterial(int id) async {
    await _dio.delete('/business/store-room-materials/$id');
  }

  Future<List<Map<String, dynamic>>> getProductsRaw({int size = 1000, String? itemType}) async {
    final params = <String, dynamic>{'page': 0, 'size': size};
    if (itemType != null) params['itemType'] = itemType;
    final res = await _dio.get('/products', queryParameters: params);
    final content = res.data['data']['content'] as List;
    return content.cast<Map<String, dynamic>>();
  }

  Future<List<dynamic>> getCuttingEntries({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/cuttings', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createCuttingEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/cuttings', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateCuttingEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/cuttings/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteCuttingEntry(int id) async {
    await _dio.delete('/business/cuttings/$id');
  }

  Future<List<dynamic>> getDieselEntries({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/diesel-maintenance', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createDieselEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/diesel-maintenance', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateDieselEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/diesel-maintenance/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteDieselEntry(int id) async {
    await _dio.delete('/business/diesel-maintenance/$id');
  }

  Future<List<dynamic>> getVehicleEntries({int page = 0, int size = 20}) async {
    final res = await _dio.get('/business/vehicles', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createVehicleEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/vehicles', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<List<dynamic>> getExtraVehicles({int size = 500, String? fromDate, String? toDate}) async {
    final params = <String, dynamic>{'size': size};
    if (fromDate != null) params['fromDate'] = fromDate;
    if (toDate != null) params['toDate'] = toDate;
    final res = await _dio.get('/business/extra-vehicles', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createExtraVehicle(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/extra-vehicles', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateExtraVehicle(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/extra-vehicles/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteExtraVehicle(int id) async {
    await _dio.delete('/business/extra-vehicles/$id');
  }

  // Conversions
  Future<List<dynamic>> getConversions({String? fromDate, String? toDate, int size = 200}) async {
    final params = <String, dynamic>{'size': size};
    if (fromDate != null) params['fromDate'] = fromDate;
    if (toDate != null) params['toDate'] = toDate;
    final res = await _dio.get('/business/conversions', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createConversion(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/conversions', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateConversion(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/conversions/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteConversion(int id) async {
    await _dio.delete('/business/conversions/$id');
  }

  Future<List<dynamic>> getLabourEntries({String? fromDate, String? toDate}) async {
    final params = <String, dynamic>{};
    if (fromDate != null) params['fromDate'] = fromDate;
    if (toDate != null) params['toDate'] = toDate;
    final res = await _dio.get('/business/labour', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createLabourEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/labour', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateLabourEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/labour/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteLabourEntry(int id) async {
    await _dio.delete('/business/labour/$id');
  }

  Future<List<dynamic>> getTestingLabEntries({String? fromDate, String? toDate}) async {
    final params = <String, dynamic>{};
    if (fromDate != null) params['fromDate'] = fromDate;
    if (toDate != null) params['toDate'] = toDate;
    final res = await _dio.get('/business/testing-labs', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createTestingLabEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/testing-labs', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateTestingLabEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/testing-labs/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteTestingLabEntry(int id) async {
    await _dio.delete('/business/testing-labs/$id');
  }

  // Pipe configs (for conversion diameter/kg options)
  Future<List<dynamic>> getPipeConfigs({int size = 500}) async {
    final res = await _dio.get('/production/pipe-configs', queryParameters: {'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> getPipeConfig(int id) async {
    final res = await _dio.get('/production/pipe-configs/$id');
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<List<dynamic>> getSiloEntries({int page = 0, int size = 20}) async {
    final res = await _dio.get('/business/silo-fills', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createSiloEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/silo-fills', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateSiloEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/silo-fills/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteSiloEntry(int id) async {
    await _dio.delete('/business/silo-fills/$id');
  }

  Future<List<dynamic>> getSiloExtractionEntries({int page = 0, int size = 20}) async {
    final res = await _dio.get('/business/silo-extractions', queryParameters: {'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createSiloExtractionEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/silo-extractions', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteSiloExtractionEntry(int id) async {
    await _dio.delete('/business/silo-extractions/$id');
  }

  // ---- PDI ----
  Future<List<dynamic>> getPdiEntries({String? from, String? to, int size = 500}) async {
    final params = <String, dynamic>{'size': size};
    if (from != null) params['from'] = from;
    if (to   != null) params['to']   = to;
    final res = await _dio.get('/business/pdis', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createPdiEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/pdis', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updatePdiEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/pdis/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deletePdiEntry(int id) async {
    await _dio.delete('/business/pdis/$id');
  }

  Future<List<dynamic>> getLoadingRecords({int page = 0, int size = 200, String? date, String? from, String? to}) async {
    final params = <String, dynamic>{'page': page, 'size': size};
    if (date != null) params['date'] = date;
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/loading-records', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getStageWipBulk(String stageType) async {
    try {
      final res = await _dio.get('/production/entries/stage-wip-bulk',
          queryParameters: {'stage': stageType});
      final data = res.data['data'];
      if (data is List) return data;
      return [];
    } catch (_) {
      return [];
    }
  }

  Future<Map<String, dynamic>> getPriorStageInfo(int orderId, String stageType) async {
    try {
      final res = await _dio.get('/production/entries/prior-stage',
          queryParameters: {'orderId': orderId, 'stage': stageType});
      final data = res.data['data'];
      if (data is Map<String, dynamic>) return data;
      return {};
    } catch (_) {
      return {};
    }
  }

  Future<List<dynamic>> getProductionEntries({String? stageType, String? from, String? to, int size = 500}) async {
    final params = <String, dynamic>{'size': size};
    if (stageType != null) params['stageType'] = stageType;
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/production/entries', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createLoadingRecord(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/loading-records', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateLoadingRecord(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/loading-records/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> uploadChallanPhoto(int id, List<int> bytes, String filename) async {
    final formData = FormData.fromMap({
      'file': MultipartFile.fromBytes(bytes, filename: filename),
    });
    await _dio.post('/business/loading-records/$id/challan-photo', data: formData);
  }

  Future<void> deleteChallanPhoto(int id) async {
    await _dio.delete('/business/loading-records/$id/challan-photo');
  }

  Future<Map<String, int>> getPdiBalance() async {
    final res = await _dio.get('/business/pdi-balance');
    final list = res.data['data'] as List? ?? [];
    return { for (final r in list) (r['pipeName'] as String): (r['available'] as num).toInt() };
  }

  Future<List<dynamic>> getDieselMaintenance({String? date}) async {
    final params = <String, dynamic>{'size': 500};
    if (date != null) params['date'] = date;
    final res = await _dio.get('/business/diesel-maintenance', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  // ---- Inventory (dashboard) ----
  Future<List<dynamic>> getInventoryByOutlet(int outletId, {int page = 0, int size = 500}) async {
    final res = await _dio.get('/inventory',
        queryParameters: {'outletId': outletId, 'page': page, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is Map && data.containsKey('items')) return data['items'] as List;
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getFinishedPipeInventory(int outletId, {int size = 2000}) async {
    final res = await _dio.get('/inventory/outlet/$outletId',
        queryParameters: {'itemType': 'FINISHED_PIPE', 'page': 0, 'size': size});
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  // ---- Production Stock (dashboard) ----
  Future<List<dynamic>> getIntermediateStock({String? fromDate, String? toDate}) async {
    final params = <String, dynamic>{};
    if (fromDate != null && fromDate.isNotEmpty) params['fromDate'] = fromDate;
    if (toDate != null && toDate.isNotEmpty) params['toDate'] = toDate;
    final res = await _dio.get('/production/intermediate-stock', queryParameters: params);
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getAllStagesStock({String? fromDate, String? toDate}) async {
    final params = <String, dynamic>{};
    if (fromDate != null && fromDate.isNotEmpty) params['fromDate'] = fromDate;
    if (toDate != null && toDate.isNotEmpty) params['toDate'] = toDate;
    final res = await _dio.get('/production/all-stages-stock', queryParameters: params);
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  // ---- Extended Reports ----
  Future<Map<String, dynamic>> getKpiDashboard(String from, String to) async {
    final res = await _dio.get('/kpi/dashboard', queryParameters: {'from': from, 'to': to});
    final d = res.data;
    if (d is Map && d['data'] is Map) return Map<String, dynamic>.from(d['data'] as Map);
    return Map<String, dynamic>.from(d as Map);
  }

  Future<List<dynamic>> getDebtorsLedger(String from, String to, int outletId) async {
    final res = await _dio.get('/reports/debtors-ledger', queryParameters: {'from': from, 'to': to, 'outletId': outletId});
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getCreditorsLedger(String from, String to, int outletId) async {
    final res = await _dio.get('/reports/creditors-ledger', queryParameters: {'from': from, 'to': to, 'outletId': outletId});
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<List<dynamic>> getDaybook(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/daybook', queryParameters: {'outletId': outletId, 'from': from, 'to': to});
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> getLedger(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/ledger', queryParameters: {'outletId': outletId, 'from': from, 'to': to});
    return (res.data['data'] as Map<String, dynamic>?) ?? {};
  }

  Future<Map<String, dynamic>> getLedgerDetail(int outletId, int partyId, String partyType, String from, String to) async {
    final res = await _dio.get('/reports/ledger-detail', queryParameters: {
      'outletId': outletId, 'partyId': partyId, 'partyType': partyType, 'from': from, 'to': to,
    });
    return (res.data['data'] as Map<String, dynamic>?) ?? {};
  }

  Future<List<int>> getLedgerDetailExcel(int outletId, int partyId, String partyType, String from, String to) async {
    final res = await _dio.get<List<int>>('/reports/ledger-detail-excel', queryParameters: {
      'outletId': outletId, 'partyId': partyId, 'partyType': partyType, 'from': from, 'to': to,
    }, options: Options(responseType: ResponseType.bytes));
    return res.data ?? [];
  }

  // ── Discard ──────────────────────────────────────────────────────────────────

  Future<List<dynamic>> getDiscardEntries({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/discards', queryParameters: params);
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createDiscardEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/discards', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateDiscardEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/discards/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteDiscardEntry(int id) async {
    await _dio.delete('/business/discards/$id');
  }

  Future<List<dynamic>> getStockStatement(String from, String to) async {
    final res = await _dio.get('/reports/stock-statement', queryParameters: {'fromDate': from, 'toDate': to});
    final d = res.data['data'];
    return d is List ? d : [];
  }

  Future<List<dynamic>> getPurchaseBySupplier(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/purchase-by-supplier', queryParameters: {'outletId': outletId, 'from': from, 'to': to});
    final d = res.data['data'];
    return d is List ? d : [];
  }

  Future<List<dynamic>> getSalesByCustomer(int outletId, String from, String to) async {
    final res = await _dio.get('/reports/sales-by-customer', queryParameters: {'outletId': outletId, 'from': from, 'to': to, 'page': 0, 'size': 500});
    final d = res.data['data'];
    if (d is List) return d;
    if (d is Map && d['content'] is List) return d['content'] as List;
    return [];
  }

  Future<List<dynamic>> getLabourReport(String from, String to) async {
    final res = await _dio.get('/business/labour', queryParameters: {'from': from, 'to': to});
    final d = res.data['data'];
    return d is List ? d : [];
  }

  Future<Map<String, dynamic>> getGstr1(String from, String to, int outletId) async {
    final res = await _dio.get('/gst/gstr1', queryParameters: {'from': from, 'to': to, 'outletId': outletId});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> getGstr3b(String from, String to, int outletId) async {
    final res = await _dio.get('/gst/gstr3b', queryParameters: {'from': from, 'to': to, 'outletId': outletId});
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<List<dynamic>> getHsnSummary(String from, String to, int outletId) async {
    final res = await _dio.get('/gst/hsn-summary', queryParameters: {'from': from, 'to': to, 'outletId': outletId});
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  // ── Extra Fabrication Charges ─────────────────────────────────────────────────

  Future<List<dynamic>> getExtraFabEntries({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/extra-fab', queryParameters: params);
    final data = res.data['data'];
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createExtraFabEntry(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/extra-fab', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateExtraFabEntry(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/extra-fab/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteExtraFabEntry(int id) async {
    await _dio.delete('/business/extra-fab/$id');
  }

  Future<List<dynamic>> getConstructions({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['from'] = from;
    if (to != null) params['to'] = to;
    final res = await _dio.get('/business/constructions', queryParameters: params);
    final data = res.data['data'];
    if (data is Map && data.containsKey('content')) return data['content'] as List;
    if (data is List) return data;
    return [];
  }

  Future<Map<String, dynamic>> createConstruction(Map<String, dynamic> data) async {
    final res = await _dio.post('/business/constructions', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<Map<String, dynamic>> updateConstruction(int id, Map<String, dynamic> data) async {
    final res = await _dio.put('/business/constructions/$id', data: data);
    return Map<String, dynamic>.from(res.data['data'] as Map);
  }

  Future<void> deleteConstruction(int id) async {
    await _dio.delete('/business/constructions/$id');
  }

  Future<List<dynamic>> getContractorCosts({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['fromDate'] = from;
    if (to != null)   params['toDate']   = to;
    final res = await _dio.get('/production/reports/contractor-costs', queryParameters: params);
    return (res.data['data'] as List?) ?? [];
  }

  Future<List<dynamic>> getContractorDatewise({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['fromDate'] = from;
    if (to != null)   params['toDate']   = to;
    final res = await _dio.get('/production/reports/contractor-datewise', queryParameters: params);
    return (res.data['data'] as List?) ?? [];
  }

  Future<List<dynamic>> getSpinningEntries({String? from, String? to}) async {
    final params = <String, dynamic>{};
    if (from != null) params['fromDate'] = from;
    if (to != null)   params['toDate']   = to;
    final res = await _dio.get('/production/reports/spinning-entries', queryParameters: params);
    return (res.data['data'] as List?) ?? [];
  }

  Future<List<dynamic>> getContractorProcessAssignments() async {
    final res = await _dio.get('/contractors/process-assignments');
    return (res.data['data'] as List?) ?? [];
  }
}
