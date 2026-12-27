/// Centralized route path constants so no screen hardcodes a route string.
class RoutePaths {
  RoutePaths._();

  static const splash = '/splash';
  static const onboarding = '/onboarding';
  static const login = '/login';
  static const otp = '/login/otp';

  static const home = '/home';
  static const catalog = '/catalog';
  static const cart = '/cart';
  static const orders = '/orders';
  static const profile = '/profile';

  static const categoryProducts = '/catalog/category/:categoryId';
  static const search = '/search';
  static const barcodeScanner = '/barcode';
  static const storesMap = '/stores/map';
  static const productDetail = '/product/:productId';
  static const favorites = '/favorites';
  static const checkout = '/checkout';
  static const orderDetail = '/orders/:orderId';
  static const profileEdit = '/profile/edit';
  static const profileSettings = '/profile/settings';
  static const languageSelection = '/profile/language';
  static const addresses = '/profile/addresses';
  static const cargo = '/cargo';
  static const legal = '/profile/legal';

  static const loyalty = '/loyalty';
  static const promotions = '/promotions';
  static const notifications = '/notifications';
  static const notificationPreferences = '/notifications/preferences';
  static const support = '/support';
  static const supportChat = '/support/:conversationId';
  static const writeReview = '/reviews/write';

  static const becomeSeller = '/profile/become-seller';
  static const becomeSellerStoreInfo = '/profile/become-seller/store';
  static const becomeSellerDocuments = '/profile/become-seller/documents';
  static const becomeSellerFace = '/profile/become-seller/face';

  static String categoryProductsPath(String categoryId) => '/catalog/category/$categoryId';
  static String productDetailPath(String productId) => '/product/$productId';
  static String orderDetailPath(String orderId) => '/orders/$orderId';
  static String supportChatPath(String conversationId) => '/support/$conversationId';
}

/// Legacy email OTP route arguments retained for compatibility.
class OtpRouteArgs {
  const OtpRouteArgs({required this.email});

  final String email;
}


/// Passed via GoRouter to the phone OTP screen.
class PhoneOtpRouteArgs {
  const PhoneOtpRouteArgs({required this.phone});

  final String phone;
}
