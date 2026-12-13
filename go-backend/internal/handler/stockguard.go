package handler

import (
	"errors"
	"fmt"
	"net/http"
	"sort"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/service"
	"github.com/nilesh/pos-backend/internal/util"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// requireStockTx makes sure the named product (outlet 1) has at least `needed`
// in stock, honouring the product's allow_negative_stock flag. The inventory
// row is locked so two simultaneous requests cannot both pass. Callers run it
// inside the same transaction that deducts the stock.
//
// A missing inventory record counts as zero stock.
func requireStockTx(tx *gorm.DB, productName string, needed float64) error {
	need := decimal.NewFromFloat(needed).Round(2)
	if !need.GreaterThan(decimal.Zero) {
		return nil
	}
	var prod models.Product
	if err := tx.Select("id", "name", "unit_of_measure", "allow_negative_stock").
		Where("name = ?", productName).First(&prod).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &util.BusinessException{
				StatusCode: http.StatusBadRequest,
				Message:    fmt.Sprintf("Insufficient stock for %s. No stock available.", productName),
			}
		}
		return err
	}
	if prod.AllowNegativeStock {
		return nil
	}
	available := decimal.Zero
	var inv models.Inventory
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "quantity_on_hand").
		Where("product_id = ? AND outlet_id = ?", prod.ID, 1).
		First(&inv).Error
	switch {
	case err == nil:
		available = inv.QuantityOnHand
	case !errors.Is(err, gorm.ErrRecordNotFound):
		return err
	}
	if need.GreaterThan(available) {
		return &util.BusinessException{
			StatusCode: http.StatusBadRequest,
			Message: fmt.Sprintf("Insufficient stock for %s. Available: %s %s, needed: %s %s.",
				prod.Name, available.String(), prod.UnitOfMeasure, need.String(), prod.UnitOfMeasure),
		}
	}
	return nil
}

// adjustSiloInventoryTx adds delta to the named product's inventory (outlet 1)
// using the given transaction.
func adjustSiloInventoryTx(tx *gorm.DB, productName string, delta float64) error {
	var prod models.Product
	if tx.Where("name = ?", productName).First(&prod).Error != nil {
		return nil
	}
	var inv models.Inventory
	if tx.Where("product_id = ? AND outlet_id = ?", prod.ID, 1).First(&inv).Error != nil {
		inv = models.Inventory{ProductID: prod.ID, OutletID: 1}
		if err := tx.Create(&inv).Error; err != nil {
			return err
		}
	}
	return tx.Model(&inv).UpdateColumn("quantity_on_hand",
		gorm.Expr("quantity_on_hand + ?", delta)).Error
}

func logMovementTx(tx *gorm.DB, productName string, delta float64, unit, reason, refType string, refID uint) error {
	return tx.Create(&models.InventoryMovement{
		ProductName: productName,
		Delta:       delta,
		Unit:        unit,
		Reason:      reason,
		RefType:     refType,
		RefID:       refID,
	}).Error
}

// txError sends a BusinessException from a failed transaction as-is, and any
// other error as a generic 500 with the given message.
func txError(w http.ResponseWriter, err error, fallback string) {
	var be *util.BusinessException
	if errors.As(err, &be) {
		handleError(w, be)
		return
	}
	util.SendError(w, http.StatusInternalServerError, fallback)
}

// applyNamedDeltasTx applies a set of stock changes (product name → change) in one
// transaction. Every product whose NET change is a reduction must have enough stock
// (honouring allow_negative_stock), otherwise nothing is applied. With convertUnits the
// deltas are given in kg and converted to the product's base unit (e.g. brass) the same
// way the construction entries always did.
func applyNamedDeltasTx(tx *gorm.DB, deltas map[string]float64, convertUnits bool) error {
	names := make([]string, 0, len(deltas))
	for n := range deltas {
		names = append(names, n)
	}
	sort.Strings(names)

	eff := make(map[string]float64, len(deltas))
	for _, n := range names {
		d := deltas[n]
		if convertUnits {
			var prod models.Product
			if tx.Where("name = ?", n).First(&prod).Error == nil &&
				prod.SaleUOM != nil && prod.UnitOfMeasure != *prod.SaleUOM && prod.SaleFactor.IsPositive() {
				f, _ := prod.SaleFactor.Float64()
				d = d / f
			}
		}
		eff[n] = d
	}
	for _, n := range names {
		if eff[n] < -1e-9 {
			if err := requireStockTx(tx, n, -eff[n]); err != nil {
				return err
			}
		}
	}
	for _, n := range names {
		if eff[n] > -1e-9 && eff[n] < 1e-9 {
			continue
		}
		if err := adjustSiloInventoryTx(tx, n, eff[n]); err != nil {
			return err
		}
	}
	return nil
}

// trackNamedDeltasTx is applyNamedDeltasTx with a movement log entry for every
// product whose stock changed.
func trackNamedDeltasTx(tx *gorm.DB, deltas map[string]float64, reason, refType string, refID uint) error {
	names := make([]string, 0, len(deltas))
	for n := range deltas {
		names = append(names, n)
	}
	ids := []int{}
	if len(names) > 0 {
		if err := tx.Model(&models.Product{}).Where("name IN ?", names).Pluck("id", &ids).Error; err != nil {
			return err
		}
	}
	return service.TrackStock(tx, 1, ids, reason, refType, refID, func() error {
		return applyNamedDeltasTx(tx, deltas, false)
	})
}

// constructionDeltas returns the stock change of a construction entry
// (sign -1 = consumed by the entry, +1 = given back).
func constructionDeltas(row models.Construction, sign float64) map[string]float64 {
	m := map[string]float64{}
	if row.CementKg > 0 && row.SiloType != "" {
		m[constructionSiloProduct(row.SiloType)] += sign * row.CementKg
	}
	if row.CrushSandKg > 0 {
		m["CRUSHED SAND"] += sign * row.CrushSandKg / 5000
	}
	if row.DustKg > 0 {
		m["DUST"] += sign * row.DustKg / 3000
	}
	if row.Metal10mmKg > 0 {
		m["10MM METAL"] += sign * row.Metal10mmKg / 4900
	}
	if row.Metal20mmKg > 0 {
		m["20MM METAL"] += sign * row.Metal20mmKg / 4750
	}
	return m
}

func mergeDeltas(parts ...map[string]float64) map[string]float64 {
	out := map[string]float64{}
	for _, p := range parts {
		for k, v := range p {
			out[k] += v
		}
	}
	return out
}

// cuttingDeltas is the stock change (kg) of a sheet-cutting entry: the from-sheet is
// used up and the to-sheet is produced. sign -1 reverses an existing entry.
func cuttingDeltas(from, to string, qty float64, sign float64) map[string]float64 {
	m := map[string]float64{}
	m[from] += -sign * sheetKg(from, qty)
	m[to] += sign * sheetKg(to, qty)
	return m
}
