package models

import "time"

// UserReplacement stores the pairing between a user who may go on leave (LeaveUser)
// and the person who will cover for them (ReplacementUser).
// The pairing is created once by an admin and reused every time a leave occurs.
// Temp credentials (TempEmail + TempPasswordHash) are generated only when IsActive = true.
// Deactivating clears the temp credentials so they can never be reused.
type UserReplacement struct {
	ID                  int        `gorm:"primaryKey;autoIncrement;column:id" json:"id"`
	LeaveUserID         int        `gorm:"not null;column:leave_user_id" json:"leaveUserId"`
	ReplacementUserID   int        `gorm:"not null;column:replacement_user_id" json:"replacementUserId"`
	IsActive            bool       `gorm:"column:is_active;default:false" json:"isActive"`
	TempEmail           *string    `gorm:"uniqueIndex;size:191;column:temp_email" json:"tempEmail,omitempty"`
	TempPasswordHash    *string    `gorm:"column:temp_password_hash" json:"-"`
	ActivatedAt         *time.Time `gorm:"column:activated_at" json:"activatedAt"`
	DeactivatedAt       *time.Time `gorm:"column:deactivated_at" json:"deactivatedAt"`
	CreatedBy           *string    `gorm:"column:created_by" json:"createdBy"`
	UpdatedBy           *string    `gorm:"column:updated_by" json:"updatedBy"`
	CreatedAt           time.Time  `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt           time.Time  `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`

	LeaveUser       *User `gorm:"foreignKey:LeaveUserID" json:"leaveUser,omitempty"`
	ReplacementUser *User `gorm:"foreignKey:ReplacementUserID" json:"replacementUser,omitempty"`
}

func (UserReplacement) TableName() string { return "user_replacements" }
