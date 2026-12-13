package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/util"
	"gorm.io/gorm"
)

type UserReplacementService struct {
	db *gorm.DB
}

func NewUserReplacementService(db *gorm.DB) *UserReplacementService {
	return &UserReplacementService{db: db}
}

// ── DTOs ─────────────────────────────────────────────────────────────────────

type CreateReplacementRequest struct {
	LeaveUserID       int `json:"leaveUserId"`
	ReplacementUserID int `json:"replacementUserId"`
}

type UpdateReplacementRequest struct {
	LeaveUserID       int `json:"leaveUserId"`
	ReplacementUserID int `json:"replacementUserId"`
}

type ReplacementResponse struct {
	ID                  int        `json:"id"`
	IsActive            bool       `json:"isActive"`
	LeaveUserID         int        `json:"leaveUserId"`
	LeaveUserName       string     `json:"leaveUserName"`
	ReplacementUserID   int        `json:"replacementUserId"`
	ReplacementUserName string     `json:"replacementUserName"`
	ActivatedAt         *time.Time `json:"activatedAt"`
	DeactivatedAt       *time.Time `json:"deactivatedAt"`
	CreatedBy           *string    `json:"createdBy"`
	UpdatedBy           *string    `json:"updatedBy"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

// ActivateResponse includes temp credentials shown to the admin once on activation.
type ActivateResponse struct {
	ReplacementResponse
	TempEmail    string `json:"tempEmail"`
	TempPassword string `json:"tempPassword"`
}

// ── Helpers ──────────────────────────────────────────────────────────────────

func toReplacementResponse(r *models.UserReplacement) ReplacementResponse {
	resp := ReplacementResponse{
		ID:            r.ID,
		IsActive:      r.IsActive,
		LeaveUserID:   r.LeaveUserID,
		ReplacementUserID: r.ReplacementUserID,
		ActivatedAt:   r.ActivatedAt,
		DeactivatedAt: r.DeactivatedAt,
		CreatedBy:     r.CreatedBy,
		UpdatedBy:     r.UpdatedBy,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
	if r.LeaveUser != nil {
		resp.LeaveUserName = r.LeaveUser.Name
	}
	if r.ReplacementUser != nil {
		resp.ReplacementUserName = r.ReplacementUser.Name
	}
	return resp
}

func loadReplacement(db *gorm.DB, id int) (*models.UserReplacement, error) {
	var r models.UserReplacement
	err := db.Preload("LeaveUser").Preload("ReplacementUser").First(&r, id).Error
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func generateTempCredentials(leaveUserName string) (email, password string, err error) {
	// temp email: temp.<6-random-hex>@replacement.internal
	b := make([]byte, 4)
	if _, err = rand.Read(b); err != nil {
		return
	}
	email = fmt.Sprintf("temp.%s@replacement.internal", hex.EncodeToString(b))

	// 10-char alphanumeric password
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	pb := make([]byte, 10)
	if _, err = rand.Read(pb); err != nil {
		return
	}
	for i, v := range pb {
		pb[i] = chars[int(v)%len(chars)]
	}
	password = string(pb)
	return
}

// ── CRUD ─────────────────────────────────────────────────────────────────────

func (s *UserReplacementService) GetAll() ([]ReplacementResponse, error) {
	var records []models.UserReplacement
	if err := s.db.Preload("LeaveUser").Preload("ReplacementUser").
		Order("created_at DESC").Find(&records).Error; err != nil {
		return nil, err
	}
	out := make([]ReplacementResponse, len(records))
	for i, r := range records {
		out[i] = toReplacementResponse(&r)
	}
	return out, nil
}

func (s *UserReplacementService) GetByID(id int) (*ReplacementResponse, error) {
	r, err := loadReplacement(s.db, id)
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, &util.ResourceNotFoundException{Message: "Replacement not found"}
		}
		return nil, err
	}
	resp := toReplacementResponse(r)
	return &resp, nil
}

func (s *UserReplacementService) Create(req CreateReplacementRequest, createdBy string) (*ReplacementResponse, error) {
	// Validate users exist
	var leaveUser, replUser models.User
	if err := s.db.First(&leaveUser, req.LeaveUserID).Error; err != nil {
		return nil, &util.ResourceNotFoundException{Message: "Leave user not found"}
	}
	if err := s.db.First(&replUser, req.ReplacementUserID).Error; err != nil {
		return nil, &util.ResourceNotFoundException{Message: "Replacement user not found"}
	}
	if req.LeaveUserID == req.ReplacementUserID {
		return nil, &util.BusinessException{StatusCode: 400, Message: "Leave user and replacement user must be different"}
	}

	// Check no active pairing already exists for this leave user
	var existing models.UserReplacement
	if err := s.db.Where("leave_user_id = ?", req.LeaveUserID).First(&existing).Error; err == nil {
		return nil, &util.BusinessException{StatusCode: 400, Message: "A replacement pairing already exists for this user — edit or delete it first"}
	}

	record := &models.UserReplacement{
		LeaveUserID:       req.LeaveUserID,
		ReplacementUserID: req.ReplacementUserID,
		IsActive:          false,
		CreatedBy:         &createdBy,
		UpdatedBy:         &createdBy,
	}
	if err := s.db.Create(record).Error; err != nil {
		slog.Error("[UserReplacementService] Create failed", "error", err)
		return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to create replacement pairing"}
	}

	r, _ := loadReplacement(s.db, record.ID)
	resp := toReplacementResponse(r)
	return &resp, nil
}

func (s *UserReplacementService) Update(id int, req UpdateReplacementRequest, updatedBy string) (*ReplacementResponse, error) {
	r, err := loadReplacement(s.db, id)
	if err != nil {
		return nil, &util.ResourceNotFoundException{Message: "Replacement not found"}
	}
	if r.IsActive {
		return nil, &util.BusinessException{StatusCode: 400, Message: "Cannot edit an active replacement — deactivate it first"}
	}

	if req.LeaveUserID == req.ReplacementUserID {
		return nil, &util.BusinessException{StatusCode: 400, Message: "Leave user and replacement user must be different"}
	}

	if err := s.db.Model(r).Updates(map[string]interface{}{
		"leave_user_id":       req.LeaveUserID,
		"replacement_user_id": req.ReplacementUserID,
		"updated_by":          updatedBy,
	}).Error; err != nil {
		return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to update replacement"}
	}

	r, _ = loadReplacement(s.db, id)
	resp := toReplacementResponse(r)
	return &resp, nil
}

func (s *UserReplacementService) Delete(id int) error {
	var r models.UserReplacement
	if err := s.db.First(&r, id).Error; err != nil {
		return &util.ResourceNotFoundException{Message: "Replacement not found"}
	}
	if r.IsActive {
		return &util.BusinessException{StatusCode: 400, Message: "Cannot delete an active replacement — deactivate it first"}
	}
	return s.db.Delete(&r).Error
}

// ── Activate / Deactivate ────────────────────────────────────────────────────

func (s *UserReplacementService) Activate(id int, updatedBy string) (*ActivateResponse, error) {
	r, err := loadReplacement(s.db, id)
	if err != nil {
		return nil, &util.ResourceNotFoundException{Message: "Replacement not found"}
	}
	if r.IsActive {
		return nil, &util.BusinessException{StatusCode: 400, Message: "Replacement is already active"}
	}

	leaveUserName := ""
	if r.LeaveUser != nil {
		leaveUserName = r.LeaveUser.Name
	}

	// Generate fresh temp credentials
	tempEmail, tempPassword, err := generateTempCredentials(leaveUserName)
	if err != nil {
		return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to generate temp credentials"}
	}

	hashedPassword, err := util.HashPassword(tempPassword)
	if err != nil {
		return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to hash temp password"}
	}

	now := util.Now()
	if err := s.db.Model(r).Updates(map[string]interface{}{
		"is_active":           true,
		"temp_email":          tempEmail,
		"temp_password_hash":  hashedPassword,
		"activated_at":        now,
		"deactivated_at":      nil,
		"updated_by":          updatedBy,
	}).Error; err != nil {
		return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to activate replacement"}
	}

	r, _ = loadReplacement(s.db, id)
	base := toReplacementResponse(r)
	return &ActivateResponse{
		ReplacementResponse: base,
		TempEmail:           tempEmail,
		TempPassword:        tempPassword,
	}, nil
}

func (s *UserReplacementService) Deactivate(id int, updatedBy string) (*ReplacementResponse, error) {
	r, err := loadReplacement(s.db, id)
	if err != nil {
		return nil, &util.ResourceNotFoundException{Message: "Replacement not found"}
	}
	if !r.IsActive {
		return nil, &util.BusinessException{StatusCode: 400, Message: "Replacement is not currently active"}
	}

	now := util.Now()
	if err := s.db.Model(r).Updates(map[string]interface{}{
		"is_active":           false,
		"temp_email":          nil,
		"temp_password_hash":  nil,
		"deactivated_at":      now,
		"updated_by":          updatedBy,
	}).Error; err != nil {
		return nil, &util.BusinessException{StatusCode: 500, Message: "Failed to deactivate replacement"}
	}

	r, _ = loadReplacement(s.db, id)
	resp := toReplacementResponse(r)
	return &resp, nil
}
