package service

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/util"
	"gorm.io/gorm"
)


type AuthService struct {
	db *gorm.DB
}

func NewAuthService(db *gorm.DB) *AuthService {
	return &AuthService{db: db}
}

// AuthResponse represents the response sent after login/register/refresh
type AuthResponse struct {
	AccessToken     string           `json:"accessToken"`
	RefreshToken    string           `json:"refreshToken"`
	UserID          int              `json:"userId"`
	Name            string           `json:"name"`
	Email           string           `json:"email"`
	Roles           []string         `json:"roles"`
	OutletID        *int             `json:"outletId"`
	OutletName      *string          `json:"outletName"`
	CardPermissions *CardPermissions `json:"cardPermissions"`
	Permissions     []string         `json:"permissions"`
	OutOfOffice     bool             `json:"outOfOffice"`

	// Replacement session fields — present only when logging in with temp credentials
	IsReplacement       bool   `json:"isReplacement,omitempty"`
	ReplacedUserName    string `json:"replacedUserName,omitempty"`    // User A (who is on leave)
	ActualEnteredByName string `json:"actualEnteredByName,omitempty"` // User B (who is typing)
	ActualEnteredByID   int    `json:"actualEnteredById,omitempty"`
}

// LoginRequest represents the login request body
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// RegisterRequest represents the register request body
type RegisterRequest struct {
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Password string   `json:"password"`
	Phone    *string  `json:"phone"`
	Roles    []string `json:"roles"`
	OutletID *int     `json:"outletId"`
}

// RefreshTokenRequest represents the refresh token request body
type RefreshTokenRequest struct {
	RefreshToken string `json:"refreshToken"`
}

// getUserWithRoles loads a user with their roles and outlet info
func (s *AuthService) getUserWithRoles(email string) (*models.User, error) {
	var user models.User
	err := s.db.
		Preload("UserRoles", func(db *gorm.DB) *gorm.DB {
			return db.Preload("Role")
		}).
		Preload("Outlet").
		Where("email = ?", email).
		First(&user).Error

	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}

	return &user, nil
}

