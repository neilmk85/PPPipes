package service

import (
	"sort"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// TrackStock runs change and writes one movement record for every product whose
// stock at the outlet actually changed, with the real stock before and after.
// Pass the product ids the change can touch, or nil to watch the whole outlet.
// Run it inside the transaction that changes the stock.
func TrackStock(tx *gorm.DB, outletID int, ids []int, reason, refType string, refID uint, change func() error) error {
	before, err := stockLevels(tx, outletID, ids)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	after, err := stockLevels(tx, outletID, ids)
	if err != nil {
		return err
	}

	changed := make([]int, 0, len(after))
	for id, qty := range after {
		if !qty.Equal(before[id]) {
			changed = append(changed, id)
		}
	}
	sort.Ints(changed)

	for _, id := range changed {
		var prod models.Product
		if err := tx.Select("id", "name", "unit_of_measure").First(&prod, id).Error; err != nil {
			return err
		}
		was, is := before[id].InexactFloat64(), after[id].InexactFloat64()
		if err := tx.Create(&models.InventoryMovement{
			ProductName:   prod.Name,
			Delta:         after[id].Sub(before[id]).InexactFloat64(),
			Unit:          prod.UnitOfMeasure,
			BalanceBefore: &was,
			BalanceAfter:  &is,
			Reason:        reason,
			RefType:       refType,
			RefID:         refID,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

// stockLevels returns on-hand quantity by product id. A product without an
// inventory record is absent, which reads as zero.
func stockLevels(tx *gorm.DB, outletID int, ids []int) (map[int]decimal.Decimal, error) {
	out := map[int]decimal.Decimal{}
	if ids != nil && len(ids) == 0 {
		return out, nil
	}
	q := tx.Select("product_id", "quantity_on_hand").Where("outlet_id = ?", outletID)
	if ids != nil {
		q = q.Where("product_id IN ?", ids)
	}
	var rows []models.Inventory
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ProductID] = r.QuantityOnHand
	}
	return out, nil
}
