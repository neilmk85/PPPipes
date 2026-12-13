package service

import (
	"errors"
	"fmt"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/util"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func insufficientStock(name string, available decimal.Decimal, uom string, needed decimal.Decimal) error {
	if available.IsNegative() {
		available = decimal.Zero
	}
	return &util.BusinessException{
		StatusCode: 400,
		Status:     400,
		Message: fmt.Sprintf("Insufficient stock for %s. Available: %s %s, needed: %s %s.",
			name, available.String(), uom, needed.String(), uom),
	}
}

// requireStockByID makes sure the product has at least `needed` on hand at the
// outlet, honouring the product's allow_negative_stock flag. The inventory row
// is locked so concurrent requests cannot both pass. A missing inventory
// record counts as zero stock. Call it inside the transaction that deducts.
func requireStockByID(tx *gorm.DB, productID, outletID int, needed decimal.Decimal) error {
	needed = needed.Round(4)
	if !needed.GreaterThan(decimal.Zero) {
		return nil
	}
	var prod models.Product
	if err := tx.Select("id", "name", "unit_of_measure", "allow_negative_stock").First(&prod, productID).Error; err != nil {
		return err
	}
	if prod.AllowNegativeStock {
		return nil
	}
	available := decimal.Zero
	var inv models.Inventory
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "quantity_on_hand").
		Where("product_id = ? AND outlet_id = ?", productID, outletID).
		First(&inv).Error
	switch {
	case err == nil:
		available = inv.QuantityOnHand
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}
	if needed.GreaterThan(available) {
		return insufficientStock(prod.Name, available, prod.UnitOfMeasure, needed)
	}
	return nil
}

// snapshotStock records the current on-hand quantity of the given products.
func snapshotStock(tx *gorm.DB, outletID int, ids []int) map[int]decimal.Decimal {
	out := map[int]decimal.Decimal{}
	if len(ids) == 0 {
		return out
	}
	var rows []models.Inventory
	tx.Select("product_id", "quantity_on_hand").
		Where("outlet_id = ? AND product_id IN ?", outletID, ids).Find(&rows)
	for _, r := range rows {
		out[r.ProductID] = r.QuantityOnHand
	}
	return out
}

// verifyNoNewNegative fails when a product ended up below zero AND lower than
// it was before (so unrelated edits to an already-negative product still work).
func verifyNoNewNegative(tx *gorm.DB, outletID int, before map[int]decimal.Decimal) error {
	ids := make([]int, 0, len(before))
	for id := range before {
		ids = append(ids, id)
	}
	after := snapshotStock(tx, outletID, ids)
	for id, was := range before {
		now := after[id]
		if now.IsNegative() && now.LessThan(was) {
			var prod models.Product
			if err := tx.Select("id", "name", "unit_of_measure", "allow_negative_stock").First(&prod, id).Error; err != nil {
				return err
			}
			if prod.AllowNegativeStock {
				continue
			}
			avail := was
			return insufficientStock(prod.Name, avail, prod.UnitOfMeasure, was.Sub(now))
		}
	}
	return nil
}