// buildAuthResponse constructs the auth response DTO from a user
func (s *AuthService) buildAuthResponse(user *models.User, accessToken, refreshToken string) *AuthResponse {
	roles := make([]string, 0, len(user.UserRoles))
	isSuperAdmin := false
	for _, ur := range user.UserRoles {
		if ur.Role != nil {
			roles = append(roles, string(ur.Role.Name))
			if ur.Role.Name == models.RoleSuperAdmin {
				isSuperAdmin = true
			}
		}
	}

	outletName := ""
	if user.Outlet != nil {
		outletName = user.Outlet.Name
	}

	// SUPER_ADMIN gets nil card permissions (mobile treats nil as "show all").
	// All other users get role-level card permissions (empty list = show nothing).
	var cardPerms *CardPermissions
	if !isSuperAdmin {
		business := make([]string, 0)
		pccp := make([]string, 0)
		reports := make([]string, 0)

		var customRoleName string
		for _, ur := range user.UserRoles {
			if ur.Role != nil && ur.Role.Name != models.RoleSuperAdmin && ur.Role.Name != models.RoleAdmin {
				customRoleName = string(ur.Role.Name)
				break
			}
		}

		if customRoleName != "" {
			var rolePerms []models.RoleCardPermission
			s.db.Where("role_name = ?", customRoleName).Find(&rolePerms)
			for _, p := range rolePerms {
				if p.CardType == "business" {
					business = append(business, p.CardKey)
				} else if p.CardType == "pccp" {
					pccp = append(pccp, p.CardKey)
				} else if p.CardType == "reports" {
					reports = append(reports, p.CardKey)
				}
			}
		} else {
			var userPerms []models.UserCardPermission
			s.db.Where("user_id = ?", user.ID).Find(&userPerms)
			for _, p := range userPerms {
				if p.CardType == "business" {
					business = append(business, p.CardKey)
				} else if p.CardType == "pccp" {
					pccp = append(pccp, p.CardKey)
				} else if p.CardType == "reports" {
					reports = append(reports, p.CardKey)
				}
			}
		}

		cardPerms = &CardPermissions{Business: business, Pccp: pccp, Reports: reports}
	}

	// Build named permissions list.
	// Custom-role users receive their role's explicit permission keys.
	// Built-in role users receive a curated default set so the frontend can gate UI accordingly.
	permissions := make([]string, 0)
	if !isSuperAdmin {
		hasCustomRole := false
		for _, ur := range user.UserRoles {
			if ur.Role == nil {
				continue
			}
			var customRole models.CustomRole
			if err := s.db.Where("name = ? AND is_active = true", string(ur.Role.Name)).First(&customRole).Error; err == nil {
				hasCustomRole = true
				if customRole.Permissions != nil && *customRole.Permissions != "" {
					var perms []string
					if jsonErr := json.Unmarshal([]byte(*customRole.Permissions), &perms); jsonErr == nil {
						permissions = perms
					}
				}
				break
			}
		}
		if !hasCustomRole {
			seen := make(map[string]bool)
			for _, ur := range user.UserRoles {
				if ur.Role == nil {
					continue
				}
				for _, p := range builtInRolePermissions(ur.Role.Name) {
					if !seen[p] {
						permissions = append(permissions, p)
						seen[p] = true
					}
				}
			}
		}
	}

	if !isSuperAdmin {
		permissions = expandLegacyReportPerms(permissions)
		// Installed mobile apps still check the old keys. Translate the per-report
		// checkboxes so report access is controlled from the web, with no app build.
		has := make(map[string]bool, len(permissions))
		for _, p := range permissions {
			has[p] = true
		}
		if has["VIEW_CONTRACTOR_REPORT"] && !has["VIEW_CONTRACTOR_COSTS"] {
			permissions = append(permissions, "VIEW_CONTRACTOR_COSTS")
		}
		if cardPerms != nil {
			hasCard := func(k string) bool {
				for _, r := range cardPerms.Reports {
					if r == k {
						return true
					}
				}
				return false
			}
			for perm, card := range map[string]string{"VIEW_DEBTORS_REPORT": "debtors", "VIEW_CREDITORS_REPORT": "creditors"} {
				if has[perm] && !hasCard(card) {
					cardPerms.Reports = append(cardPerms.Reports, card)
				}
			}
		}
	}

	return &AuthResponse{
		AccessToken:     accessToken,
		RefreshToken:    refreshToken,
		UserID:          user.ID,
		Name:            user.Name,
		Email:           user.Email,
		Roles:           roles,
		OutletID:        user.OutletID,
		OutletName:      &outletName,
		CardPermissions: cardPerms,
		Permissions:     permissions,
		OutOfOffice:     user.OutOfOffice,
	}
}

// builtInRolePermissions returns the default permission keys for a built-in role.
// These are injected into the login response so the frontend can gate UI without
// requiring the admin to manually configure a custom role.
func builtInRolePermissions(role models.RoleName) []string {
	// Full permission set — everything ADMIN gets.
	all := []string{
		// POS
		"POS_ACCESS", "PROCESS_SALES", "PROCESS_RETURNS", "APPLY_DISCOUNTS", "OPEN_PRICE",
		"MANAGE_DISCOUNTS",
		// Products & Catalogue
		"VIEW_PRODUCTS", "MANAGE_PRODUCTS", "IMPORT_PRODUCTS", "PRINT_BARCODES",
		"VIEW_CATEGORIES", "MANAGE_CATEGORIES",
		"VIEW_PRICE_LISTS", "MANAGE_PRICE_LISTS",
		"VIEW_PIPE_CONFIGS", "MANAGE_PIPE_CONFIGS",
		"VIEW_UOM", "MANAGE_UOM", "MANAGE_CONVERSION",
		// Inventory
		"VIEW_INVENTORY", "MANAGE_INVENTORY", "BULK_PURCHASE",
		"VIEW_TRANSFERS", "MANAGE_TRANSFERS",
		// Customers
		"VIEW_CUSTOMERS", "MANAGE_CUSTOMERS", "IMPORT_CUSTOMERS",
		// Sales & Orders
		"VIEW_SALES_ORDERS", "MANAGE_SALES_ORDERS",
		"VIEW_QUOTATIONS", "MANAGE_QUOTATIONS",
		"VIEW_ORDERS", "MANAGE_ORDERS",
		"VIEW_RETURNS", "MANAGE_RETURNS",
		"CONVERT_SO_TO_PO",
		"VIEW_INVOICES", "MANAGE_INVOICES",
		"VIEW_DELIVERY_CHALLANS", "MANAGE_DELIVERY_CHALLANS",
		"VIEW_CREDIT_NOTES", "MANAGE_CREDIT_NOTES",
		// Payments
		"VIEW_PAYMENTS", "MANAGE_PAYMENTS",
		// Purchases
		"VIEW_PURCHASES", "MANAGE_PURCHASES", "DIRECT_PURCHASE",
		"VIEW_VENDORS", "MANAGE_VENDORS", "IMPORT_VENDORS",
		"VIEW_PURCHASE_RETURNS", "MANAGE_PURCHASE_RETURNS",
		"VIEW_VENDOR_CREDITS",
		// Production
		"VIEW_PRODUCTION_ORDERS", "MANAGE_PRODUCTION_ORDERS",
		"VIEW_PRODUCTION_ENTRIES", "MANAGE_PRODUCTION_ENTRIES",
		"VIEW_PRODUCTION_REPORTS", "VIEW_PRODUCTION_ANALYSIS", "VIEW_TRANSPORT_REPORT",
		// Business Operations
		"VIEW_BUSINESS",
		"MANAGE_PDI", "PDI",
		"MANAGE_LOADING", "CONVERT_LOADING_TO_INVOICE",
		"MANAGE_TESTING_LAB", "MANAGE_DISCARD",
		"MANAGE_LABOUR", "MANAGE_INCENTIVES",
		"MANAGE_CEMENT_BAGS", "MANAGE_SILO", "MANAGE_STORE_MATERIAL",
		"MANAGE_DIESEL", "MANAGE_EXTRA_VEHICLES",
		"VIEW_MACHINES", "MANAGE_MACHINES", "MANAGE_MAINTENANCE",
		"MANAGE_VEHICLES", "MANAGE_OVERHEAD_CONFIGS",
		// Expenses
		"VIEW_EXPENSES", "MANAGE_EXPENSES",
		"VIEW_EXPENSE_CATEGORIES", "MANAGE_EXPENSE_CATEGORIES",
		// Shifts
		"VIEW_SHIFTS", "MANAGE_SHIFTS", "MANAGE_SHIFT_TEMPLATES",
		// Reports
		"VIEW_REPORTS", "VIEW_SALES_REPORT", "VIEW_PURCHASE_REPORT",
		"VIEW_INVENTORY_REPORT", "VIEW_GST_REPORT", "VIEW_PAYMENT_REPORT",
		"VIEW_DEBTORS_REPORT", "VIEW_CREDITORS_REPORT",
		"VIEW_DAYBOOK_REPORT", "VIEW_LEDGER_REPORT",
		"VIEW_STOCK_STATEMENT", "VIEW_HSN_REPORT", "VIEW_TDS_REPORT",
		"VIEW_LABOUR_REPORT", "VIEW_MAINTENANCE_REPORT", "VIEW_SCRAP_REPORT",
		"VIEW_VEHICLES_REPORT", "VIEW_CONTRACTOR_REPORT",
		// Administration
		"MANAGE_STAFF", "VIEW_STAFF", "MANAGE_ROLES", "MANAGE_SETTINGS", "VIEW_ACTIVITY_LOGS",
		"SET_OUT_OF_OFFICE",
	}

	switch role {
	case models.RoleAdmin:
		return all

	case models.RoleManager:
		exclude := map[string]bool{
			"MANAGE_ROLES": true, "MANAGE_SETTINGS": true,
			"MANAGE_STAFF": true, "VIEW_ACTIVITY_LOGS": true,
			"IMPORT_CUSTOMERS": true, "IMPORT_VENDORS": true, "IMPORT_PRODUCTS": true,
		}
		out := make([]string, 0, len(all))
		for _, p := range all {
			if !exclude[p] {
				out = append(out, p)
			}
		}
		return out

	case models.RoleCashier:
		return []string{
			"POS_ACCESS", "PROCESS_SALES", "PROCESS_RETURNS",
			"VIEW_PRODUCTS", "VIEW_CATEGORIES", "VIEW_PRICE_LISTS",
			"VIEW_CUSTOMERS",
			"VIEW_SALES_ORDERS", "VIEW_ORDERS", "MANAGE_ORDERS",
			"VIEW_INVOICES", "VIEW_DELIVERY_CHALLANS",
			"VIEW_PAYMENTS",
			"VIEW_SHIFTS", "MANAGE_SHIFTS",
			"SET_OUT_OF_OFFICE",
		}

	case models.RoleInventoryManager:
		return []string{
			"VIEW_PRODUCTS", "MANAGE_PRODUCTS", "PRINT_BARCODES",
			"VIEW_CATEGORIES", "VIEW_PIPE_CONFIGS",
			"VIEW_INVENTORY", "MANAGE_INVENTORY", "BULK_PURCHASE",
			"VIEW_TRANSFERS", "MANAGE_TRANSFERS",
			"VIEW_PURCHASES", "MANAGE_PURCHASES", "DIRECT_PURCHASE",
			"VIEW_VENDORS", "MANAGE_VENDORS",
			"VIEW_PURCHASE_RETURNS", "MANAGE_PURCHASE_RETURNS", "VIEW_VENDOR_CREDITS",
			"VIEW_PRODUCTION_ORDERS", "VIEW_PRODUCTION_ENTRIES",
			"VIEW_REPORTS", "VIEW_INVENTORY_REPORT", "VIEW_PURCHASE_REPORT",
			"VIEW_SHIFTS",
			"SET_OUT_OF_OFFICE",
		}

	case models.RoleAccountant:
		return []string{
			"VIEW_CUSTOMERS",
			"VIEW_SALES_ORDERS", "VIEW_QUOTATIONS",
			"VIEW_INVOICES", "MANAGE_INVOICES",
			"VIEW_DELIVERY_CHALLANS",
			"VIEW_CREDIT_NOTES", "MANAGE_CREDIT_NOTES",
			"VIEW_PAYMENTS", "MANAGE_PAYMENTS",
			"VIEW_PURCHASES", "VIEW_VENDORS", "VIEW_VENDOR_CREDITS",
			"VIEW_PURCHASE_RETURNS",
			"VIEW_EXPENSES", "MANAGE_EXPENSES",
			"VIEW_EXPENSE_CATEGORIES",
			"VIEW_REPORTS", "VIEW_SALES_REPORT", "VIEW_PURCHASE_REPORT",
			"VIEW_INVENTORY_REPORT", "VIEW_GST_REPORT", "VIEW_PAYMENT_REPORT",
			"VIEW_DEBTORS_REPORT", "VIEW_CREDITORS_REPORT",
			"VIEW_DAYBOOK_REPORT", "VIEW_LEDGER_REPORT",
			"VIEW_SHIFTS",
			"SET_OUT_OF_OFFICE",
		}
	}
	return []string{}
}

// Login authenticates a user with email and password.
// It also handles temp-credential replacement logins: if the email matches an
// active user_replacements.temp_email, the leave user's full context is loaded
// and the response is tagged with replacement metadata.
func (s *AuthService) Login(req *LoginRequest) (*AuthResponse, error) {
	// ── Check if this is a replacement temp-credential login ──────────────
	var pairing models.UserReplacement
	tempErr := s.db.
		Preload("LeaveUser", func(db *gorm.DB) *gorm.DB {
			return db.
				Preload("UserRoles", func(db *gorm.DB) *gorm.DB { return db.Preload("Role") }).
				Preload("Outlet")
		}).
		Preload("ReplacementUser").
		Where("temp_email = ? AND is_active = true", req.Email).
		First(&pairing).Error

	if tempErr == nil && pairing.LeaveUser != nil {
		// Validate temp password
		if pairing.TempPasswordHash == nil || !util.ComparePassword(req.Password, *pairing.TempPasswordHash) {
			return nil, &util.BusinessException{StatusCode: 400, Message: "Invalid credentials"}
		}

		leaveUser := pairing.LeaveUser

		// Generate tokens encoding the leave user's email + replacement pairing ID
		accessToken, err := util.GenerateAccessTokenWithReplacement(leaveUser.Email, pairing.ID)
		if err != nil {
			return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to generate tokens"}
		}
		// No refresh token: it would outlive the replacement and renew as the leave user.
		resp := s.buildAuthResponse(leaveUser, accessToken, "")
		resp.IsReplacement = true
		resp.ReplacedUserName = leaveUser.Name
		if pairing.ReplacementUser != nil {
			resp.ActualEnteredByName = pairing.ReplacementUser.Name
			resp.ActualEnteredByID = pairing.ReplacementUser.ID
		}
		slog.Info("[AuthService] Replacement temp login", "leave_user", leaveUser.Email, "pairing_id", pairing.ID)
		return resp, nil
	}

	// ── Normal login ──────────────────────────────────────────────────────
	user, err := s.getUserWithRoles(req.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to get user with roles", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 400,
			Message:    "Invalid credentials",
		}
	}

	if user == nil || !user.Active {
		return nil, &util.ResourceNotFoundException{
			Message: "User not found",
		}
	}

	// Compare passwords
	if !util.ComparePassword(req.Password, user.Password) {
		return nil, &util.BusinessException{
			StatusCode: 400,
			Message:    "Invalid credentials",
		}
	}

	// Update last login
	now := util.Now()
	if err := s.db.Model(user).Update("last_login", now).Error; err != nil {
		slog.Error("[AuthService] Failed to update last_login", "error", err)
	}

	// Generate tokens
	accessToken, err := util.GenerateAccessToken(user.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to generate access token", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message:    "Failed to generate tokens",
		}
	}

	refreshToken, err := util.GenerateRefreshToken(user.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to generate refresh token", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message:    "Failed to generate tokens",
		}
	}

	return s.buildAuthResponse(user, accessToken, refreshToken), nil
}

// Register creates a new user
func (s *AuthService) Register(req *RegisterRequest) (*AuthResponse, error) {
	// Check if email already exists
	var existingUser models.User
	err := s.db.Where("email = ?", req.Email).First(&existingUser).Error
	if err == nil {
		return nil, &util.BusinessException{
			StatusCode: 400,
			Message: fmt.Sprintf("Email already in use: %s", req.Email),
		}
	}
	if err != gorm.ErrRecordNotFound {
		slog.Error("[AuthService] Failed to check email uniqueness", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Internal server error",
		}
	}

	// Get role IDs
	var roleIDs []int
	if len(req.Roles) > 0 {
		var roles []models.Role
		if err := s.db.Where("name IN ?", req.Roles).Find(&roles).Error; err != nil {
			slog.Error("[AuthService] Failed to find roles", "error", err)
			return nil, &util.BusinessException{
				StatusCode: 400,
				Message: "One or more roles not found",
			}
		}
		if len(roles) != len(req.Roles) {
			return nil, &util.BusinessException{
				StatusCode: 400,
				Message: "One or more roles not found",
			}
		}
		for _, role := range roles {
			roleIDs = append(roleIDs, role.ID)
		}
	} else {
		// Default role: CASHIER
		var cashierRole models.Role
		if err := s.db.Where("name = ?", models.RoleCashier).First(&cashierRole).Error; err != nil {
			slog.Error("[AuthService] Failed to find default role", "error", err)
			return nil, &util.BusinessException{
				StatusCode: 400,
				Message: "Default role not found",
			}
		}
		roleIDs = append(roleIDs, cashierRole.ID)
	}

	// Hash password
	hashedPassword, err := util.HashPassword(req.Password)
	if err != nil {
		slog.Error("[AuthService] Failed to hash password", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Internal server error",
		}
	}

	// Create user
	user := &models.User{
		Name:      req.Name,
		Email:     req.Email,
		Password:  hashedPassword,
		Phone:     req.Phone,
		OutletID:  req.OutletID,
		Active:    true,
		MaxDiscountPercent: 10.0,
	}

	if err := s.db.Create(user).Error; err != nil {
		slog.Error("[AuthService] Failed to create user", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Failed to create user",
		}
	}

	// Create user roles
	for _, roleID := range roleIDs {
		userRole := &models.UserRole{
			UserID: user.ID,
			RoleID: roleID,
		}
		if err := s.db.Create(userRole).Error; err != nil {
			slog.Error("[AuthService] Failed to create user role", "error", err)
			// Continue anyway
		}
	}

	// Reload user with roles and outlet
	user, err = s.getUserWithRoles(req.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to reload user after creation", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Failed to load created user",
		}
	}

	// Generate tokens
	accessToken, err := util.GenerateAccessToken(user.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to generate access token", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Failed to generate tokens",
		}
	}

	refreshToken, err := util.GenerateRefreshToken(user.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to generate refresh token", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Failed to generate tokens",
		}
	}

	return s.buildAuthResponse(user, accessToken, refreshToken), nil
}

// RefreshToken validates and refreshes the token pair
func (s *AuthService) RefreshToken(token string) (*AuthResponse, error) {
	// Verify the refresh token
	claims, err := util.VerifyToken(token)
	if err != nil {
		return nil, &util.BusinessException{
			StatusCode: 400,
			Message: "Invalid refresh token",
		}
	}

	// Load user
	user, err := s.getUserWithRoles(claims.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to get user with roles", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Internal server error",
		}
	}

	if user == nil {
		return nil, &util.ResourceNotFoundException{
			Message: "User not found",
		}
	}

	// Generate new tokens
	accessToken, err := util.GenerateAccessToken(user.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to generate access token", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Failed to generate tokens",
		}
	}

	newRefreshToken, err := util.GenerateRefreshToken(user.Email)
	if err != nil {
		slog.Error("[AuthService] Failed to generate refresh token", "error", err)
		return nil, &util.BusinessException{
			StatusCode: 500,
			Message: "Failed to generate tokens",
		}
	}

	return s.buildAuthResponse(user, accessToken, newRefreshToken), nil
}

// Reports that now have their own permission. A role that has not been saved
// with per-report permissions yet (no marker) keeps the access it had before.
var legacyReportPerms = [][2]string{
	{"VIEW_INVENTORY_REPORT", "VIEW_STOCK_STATEMENT"},
	{"VIEW_GST_REPORT", "VIEW_HSN_REPORT"},
	{"VIEW_GST_REPORT", "VIEW_TDS_REPORT"},
	{"VIEW_REPORTS", "VIEW_LABOUR_REPORT"},
	{"VIEW_REPORTS", "VIEW_MAINTENANCE_REPORT"},
	{"VIEW_REPORTS", "VIEW_SCRAP_REPORT"},
	{"VIEW_TRANSPORT_REPORT", "VIEW_VEHICLES_REPORT"},
	{"VIEW_PRODUCTION_REPORTS", "VIEW_CONTRACTOR_REPORT"},
}

func expandLegacyReportPerms(perms []string) []string {
	have := make(map[string]bool, len(perms))
	for _, p := range perms {
		have[p] = true
	}
	if have["REPORTS_GRANULAR"] {
		return perms
	}
	out := append([]string{}, perms...)
	for _, pair := range legacyReportPerms {
		if have[pair[0]] && !have[pair[1]] {
			out = append(out, pair[1])
			have[pair[1]] = true
		}
	}
	return out
}
