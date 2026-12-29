package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/service"
	"github.com/nilesh/pos-backend/internal/util"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BusinessHandler handles CRUD for all business-page models.
type BusinessHandler struct {
	db              *gorm.DB
	uploadsDir      string
	maxFileSize     int64
	pipePurchaseSvc *service.PipePurchaseService
}

func NewBusinessHandler(db *gorm.DB, uploadsDir string, maxFileSize int64, svc *service.PipePurchaseService) *BusinessHandler {
	return &BusinessHandler{db: db, uploadsDir: uploadsDir, maxFileSize: maxFileSize, pipePurchaseSvc: svc}
}

// ─── helpers ──────────────────────────────────────────────────────────────────

func parseID(r *http.Request) (uint, error) {
	v, err := strconv.ParseUint(r.PathValue("id"), 10, 64)
	return uint(v), err
}

func applyDateRange(q *gorm.DB, r *http.Request) *gorm.DB {
	if f := r.URL.Query().Get("from"); f != "" {
		q = q.Where("date >= ?", f)
	}
	if t := r.URL.Query().Get("to"); t != "" {
		q = q.Where("date <= ?", t)
	}
	return q
}

// ─── Diesel helpers ───────────────────────────────────────────────────────────

const dieselProductID = 207

func parseDieselLitres(v string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f
}

func adjustDieselInventory(tx *gorm.DB, delta float64, reason, refType string, refID uint) error {
	// Diesel used must be covered by the stock on hand.
	if delta < 0 {
		if err := requireStockTx(tx, "Diesel", -delta); err != nil {
			return err
		}
	}
	return service.TrackStock(tx, 1, []int{dieselProductID}, reason, refType, refID, func() error {
		return tx.Exec(
			"UPDATE inventory SET quantity_on_hand = quantity_on_hand + ?, last_stock_update = NOW() WHERE product_id = ?",
			delta, dieselProductID,
		).Error
	})
}

// ─── Cement Bags ──────────────────────────────────────────────────────────────

const cementBagsProductID = 221

// adjustCementBagInventory adds delta (negative = deduct) to the Cement Bags inventory.
// A deduction larger than the stock on hand is refused unless the product allows
// negative stock. Additions (delete, reduced quantity) are always applied.
// Must run inside a transaction so the stock check and the update stay together.
func adjustCementBagInventory(tx *gorm.DB, delta float64, reason string, refID uint) error {
	if delta < 0 {
		if err := checkCementBagStock(tx, decimal.NewFromFloat(-delta).Round(2)); err != nil {
			return err
		}
	}
	return service.TrackStock(tx, 1, []int{cementBagsProductID}, reason, "CEMENT_BAGS", refID, func() error {
		return tx.Exec(
			"UPDATE inventory SET quantity_on_hand = quantity_on_hand + ?, last_stock_update = NOW() WHERE product_id = ?",
			delta, cementBagsProductID,
		).Error
	})
}

// checkCementBagStock honours the product's allow_negative_stock flag.
// The stock rows are locked so two simultaneous entries cannot both pass.
func checkCementBagStock(tx *gorm.DB, needed decimal.Decimal) error {
	var product models.Product
	if err := tx.Select("id", "allow_negative_stock").First(&product, cementBagsProductID).Error; err != nil {
		return err
	}
	if product.AllowNegativeStock {
		return nil
	}
	var stock []models.Inventory
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Select("id", "quantity_on_hand").
		Where("product_id = ?", cementBagsProductID).
		Find(&stock).Error; err != nil {
		return err
	}
	// No stock record means nothing is available.
	available := decimal.Zero
	for i, s := range stock {
		if i == 0 || s.QuantityOnHand.LessThan(available) {
			available = s.QuantityOnHand
		}
	}
	if needed.GreaterThan(available) {
		return &util.BusinessException{
			StatusCode: http.StatusBadRequest,
			Message: fmt.Sprintf("Insufficient Cement Bags stock. Available: %s bags, needed: %s bags.",
				available.String(), needed.String()),
		}
	}
	return nil
}

func (h *BusinessHandler) ListCementBags(w http.ResponseWriter, r *http.Request) {
	var rows []models.CementBag
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch cement bags")
		return
	}
	util.SendSuccess(w, "Cement bags retrieved", rows)
}

func (h *BusinessHandler) CreateCementBag(w http.ResponseWriter, r *http.Request) {
	var row models.CementBag
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if row.Quantity <= 0 {
		util.SendError(w, http.StatusBadRequest, "Quantity must be greater than zero")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return adjustCementBagInventory(tx, -row.Quantity, "Cement bags used", uint(row.ID))
	}); err != nil {
		var be *util.BusinessException
		if errors.As(err, &be) {
			handleError(w, be)
			return
		}
		util.SendError(w, http.StatusInternalServerError, "Failed to create cement bag entry")
		return
	}
	util.SendSuccess(w, "Cement bag entry created", row)
}

func (h *BusinessHandler) UpdateCementBag(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.CementBag
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	oldQty := old.Quantity
	if err := json.NewDecoder(r.Body).Decode(&old); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	old.ID = id
	if old.Quantity <= 0 {
		util.SendError(w, http.StatusBadRequest, "Quantity must be greater than zero")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&old).Error; err != nil {
			return err
		}
		// restore old qty then deduct new qty (net = new - old)
		return adjustCementBagInventory(tx, oldQty-old.Quantity, "Cement bag entry updated", uint(old.ID))
	}); err != nil {
		var be *util.BusinessException
		if errors.As(err, &be) {
			handleError(w, be)
			return
		}
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", old)
}

func (h *BusinessHandler) DeleteCementBag(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.CementBag
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.CementBag{}, id).Error; err != nil {
			return err
		}
		return adjustCementBagInventory(tx, row.Quantity, "Cement bag entry deleted", uint(row.ID))
	}); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Vehicles ─────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListVehicles(w http.ResponseWriter, r *http.Request) {
	var rows []models.Vehicle
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch vehicles")
		return
	}
	util.SendSuccess(w, "Vehicles retrieved", rows)
}

func (h *BusinessHandler) CreateVehicle(w http.ResponseWriter, r *http.Request) {
	var row models.Vehicle
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	diesel := parseDieselLitres(row.CraneDiesel) + parseDieselLitres(row.JcbDiesel)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if diesel > 0 {
			if err := adjustDieselInventory(tx, -diesel, "Vehicle diesel", "VEHICLE", uint(row.ID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to create vehicle entry")
		return
	}
	util.SendSuccess(w, "Vehicle entry created", row)
}

func (h *BusinessHandler) UpdateVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.Vehicle
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	oldDiesel := parseDieselLitres(old.CraneDiesel) + parseDieselLitres(old.JcbDiesel)
	var row models.Vehicle
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.CreatedAt = old.CreatedAt
	newDiesel := parseDieselLitres(row.CraneDiesel) + parseDieselLitres(row.JcbDiesel)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		diff := newDiesel - oldDiesel
		if diff != 0 {
			if err := adjustDieselInventory(tx, -diff, "Vehicle entry updated", "VEHICLE", uint(row.ID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.Vehicle
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	diesel := parseDieselLitres(row.CraneDiesel) + parseDieselLitres(row.JcbDiesel)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.Vehicle{}, id).Error; err != nil {
			return err
		}
		if diesel > 0 {
			if err := adjustDieselInventory(tx, diesel, "Vehicle entry deleted", "VEHICLE", uint(row.ID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Maintenance ──────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListMaintenance(w http.ResponseWriter, r *http.Request) {
	var rows []models.Maintenance
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch maintenance")
		return
	}
	util.SendSuccess(w, "Maintenance entries retrieved", rows)
}

func (h *BusinessHandler) CreateMaintenance(w http.ResponseWriter, r *http.Request) {
	var row models.Maintenance
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create maintenance entry")
		return
	}
	util.SendSuccess(w, "Maintenance entry created", row)
}

func (h *BusinessHandler) UpdateMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.Maintenance
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.Maintenance{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Silo Fills ───────────────────────────────────────────────────────────────
// Cement filled INTO the silos from supplier delivery.
// Creating a fill ADDS to "Silo CEMENT (CORE/COATING)" inventory.
// Deleting a fill DEDUCTS from inventory.

func (h *BusinessHandler) ListSiloFills(w http.ResponseWriter, r *http.Request) {
	var rows []models.SiloFill
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch silo fills")
		return
	}
	util.SendSuccess(w, "Silo fills retrieved", rows)
}

func (h *BusinessHandler) cementStockKg() (float64, error) {
	var prod models.Product
	if err := h.db.Where("name = ?", "CEMENT").First(&prod).Error; err != nil {
		return 0, err
	}
	var inv models.Inventory
	if err := h.db.Where("product_id = ? AND outlet_id = ?", prod.ID, 1).First(&inv).Error; err != nil {
		return 0, nil // no inventory record yet = 0 stock
	}
	return inv.QuantityOnHand.InexactFloat64() * 1000, nil
}

func (h *BusinessHandler) CreateSiloFill(w http.ResponseWriter, r *http.Request) {
	var row models.SiloFill
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	mt := row.QuantityMT.InexactFloat64()
	spinning, coating := siloFillKg(row)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		// CEMENT stock must cover the fill quantity
		if err := requireStockTx(tx, "CEMENT", mt); err != nil {
			return err
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "CEMENT", -mt); err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "Silo CEMENT (CORE)", spinning); err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "Silo CEMENT (COATING)", coating); err != nil {
			return err
		}
		if err := logMovementTx(tx, "CEMENT", -mt, "MT", siloLabel(row.SiloNumber)+" fill", "SILO_FILL", row.ID); err != nil {
			return err
		}
		if spinning > 0 {
			if err := logMovementTx(tx, "Silo CEMENT (CORE)", spinning, "kg", siloLabel(row.SiloNumber)+" fill", "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		if coating > 0 {
			if err := logMovementTx(tx, "Silo CEMENT (COATING)", coating, "kg", siloLabel(row.SiloNumber)+" fill", "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to create silo fill")
		return
	}
	util.SendSuccess(w, "Silo fill created", row)
}

func (h *BusinessHandler) UpdateSiloFill(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.SiloFill
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	var row models.SiloFill
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.CreatedAt = old.CreatedAt
	oldSpinning, oldCoating := siloFillKg(old)
	newSpinning, newCoating := siloFillKg(row)
	cementDelta := old.QuantityMT.InexactFloat64() - row.QuantityMT.InexactFloat64()
	coreDelta := newSpinning - oldSpinning
	coatDelta := newCoating - oldCoating
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		// Any reduction of a stock (more cement taken from CEMENT, less cement in a silo) must be covered.
		if err := requireStockTx(tx, "CEMENT", -cementDelta); err != nil {
			return err
		}
		if err := requireStockTx(tx, "Silo CEMENT (CORE)", -coreDelta); err != nil {
			return err
		}
		if err := requireStockTx(tx, "Silo CEMENT (COATING)", -coatDelta); err != nil {
			return err
		}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "CEMENT", cementDelta); err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "Silo CEMENT (CORE)", coreDelta); err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "Silo CEMENT (COATING)", coatDelta); err != nil {
			return err
		}
		label := siloLabel(row.SiloNumber) + " fill updated"
		if cementDelta != 0 {
			if err := logMovementTx(tx, "CEMENT", cementDelta, "MT", label, "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		if coreDelta != 0 {
			if err := logMovementTx(tx, "Silo CEMENT (CORE)", coreDelta, "kg", label, "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		if coatDelta != 0 {
			if err := logMovementTx(tx, "Silo CEMENT (COATING)", coatDelta, "kg", label, "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to update silo fill")
		return
	}
	util.SendSuccess(w, "Silo fill updated", row)
}

func (h *BusinessHandler) DeleteSiloFill(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.SiloFill
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	spinning, coating := siloFillKg(row)
	mt := row.QuantityMT.InexactFloat64()
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		// Deleting a fill takes its cement back out of the silo, so the silo must still hold it.
		if err := requireStockTx(tx, "Silo CEMENT (CORE)", spinning); err != nil {
			return err
		}
		if err := requireStockTx(tx, "Silo CEMENT (COATING)", coating); err != nil {
			return err
		}
		if err := tx.Delete(&models.SiloFill{}, id).Error; err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "CEMENT", mt); err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "Silo CEMENT (CORE)", -spinning); err != nil {
			return err
		}
		if err := adjustSiloInventoryTx(tx, "Silo CEMENT (COATING)", -coating); err != nil {
			return err
		}
		label := siloLabel(row.SiloNumber) + " fill deleted"
		if err := logMovementTx(tx, "CEMENT", mt, "MT", label, "SILO_FILL", row.ID); err != nil {
			return err
		}
		if spinning > 0 {
			if err := logMovementTx(tx, "Silo CEMENT (CORE)", -spinning, "kg", label, "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		if coating > 0 {
			if err := logMovementTx(tx, "Silo CEMENT (COATING)", -coating, "kg", label, "SILO_FILL", row.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to delete silo fill")
		return
	}
	util.SendSuccess(w, "Silo fill deleted", nil)
}

// ─── Silo Extractions ─────────────────────────────────────────────────────────
// Cement extracted FROM a silo for production use.
// Creating an extraction DEDUCTS from inventory; deleting adds back.

func (h *BusinessHandler) ListSiloExtractions(w http.ResponseWriter, r *http.Request) {
	var rows []models.SiloExtraction
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if siloNo := r.URL.Query().Get("silo"); siloNo != "" {
		q = q.Where("silo_number = ?", siloNo)
	}
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch silo extractions")
		return
	}
	util.SendSuccess(w, "Silo extractions retrieved", rows)
}

func siloValueToKg(val, unit string) float64 {
	if val == "" {
		return 0
	}
	f, err := strconv.ParseFloat(val, 64)
	if err != nil || f <= 0 {
		return 0
	}
	if unit == "MT" {
		return f * 1000
	}
	return f
}

func (h *BusinessHandler) CreateSiloExtraction(w http.ResponseWriter, r *http.Request) {
	// Accept both mobile format { siloNumber, quantityMt } and web format { silo1Value, silo1Unit, ... }
	var body struct {
		Date       string  `json:"date"`
		SiloNumber int     `json:"siloNumber"`
		QuantityMt float64 `json:"quantityMt"`
		Notes      string  `json:"notes"`
		Silo1Value string  `json:"silo1Value"`
		Silo1Unit  string  `json:"silo1Unit"`
		Silo2Value string  `json:"silo2Value"`
		Silo2Unit  string  `json:"silo2Unit"`
		Silo3Value string  `json:"silo3Value"`
		Silo3Unit  string  `json:"silo3Unit"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row := models.SiloExtraction{
		Silo1Value: body.Silo1Value,
		Silo1Unit:  body.Silo1Unit,
		Silo2Value: body.Silo2Value,
		Silo2Unit:  body.Silo2Unit,
		Silo3Value: body.Silo3Value,
		Silo3Unit:  body.Silo3Unit,
		Notes:      body.Notes,
	}
	// Parse date
	if _, err := time.Parse("2006-01-02", body.Date); err == nil {
		row.Date = models.DateOnly(body.Date)
	}
	// Mobile format: map siloNumber+quantityMt to the right silo field
	if body.SiloNumber >= 1 && body.SiloNumber <= 3 && body.QuantityMt > 0 {
		val := strconv.FormatFloat(body.QuantityMt, 'f', 4, 64)
		switch body.SiloNumber {
		case 1:
			row.Silo1Value = val
			row.Silo1Unit = "MT"
		case 2:
			row.Silo2Value = val
			row.Silo2Unit = "MT"
		case 3:
			row.Silo3Value = val
			row.Silo3Unit = "MT"
		}
	}
	if row.Silo1Unit == "" {
		row.Silo1Unit = "MT"
	}
	if row.Silo2Unit == "" {
		row.Silo2Unit = "MT"
	}
	if row.Silo3Unit == "" {
		row.Silo3Unit = "MT"
	}
	kg1 := siloValueToKg(row.Silo1Value, row.Silo1Unit)
	kg2 := siloValueToKg(row.Silo2Value, row.Silo2Unit)
	kg3 := siloValueToKg(row.Silo3Value, row.Silo3Unit)
	if kg1 == 0 && kg2 == 0 && kg3 == 0 {
		util.SendError(w, http.StatusBadRequest, "At least one silo must have a positive quantity")
		return
	}
	coreKg := kg1 + kg2
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		// The silo must hold what is being taken out of it.
		if err := requireStockTx(tx, "Silo CEMENT (CORE)", coreKg); err != nil {
			return err
		}
		if err := requireStockTx(tx, "Silo CEMENT (COATING)", kg3); err != nil {
			return err
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if coreKg > 0 {
			if err := adjustSiloInventoryTx(tx, "Silo CEMENT (CORE)", -coreKg); err != nil {
				return err
			}
			if err := logMovementTx(tx, "Silo CEMENT (CORE)", -coreKg, "kg", "Silo extraction", "SILO_EXTRACTION", row.ID); err != nil {
				return err
			}
		}
		if kg3 > 0 {
			if err := adjustSiloInventoryTx(tx, "Silo CEMENT (COATING)", -kg3); err != nil {
				return err
			}
			if err := logMovementTx(tx, "Silo CEMENT (COATING)", -kg3, "kg", "Silo extraction", "SILO_EXTRACTION", row.ID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to create silo extraction")
		return
	}
	util.SendSuccess(w, "Silo extraction created", row)
}

func (h *BusinessHandler) DeleteSiloExtraction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.SiloExtraction
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := h.db.Delete(&models.SiloExtraction{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete silo extraction")
		return
	}
	kg1 := siloValueToKg(row.Silo1Value, row.Silo1Unit)
	kg2 := siloValueToKg(row.Silo2Value, row.Silo2Unit)
	kg3 := siloValueToKg(row.Silo3Value, row.Silo3Unit)
	coreKg := kg1 + kg2
	if coreKg > 0 {
		h.adjustSiloInventory("Silo CEMENT (CORE)", coreKg)
		h.logMovement("Silo CEMENT (CORE)", coreKg, "kg", "Silo extraction deleted", "SILO_EXTRACTION", row.ID)
	}
	if kg3 > 0 {
		h.adjustSiloInventory("Silo CEMENT (COATING)", kg3)
		h.logMovement("Silo CEMENT (COATING)", kg3, "kg", "Silo extraction deleted", "SILO_EXTRACTION", row.ID)
	}
	util.SendSuccess(w, "Silo extraction deleted", nil)
}

// ResetSilo3 POST /api/business/silo-3-reset
// Creates a reset record; GetSiloSummary will only count fills/consumption after this point.
func (h *BusinessHandler) ResetSilo3(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Notes string `json:"notes"`
	}
	json.NewDecoder(r.Body).Decode(&body)

	reset := models.SiloReset{SiloNumber: 3, Notes: body.Notes}
	if err := h.db.Create(&reset).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to reset silo 3")
		return
	}
	util.SendSuccess(w, "Silo 3 reset to zero", reset)
}

// GetSiloSummary returns per-silo totals (filled MT, consumed MT from production, balance MT).
// Consumption is auto-derived from material_consumptions:
//   - Silo 1+2 (Spinning): cement consumed in SPINNING stage entries
//   - Silo 3 (Coating):    cement consumed in COATING stage entries
//
// Silo 3 respects the latest reset: only fills and coating consumption recorded
// after the reset timestamp are counted.
func (h *BusinessHandler) GetSiloSummary(w http.ResponseWriter, r *http.Request) {
	// 0. Check for latest Silo 3 reset
	var latestReset models.SiloReset
	var silo3ResetAt *time.Time
	if err := h.db.Where("silo_number = 3").Order("created_at DESC").First(&latestReset).Error; err == nil {
		t := latestReset.CreatedAt
		silo3ResetAt = &t
	}

	// 1. Filled per silo — handles both old (silo1_value/silo2_value/silo3_value) and new (silo_number/quantity_mt) formats
	type FillTotals struct {
		TotalS1 float64 `gorm:"column:total_s1"`
		TotalS2 float64 `gorm:"column:total_s2"`
		TotalS3 float64 `gorm:"column:total_s3"`
	}
	var ft FillTotals
	h.db.Model(&models.SiloFill{}).
		Select(`COALESCE(SUM(CASE WHEN silo_number=1 THEN quantity_mt WHEN (silo_number IS NULL OR silo_number=0) AND silo1_value IS NOT NULL AND silo1_value!='' THEN CAST(silo1_value AS DECIMAL(10,4)) ELSE 0 END),0) as total_s1,
		        COALESCE(SUM(CASE WHEN silo_number=2 THEN quantity_mt WHEN (silo_number IS NULL OR silo_number=0) AND silo2_value IS NOT NULL AND silo2_value!='' THEN CAST(silo2_value AS DECIMAL(10,4)) ELSE 0 END),0) as total_s2,
		        COALESCE(SUM(CASE WHEN silo_number=3 THEN quantity_mt WHEN (silo_number IS NULL OR silo_number=0) AND silo3_value IS NOT NULL AND silo3_value!='' THEN CAST(silo3_value AS DECIMAL(10,4)) ELSE 0 END),0) as total_s3`).
		Scan(&ft)

	filledMT := map[int]float64{1: ft.TotalS1, 2: ft.TotalS2, 3: ft.TotalS3}

	// Recalculate Silo 3 fills post-reset
	if silo3ResetAt != nil {
		var silo3Total float64
		h.db.Model(&models.SiloFill{}).
			Select("COALESCE(SUM(CASE WHEN silo_number=3 THEN quantity_mt WHEN (silo_number IS NULL OR silo_number=0) AND silo3_value IS NOT NULL AND silo3_value!='' THEN CAST(silo3_value AS DECIMAL(10,4)) ELSE 0 END),0)").
			Where("created_at > ?", silo3ResetAt).
			Scan(&silo3Total)
		filledMT[3] = silo3Total
	}

	// 2. Cement consumed by stage — quantities may be in kg or MT; normalise to MT
	cementConsumedMT := func(stageType string, afterTime *time.Time) float64 {
		var total float64
		query := `
			SELECT COALESCE(SUM(
				CASE
					WHEN UPPER(mc.uom) = 'MT' THEN mc.consumed_qty
					ELSE mc.consumed_qty / 1000
				END
			), 0)
			FROM material_consumptions mc
			JOIN production_entries pe ON mc.production_entry_id = pe.id
			JOIN products p            ON mc.material_product_id  = p.id
			WHERE pe.stage_type = ?
			  AND LOWER(p.name) LIKE '%cement%'`
		if afterTime != nil {
			query += " AND pe.created_at > ?"
			h.db.Raw(query, stageType, afterTime).Scan(&total)
		} else {
			h.db.Raw(query, stageType).Scan(&total)
		}
		return total
	}

	spinningConsumed := cementConsumedMT("SPINNING", nil)
	coatingConsumed := cementConsumedMT("COATING", silo3ResetAt)

	type SiloStat struct {
		SiloNumber    int     `json:"siloNumber"`
		Label         string  `json:"label"`
		Stage         string  `json:"stage"`
		TotalFilledMT float64 `json:"totalFilledMt"`
		ConsumedMT    float64 `json:"consumedMt"`
		BalanceMT     float64 `json:"balanceMt"`
	}

	// Distribute spinning consumption across Silo 1+2 proportional to fills,
	// or split evenly if no fills yet.
	s1Filled := filledMT[1]
	s2Filled := filledMT[2]
	spinTotal := s1Filled + s2Filled
	var s1Consumed, s2Consumed float64
	if spinTotal > 0 {
		s1Consumed = spinningConsumed * (s1Filled / spinTotal)
		s2Consumed = spinningConsumed * (s2Filled / spinTotal)
	} else {
		s1Consumed = spinningConsumed / 2
		s2Consumed = spinningConsumed / 2
	}

	summary := []SiloStat{
		{
			SiloNumber:    1,
			Label:         "Silo 1",
			Stage:         "SPINNING",
			TotalFilledMT: s1Filled,
			ConsumedMT:    s1Consumed,
			BalanceMT:     s1Filled - s1Consumed,
		},
		{
			SiloNumber:    2,
			Label:         "Silo 2",
			Stage:         "SPINNING",
			TotalFilledMT: s2Filled,
			ConsumedMT:    s2Consumed,
			BalanceMT:     s2Filled - s2Consumed,
		},
		{
			SiloNumber:    3,
			Label:         "Silo 3",
			Stage:         "COATING",
			TotalFilledMT: filledMT[3],
			ConsumedMT:    coatingConsumed,
			BalanceMT:     filledMT[3] - coatingConsumed,
		},
	}

	type resp struct {
		Silos              []SiloStat `json:"silos"`
		SpinningConsumedMT float64    `json:"spinningConsumedMt"`
		CoatingConsumedMT  float64    `json:"coatingConsumedMt"`
	}
	util.SendSuccess(w, "Silo summary retrieved", resp{
		Silos:              summary,
		SpinningConsumedMT: spinningConsumed,
		CoatingConsumedMT:  coatingConsumed,
	})
}

// ─── Silo ─────────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListSilos(w http.ResponseWriter, r *http.Request) {
	var rows []models.Silo
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch silo entries")
		return
	}
	util.SendSuccess(w, "Silo entries retrieved", rows)
}

func (h *BusinessHandler) CreateSilo(w http.ResponseWriter, r *http.Request) {
	var row models.Silo
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create silo entry")
		return
	}
	util.SendSuccess(w, "Silo entry created", row)
}

func (h *BusinessHandler) UpdateSilo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.Silo
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteSilo(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.Silo{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Silo Extraction ──────────────────────────────────────────────────────────

// adjustSiloInventory adds delta to the named silo product's inventory (outlet 1).
// delta is in the product's native unit (MT for CEMENT, kg for Silo CEMENT CORE/COATING).
func (h *BusinessHandler) adjustSiloInventory(productName string, delta float64) {
	var prod models.Product
	if h.db.Where("name = ?", productName).First(&prod).Error != nil {
		return
	}
	var inv models.Inventory
	if h.db.Where("product_id = ? AND outlet_id = ?", prod.ID, 1).First(&inv).Error != nil {
		inv = models.Inventory{ProductID: prod.ID, OutletID: 1}
		h.db.Create(&inv)
	}
	h.db.Model(&inv).UpdateColumn("quantity_on_hand",
		gorm.Expr("quantity_on_hand + ?", delta))
}

func (h *BusinessHandler) logMovement(productName string, delta float64, unit, reason, refType string, refID uint) {
	h.db.Create(&models.InventoryMovement{
		ProductName: productName,
		Delta:       delta,
		Unit:        unit,
		Reason:      reason,
		RefType:     refType,
		RefID:       refID,
	})
}

func (h *BusinessHandler) ListInventoryMovements(w http.ResponseWriter, r *http.Request) {
	q := h.db.Order("created_at DESC, id DESC")
	if p := r.URL.Query().Get("product"); p != "" {
		q = q.Where("product_name = ?", p)
	}
	if from := r.URL.Query().Get("from"); from != "" {
		q = q.Where("DATE(created_at) >= ?", from)
	}
	if to := r.URL.Query().Get("to"); to != "" {
		q = q.Where("DATE(created_at) <= ?", to)
	}
	if rt := r.URL.Query().Get("refType"); rt != "" {
		q = q.Where("ref_type = ?", rt)
	}
	var rows []models.InventoryMovement
	if err := q.Limit(500).Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch movements")
		return
	}
	util.SendSuccess(w, "Inventory movements retrieved", rows)
}

// siloLabel returns "Silo CORE" for silos 1/2, "Silo COATING" for silo 3.
func siloLabel(siloNumber int) string {
	if siloNumber == 3 {
		return "Silo COATING"
	}
	return "Silo CORE"
}

// siloFillKg returns spinning kg and coating kg from a silo fill row (silo 1/2 → core, silo 3 → coating).
func siloFillKg(row models.SiloFill) (spinning float64, coating float64) {
	kg := row.QuantityMT.InexactFloat64() * 1000
	if row.SiloNumber == 3 {
		return 0, kg
	}
	return kg, 0
}

// ─── Diesel Maintenance ───────────────────────────────────────────────────────

func (h *BusinessHandler) ListDieselMaintenance(w http.ResponseWriter, r *http.Request) {
	var rows []models.DieselMaintenance
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch diesel maintenance")
		return
	}
	util.SendSuccess(w, "Diesel maintenance entries retrieved", rows)
}

func (h *BusinessHandler) CreateDieselMaintenance(w http.ResponseWriter, r *http.Request) {
	var row models.DieselMaintenance
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	qty := parseDieselLitres(row.Quantity)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if qty > 0 {
			if err := adjustDieselInventory(tx, -qty, "Diesel used", "DIESEL", uint(row.ID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to create diesel maintenance entry")
		return
	}
	util.SendSuccess(w, "Diesel maintenance entry created", row)
}

func (h *BusinessHandler) UpdateDieselMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.DieselMaintenance
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	oldQty := parseDieselLitres(old.Quantity)
	var row models.DieselMaintenance
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.CreatedAt = old.CreatedAt
	newQty := parseDieselLitres(row.Quantity)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if diff := newQty - oldQty; diff != 0 {
			if err := adjustDieselInventory(tx, -diff, "Diesel entry updated", "DIESEL", uint(row.ID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteDieselMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.DieselMaintenance
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	qty := parseDieselLitres(row.Quantity)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.DieselMaintenance{}, id).Error; err != nil {
			return err
		}
		if qty > 0 {
			if err := adjustDieselInventory(tx, qty, "Diesel entry deleted", "DIESEL", uint(row.ID)); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Store Room Material ──────────────────────────────────────────────────────

func (h *BusinessHandler) ListStoreRoomMaterials(w http.ResponseWriter, r *http.Request) {
	var rows []models.StoreRoomMaterial
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch store room materials")
		return
	}
	util.SendSuccess(w, "Store room materials retrieved", rows)
}

func parseStoreQty(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func adjustInventoryByProductID(tx *gorm.DB, productID uint, delta float64) {
	if productID == 0 {
		return
	}
	tx.Exec(
		"UPDATE inventory SET quantity_on_hand = quantity_on_hand + ?, last_stock_update = NOW() WHERE product_id = ?",
		delta, productID,
	)
}

func (h *BusinessHandler) CreateStoreRoomMaterial(w http.ResponseWriter, r *http.Request) {
	var row models.StoreRoomMaterial
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if row.ProductID != nil {
			return service.TrackStock(tx, 1, []int{int(*row.ProductID)}, "Store issue", "STORE_ISSUE", uint(row.ID), func() error {
				adjustInventoryByProductID(tx, *row.ProductID, -parseStoreQty(row.Quantity))
				return nil
			})
		}
		return nil
	})
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create store room material entry")
		return
	}
	util.SendSuccess(w, "Store room material entry created", row)
}

func (h *BusinessHandler) UpdateStoreRoomMaterial(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.StoreRoomMaterial
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	var row models.StoreRoomMaterial
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		// Restore old, deduct new
		ids := []int{}
		for _, pid := range []*uint{old.ProductID, row.ProductID} {
			if pid != nil {
				ids = append(ids, int(*pid))
			}
		}
		return service.TrackStock(tx, 1, ids, "Store issue updated", "STORE_ISSUE", uint(row.ID), func() error {
			if old.ProductID != nil {
				adjustInventoryByProductID(tx, *old.ProductID, parseStoreQty(old.Quantity))
			}
			if row.ProductID != nil {
				adjustInventoryByProductID(tx, *row.ProductID, -parseStoreQty(row.Quantity))
			}
			return nil
		})
	})
	if txErr != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteStoreRoomMaterial(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.StoreRoomMaterial
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	txErr := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.StoreRoomMaterial{}, id).Error; err != nil {
			return err
		}
		if row.ProductID != nil {
			return service.TrackStock(tx, 1, []int{int(*row.ProductID)}, "Store issue deleted", "STORE_ISSUE", uint(row.ID), func() error {
				adjustInventoryByProductID(tx, *row.ProductID, parseStoreQty(row.Quantity))
				return nil
			})
		}
		return nil
	})
	if txErr != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Extra Vehicles ───────────────────────────────────────────────────────────

func (h *BusinessHandler) ListExtraVehicles(w http.ResponseWriter, r *http.Request) {
	var rows []models.ExtraVehicle
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch extra vehicles")
		return
	}
	util.SendSuccess(w, "Extra vehicles retrieved", rows)
}

// extraVehicleDiesel returns the total diesel (litres) given to the enabled vehicles
// of an extra-vehicles entry. The vehicles column is a JSON object keyed by vehicle,
// each item carrying an optional "diesel" litres value (string or number).
// A negative value is reported as an error.
func extraVehicleDiesel(vehiclesJSON string) (float64, error) {
	if strings.TrimSpace(vehiclesJSON) == "" {
		return 0, nil
	}
	var items map[string]map[string]interface{}
	if err := json.Unmarshal([]byte(vehiclesJSON), &items); err != nil {
		return 0, nil
	}
	total := 0.0
	for _, it := range items {
		if en, _ := it["enabled"].(bool); !en {
			continue
		}
		var litres float64
		switch d := it["diesel"].(type) {
		case string:
			litres = parseDieselLitres(d)
		case float64:
			litres = d
		}
		if litres < 0 {
			return 0, &util.BusinessException{StatusCode: http.StatusBadRequest, Message: "Diesel litres cannot be negative"}
		}
		total += litres
	}
	return total, nil
}

func (h *BusinessHandler) CreateExtraVehicle(w http.ResponseWriter, r *http.Request) {
	var row models.ExtraVehicle
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	diesel, err := extraVehicleDiesel(row.Vehicles)
	if err != nil {
		txError(w, err, "Invalid diesel quantity")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if diesel > 0 {
			return adjustDieselInventory(tx, -diesel, "Extra vehicle diesel", "EXTRA_VEHICLE", uint(row.ID))
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to create extra vehicle entry")
		return
	}
	util.SendSuccess(w, "Extra vehicle entry created", row)
}

func (h *BusinessHandler) UpdateExtraVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.ExtraVehicle
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	oldDiesel, _ := extraVehicleDiesel(old.Vehicles)
	row := old
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.CreatedAt = old.CreatedAt
	newDiesel, err := extraVehicleDiesel(row.Vehicles)
	if err != nil {
		txError(w, err, "Invalid diesel quantity")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		if diff := newDiesel - oldDiesel; diff != 0 {
			return adjustDieselInventory(tx, -diff, "Extra vehicle entry updated", "EXTRA_VEHICLE", uint(row.ID))
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteExtraVehicle(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.ExtraVehicle
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	diesel, _ := extraVehicleDiesel(row.Vehicles)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.ExtraVehicle{}, id).Error; err != nil {
			return err
		}
		if diesel > 0 {
			return adjustDieselInventory(tx, diesel, "Extra vehicle entry deleted", "EXTRA_VEHICLE", uint(row.ID))
		}
		return nil
	}); err != nil {
		txError(w, err, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Testing Lab ──────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListTestingLabs(w http.ResponseWriter, r *http.Request) {
	var rows []models.TestingLab
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch testing lab entries")
		return
	}
	util.SendSuccess(w, "Testing lab entries retrieved", rows)
}

func (h *BusinessHandler) CreateTestingLab(w http.ResponseWriter, r *http.Request) {
	var row models.TestingLab
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create testing lab entry")
		return
	}
	util.SendSuccess(w, "Testing lab entry created", row)
}

func (h *BusinessHandler) UpdateTestingLab(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.TestingLab
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteTestingLab(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.TestingLab{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Conversion ───────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListConversions(w http.ResponseWriter, r *http.Request) {
	var rows []models.BizConversion
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch conversions")
		return
	}
	util.SendSuccess(w, "Conversions retrieved", rows)
}

func (h *BusinessHandler) CreateConversion(w http.ResponseWriter, r *http.Request) {
	var row models.BizConversion
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create conversion entry")
		return
	}
	util.SendSuccess(w, "Conversion entry created", row)
}

func (h *BusinessHandler) UpdateConversion(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.BizConversion
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteConversion(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.BizConversion{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Cutting ──────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListCuttings(w http.ResponseWriter, r *http.Request) {
	var rows []models.BizCutting
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch cuttings")
		return
	}
	util.SendSuccess(w, "Cuttings retrieved", rows)
}

// sheetWeightKg maps pipe diameter (mm) to kg per sheet for 1.6mm thick steel.
var sheetWeightKg = map[int]float64{
	350: 21.12, 400: 23.61, 450: 26.09, 500: 28.58, 600: 34.05,
	700: 39.02, 800: 44.49, 900: 50.45, 1000: 55.92, 1100: 61.39,
	1200: 66.86, 1300: 71.83, 1400: 77.30, 1500: 82.77, 1600: 88.24,
	1700: 93.71, 1800: 99.18, 1900: 104.64, 2000: 110.11, 2100: 115.58,
	2200: 121.05,
}

// sheetKg returns the kg for qty sheets of the named product (e.g. "1.6MM SHEET 1800").
// Falls back to qty if the diameter is unknown.
func sheetKg(productName string, qty float64) float64 {
	// extract trailing integer diameter, e.g. "1.6MM SHEET 1800" → 1800
	parts := strings.Fields(productName)
	if len(parts) > 0 {
		if dia, err := strconv.Atoi(parts[len(parts)-1]); err == nil {
			if w, ok := sheetWeightKg[dia]; ok {
				return qty * w
			}
		}
	}
	return qty
}

// adjustCuttingInventory decreases fromSheet and increases toSheet by the correct kg (outlet 1).
// delta is the sheet count (positive for create, negative to reverse).
func (h *BusinessHandler) adjustCuttingInventory(fromSheet, toSheet string, delta float64) {
	outletID := 1
	for _, pair := range []struct {
		name string
		sign float64
	}{{fromSheet, -1}, {toSheet, +1}} {
		kgDelta := sheetKg(pair.name, delta) * pair.sign
		var prod models.Product
		if h.db.Where("name = ?", pair.name).First(&prod).Error != nil {
			continue
		}
		var inv models.Inventory
		err := h.db.Where("product_id = ? AND outlet_id = ?", prod.ID, outletID).First(&inv).Error
		if err != nil {
			inv = models.Inventory{ProductID: prod.ID, OutletID: outletID}
			h.db.Create(&inv)
		}
		h.db.Model(&inv).UpdateColumn("quantity_on_hand",
			gorm.Expr("quantity_on_hand + ?", kgDelta))
	}
}

func (h *BusinessHandler) CreateCutting(w http.ResponseWriter, r *http.Request) {
	var row models.BizCutting
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if row.FromSheet == "" || row.ToSheet == "" {
		util.SendError(w, http.StatusBadRequest, "From sheet and To sheet are required")
		return
	}
	if row.Quantity <= 0 {
		util.SendError(w, http.StatusBadRequest, "Quantity must be greater than 0")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return trackNamedDeltasTx(tx, cuttingDeltas(row.FromSheet, row.ToSheet, float64(row.Quantity), +1), "Sheet cutting", "CUTTING", uint(row.ID))
	}); err != nil {
		txError(w, err, "Failed to create cutting entry")
		return
	}
	util.SendSuccess(w, "Cutting entry created", row)
}

func (h *BusinessHandler) UpdateCutting(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.BizCutting
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	var row models.BizCutting
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.CreatedAt = old.CreatedAt
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		// Reverse the old entry and apply the new one; only the net change has to be covered.
		return trackNamedDeltasTx(tx, mergeDeltas(
			cuttingDeltas(old.FromSheet, old.ToSheet, float64(old.Quantity), -1),
			cuttingDeltas(row.FromSheet, row.ToSheet, float64(row.Quantity), +1)), "Sheet cutting updated", "CUTTING", uint(row.ID))
	}); err != nil {
		txError(w, err, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteCutting(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.BizCutting
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.BizCutting{}, id).Error; err != nil {
			return err
		}
		// Reverse inventory: the cut sheets must still be in stock to be taken back out.
		return trackNamedDeltasTx(tx, cuttingDeltas(row.FromSheet, row.ToSheet, float64(row.Quantity), -1), "Sheet cutting deleted", "CUTTING", uint(row.ID))
	}); err != nil {
		txError(w, err, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── Discard ──────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListDiscards(w http.ResponseWriter, r *http.Request) {
	var rows []models.Discard
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch discards")
		return
	}
	util.SendSuccess(w, "Discards retrieved", rows)
}

func (h *BusinessHandler) CreateDiscard(w http.ResponseWriter, r *http.Request) {
	var row models.Discard
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create discard entry")
		return
	}
	util.SendSuccess(w, "Discard entry created", row)
}

func (h *BusinessHandler) UpdateDiscard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.Discard
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeleteDiscard(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.Discard{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// ─── PDI ──────────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListPDIs(w http.ResponseWriter, r *http.Request) {
	var rows []models.PDI
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch PDI entries")
		return
	}
	util.SendSuccess(w, "PDI entries retrieved", rows)
}

// canonicalPipeName makes sure a PDI / loading pipe name carries its length
// ("PCCP 1700mm 8.5kg" -> "PCCP 1700mm 8.5kg 5.25m"). Names that already end in
// a length, or that match no pipe config (e.g. third-party pipes), are unchanged.
func (h *BusinessHandler) canonicalPipeName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || strings.HasSuffix(name, " 5.25m") || strings.HasSuffix(name, " 6.46m") {
		return name
	}
	var count int64
	h.db.Table("pipe_configs").Where("name = ?", name+" 5.25m").Count(&count)
	if count > 0 {
		return name + " 5.25m"
	}
	return name
}

// pdiAvailable returns how many pipes of the named pipe can still be inspected:
// pipes that finished Final Testing (+ third-party purchased pipes) minus pipes
// already inspected. excludeID is the PDI entry being edited (0 when creating).
func (h *BusinessHandler) pdiAvailable(pipeName string, excludeID uint64) int {
	var available int
	h.db.Raw(`
		SELECT COALESCE((SELECT SUM(e.pipes_completed) FROM production_entries e
				JOIN pipe_configs pc ON pc.id = e.pipe_config_id
				WHERE pc.name = ? AND e.stage_type = 'FINAL_TESTING'), 0)
			+ COALESCE((SELECT SUM(quantity) FROM biz_third_party_pipe_purchases WHERE pipe_name = ?), 0)
			- COALESCE((SELECT SUM(quantity) FROM biz_pdis WHERE pipe_name = ? AND id <> ?), 0)`,
		pipeName, pipeName, pipeName, excludeID).Scan(&available)
	if available < 0 {
		available = 0
	}
	return available
}

func (h *BusinessHandler) CreatePDI(w http.ResponseWriter, r *http.Request) {
	var row models.PDI
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.PipeName = h.canonicalPipeName(row.PipeName)
	if avail := h.pdiAvailable(row.PipeName, 0); row.Quantity > avail {
		util.SendError(w, http.StatusBadRequest,
			fmt.Sprintf("Only %d pipes of %s are waiting for PDI (finished Final Testing minus already inspected)", avail, row.PipeName))
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create PDI entry")
		return
	}
	util.SendSuccess(w, "PDI entry created", row)
}

func (h *BusinessHandler) UpdatePDI(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.PDI
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.PipeName = h.canonicalPipeName(row.PipeName)
	if avail := h.pdiAvailable(row.PipeName, uint64(id)); row.Quantity > avail {
		util.SendError(w, http.StatusBadRequest,
			fmt.Sprintf("Only %d pipes of %s are waiting for PDI (finished Final Testing minus already inspected)", avail, row.PipeName))
		return
	}
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update entry")
		return
	}
	util.SendSuccess(w, "Entry updated", row)
}

func (h *BusinessHandler) DeletePDI(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.PDI{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete entry")
		return
	}
	util.SendSuccess(w, "Entry deleted", nil)
}

// GetPDIBalance returns per-pipe-name PDI balance: total PDI quantity minus total loaded quantity.
// This is what is available for loading.
func (h *BusinessHandler) GetPDIBalance(w http.ResponseWriter, r *http.Request) {
	type BalanceRow struct {
		PipeName  string `json:"pipeName"`
		PDITotal  int    `json:"pdiTotal"`
		Loaded    int    `json:"loaded"`
		Available int    `json:"available"`
	}
	rows := []BalanceRow{}
	err := h.db.Raw(`
		SELECT
			pipe_name,
			SUM(qty)     AS pdi_total,
			SUM(loaded)  AS loaded,
			GREATEST(0, SUM(qty) - SUM(loaded)) AS available
		FROM (
			SELECT pipe_name, COALESCE(SUM(quantity), 0) AS qty,
				COALESCE((SELECT SUM(lr.quantity) FROM biz_loading_records lr WHERE lr.pipe_name = p.pipe_name), 0) AS loaded
			FROM biz_pdis p GROUP BY pipe_name
			UNION ALL
			SELECT pipe_name, COALESCE(SUM(quantity), 0) AS qty,
				0 AS loaded
			FROM biz_third_party_pipe_purchases GROUP BY pipe_name
		) combined
		GROUP BY pipe_name
		HAVING available > 0
		ORDER BY pipe_name
	`).Scan(&rows).Error
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch PDI balance")
		return
	}
	util.SendSuccess(w, "PDI balance retrieved", rows)
}

// GetPurchasedPipePDIPending returns per-pipe-name quantity of third-party purchased pipes
// that have not yet been PDI'd (purchased qty minus PDI qty where third_party is set).
func (h *BusinessHandler) GetPurchasedPipePDIPending(w http.ResponseWriter, r *http.Request) {
	type Row struct {
		PipeName     string `json:"pipeName"`
		PurchasedQty int    `json:"purchasedQty"`
		PdiDoneQty   int    `json:"pdiDoneQty"`
		AvailableQty int    `json:"availableQty"`
	}
	rows := []Row{}
	err := h.db.Raw(`
		SELECT
			p.pipe_name,
			COALESCE(SUM(p.quantity), 0) AS purchased_qty,
			COALESCE((
				SELECT SUM(d.quantity) FROM biz_pdis d
				WHERE d.pipe_name = p.pipe_name AND d.third_party IS NOT NULL AND d.third_party != ''
			), 0) AS pdi_done_qty,
			GREATEST(0, COALESCE(SUM(p.quantity), 0) - COALESCE((
				SELECT SUM(d.quantity) FROM biz_pdis d
				WHERE d.pipe_name = p.pipe_name AND d.third_party IS NOT NULL AND d.third_party != ''
			), 0)) AS available_qty
		FROM biz_third_party_pipe_purchases p
		GROUP BY p.pipe_name
		HAVING available_qty > 0
		ORDER BY p.pipe_name
	`).Scan(&rows).Error
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch purchased pipe PDI pending")
		return
	}
	util.SendSuccess(w, "Purchased pipe PDI pending retrieved", rows)
}

// ─── Loading Records ──────────────────────────────────────────────────────────

func (h *BusinessHandler) ListLoadingRecords(w http.ResponseWriter, r *http.Request) {
	var rows []models.LoadingRecord
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if pipeName := r.URL.Query().Get("pipeName"); pipeName != "" {
		q = q.Where("pipe_name = ?", pipeName)
	}
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch loading records")
		return
	}
	util.SendSuccess(w, "Loading records retrieved", rows)
}

func (h *BusinessHandler) GetLoadingRecord(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.LoadingRecord
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Loading record not found")
		return
	}
	util.SendSuccess(w, "OK", row)
}

// adjustPipeInventory adds delta (negative = deduct) to the finished-pipe inventory
// of the named pipe (outlet 1). Loading is gated by the PDI balance, so this never
// refuses; it only keeps the Inventory page in step. Unknown pipes are skipped.
func adjustPipeInventory(tx *gorm.DB, pipeName string, delta int, reason string, refID uint) error {
	if delta == 0 || pipeName == "" {
		return nil
	}
	var prod models.Product
	if err := tx.Select("id").Where("name = ? AND item_type = ?", pipeName, "FINISHED_PIPE").First(&prod).Error; err != nil {
		return nil
	}
	return service.TrackStock(tx, 1, []int{int(prod.ID)}, reason, "LOADING", refID, func() error {
		return tx.Exec(
			"UPDATE inventory SET quantity_on_hand = quantity_on_hand + ?, last_stock_update = NOW() WHERE product_id = ? AND outlet_id = 1",
			delta, prod.ID,
		).Error
	})
}

func (h *BusinessHandler) CreateLoadingRecord(w http.ResponseWriter, r *http.Request) {
	var row models.LoadingRecord
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	row.PipeName = h.canonicalPipeName(row.PipeName)

	// Check PDI balance: PDI-cleared pipes + third-party purchased pipes, minus already loaded
	var pdiBalance int
	h.db.Raw(`
		SELECT GREATEST(0,
			COALESCE((SELECT SUM(quantity) FROM biz_pdis WHERE pipe_name = ?), 0) +
			COALESCE((SELECT SUM(quantity) FROM biz_third_party_pipe_purchases WHERE pipe_name = ?), 0) -
			COALESCE((SELECT SUM(quantity) FROM biz_loading_records WHERE pipe_name = ?), 0)
		)`, row.PipeName, row.PipeName, row.PipeName).Scan(&pdiBalance)
	if row.Quantity > pdiBalance {
		util.SendError(w, http.StatusBadRequest,
			fmt.Sprintf("Only %d pipes of %s are available for loading", pdiBalance, row.PipeName))
		return
	}

	if row.DeliveryChallanNo == "" {
		dcNo, err := util.GenerateDCNumber(h.db)
		if err == nil {
			row.DeliveryChallanNo = dcNo
		}
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return adjustPipeInventory(tx, row.PipeName, -row.Quantity, "Pipes loaded", row.ID)
	}); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create loading record")
		return
	}
	util.SendSuccess(w, "Loading record created", row)
}

func (h *BusinessHandler) PeekNextDCNumber(w http.ResponseWriter, r *http.Request) {
	next, err := util.PeekNextDCNumber(h.db)
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to generate DC number")
		return
	}
	util.SendSuccess(w, "Next DC number", map[string]string{"nextNumber": next})
}

func (h *BusinessHandler) UpdateLoadingRecord(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.LoadingRecord
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	oldName, oldQty := row.PipeName, row.Quantity
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	row.PipeName = h.canonicalPipeName(row.PipeName)
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		// give the old loading back, then take the new one
		if err := adjustPipeInventory(tx, oldName, oldQty, "Loading updated (reversed)", id); err != nil {
			return err
		}
		return adjustPipeInventory(tx, row.PipeName, -row.Quantity, "Loading updated", id)
	}); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update loading record")
		return
	}
	util.SendSuccess(w, "Loading record updated", row)
}

func (h *BusinessHandler) DeleteLoadingRecord(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var old models.LoadingRecord
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Loading record not found")
		return
	}
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.LoadingRecord{}, id).Error; err != nil {
			return err
		}
		return adjustPipeInventory(tx, old.PipeName, old.Quantity, "Loading deleted", id)
	}); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete loading record")
		return
	}
	util.SendSuccess(w, "Loading record deleted", nil)
}

func (h *BusinessHandler) ConvertToInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}

	var rec models.LoadingRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Loading record not found")
		return
	}
	if rec.InvoiceID != nil {
		util.SendError(w, http.StatusConflict, "Already converted to invoice")
		return
	}

	var req struct {
		OutletID  int     `json:"outletId"`
		UnitPrice float64 `json:"unitPrice"`
		TaxRate   float64 `json:"taxRate"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Look up customer by name to get customer_id (optional)
	var customerID *int
	if rec.CustomerName != "" {
		var cust models.Customer
		if err := h.db.Where("name = ? AND outlet_id = ?", rec.CustomerName, req.OutletID).First(&cust).Error; err == nil {
			cid := int(cust.ID)
			customerID = &cid
		}
	}

	// Generate invoice number
	invoiceNum, err := util.GenerateInvoiceNumber(h.db)
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to generate invoice number")
		return
	}

	issueDate, _ := time.Parse("2006-01-02", string(rec.Date))
	if issueDate.IsZero() {
		issueDate = time.Now()
	}

	hundred := decimal.NewFromInt(100)
	qtyDec := decimal.NewFromInt(int64(rec.Quantity))
	priceDec := decimal.NewFromFloat(req.UnitPrice)
	taxDec := decimal.NewFromFloat(req.TaxRate)

	lineTotal := qtyDec.Mul(priceDec)
	taxAmt := lineTotal.Mul(taxDec).Div(hundred)
	total := lineTotal.Add(taxAmt)

	invoice := models.Invoice{
		InvoiceNumber: invoiceNum,
		CustomerID:    customerID,
		OutletID:      req.OutletID,
		IssueDate:     issueDate,
		Status:        models.InvoiceStatusDraft,
		Subtotal:      lineTotal,
		TaxAmount:     taxAmt,
		TotalAmount:   total,
	}
	if rec.CustomerPONo != "" {
		invoice.PONumber = &rec.CustomerPONo
	}

	if err := h.db.Create(&invoice).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create invoice")
		return
	}

	item := models.InvoiceItem{
		InvoiceID:   invoice.ID,
		ProductName: rec.PipeName,
		Quantity:    qtyDec,
		UnitPrice:   priceDec,
		TaxRate:     taxDec,
		LineTotal:   lineTotal,
	}
	if err := h.db.Create(&item).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create invoice item")
		return
	}

	// Link invoice back to loading record
	invID := invoice.ID
	if err := h.db.Model(&rec).Updates(map[string]interface{}{
		"invoice_id":     invID,
		"invoice_number": invoiceNum,
	}).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to link invoice")
		return
	}
	rec.InvoiceID = &invID
	rec.InvoiceNumber = invoiceNum

	util.SendSuccess(w, "Invoice created", rec)
}

func (h *BusinessHandler) LinkInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}

	var rec models.LoadingRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Loading record not found")
		return
	}

	var req struct {
		InvoiceID     int    `json:"invoiceId"`
		InvoiceNumber string `json:"invoiceNumber"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if err := h.db.Model(&rec).Updates(map[string]interface{}{
		"invoice_id":     req.InvoiceID,
		"invoice_number": req.InvoiceNumber,
	}).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to link invoice")
		return
	}
	rec.InvoiceID = &req.InvoiceID
	rec.InvoiceNumber = req.InvoiceNumber

	util.SendSuccess(w, "Invoice linked", rec)
}

// ─── Labour ───────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListLabour(w http.ResponseWriter, r *http.Request) {
	var rows []models.Labour
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch labour entries")
		return
	}
	util.SendSuccess(w, "Labour entries retrieved", rows)
}

func (h *BusinessHandler) CreateLabour(w http.ResponseWriter, r *http.Request) {
	var row models.Labour
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create labour entry")
		return
	}
	util.SendSuccess(w, "Labour entry created", row)
}

func (h *BusinessHandler) UpdateLabour(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.Labour
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Labour entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update labour entry")
		return
	}
	util.SendSuccess(w, "Labour entry updated", row)
}

func (h *BusinessHandler) DeleteLabour(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.Labour{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete labour entry")
		return
	}
	util.SendSuccess(w, "Labour entry deleted", nil)
}

// ─── Business Rate Config ─────────────────────────────────────────────────────

// GetBusinessRateConfig returns the single config row (ID=1), creating defaults if absent.
func (h *BusinessHandler) GetBusinessRateConfig(w http.ResponseWriter, r *http.Request) {
	var cfg models.BusinessRateConfig
	res := h.db.First(&cfg, 1)
	if res.Error != nil {
		// No row yet — return empty defaults
		cfg = models.BusinessRateConfig{ID: 1}
	}
	util.SendSuccess(w, "Business rate config fetched", cfg)
}

// UpdateBusinessRateConfig upserts the single config row (ID always = 1).
func (h *BusinessHandler) UpdateBusinessRateConfig(w http.ResponseWriter, r *http.Request) {
	var input models.BusinessRateConfig
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Check whether the singleton row already exists
	var existing models.BusinessRateConfig
	result := h.db.First(&existing, 1)
	if result.Error != nil {
		// Row doesn't exist yet — create it
		input.ID = 1
		if err := h.db.Create(&input).Error; err != nil {
			util.SendError(w, http.StatusInternalServerError, "Failed to save rate config")
			return
		}
		util.SendSuccess(w, "Business rate config saved", input)
		return
	}

	// Row exists — update only the rate fields
	existing.SmallBedRate = input.SmallBedRate
	existing.LargeBedRate = input.LargeBedRate
	existing.LabourRatePerDay = input.LabourRatePerDay
	existing.OTRatePerHour = input.OTRatePerHour
	existing.FabricationRateKg = input.FabricationRateKg
	if err := h.db.Save(&existing).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to save rate config")
		return
	}
	util.SendSuccess(w, "Business rate config saved", existing)
}

// ─── Coating Contractor Rates ─────────────────────────────────────────────────

// GetCoatingRates returns all per-diameter coating contractor rates.
func (h *BusinessHandler) GetCoatingRates(w http.ResponseWriter, r *http.Request) {
	var rates []models.CoatingContractorRate
	h.db.Order("diameter_mm ASC").Find(&rates)
	util.SendSuccess(w, "Coating rates fetched", rates)
}

// UpsertCoatingRates bulk-upserts coating rates. Body: [{diameterMm, ratePerPipe}].
func (h *BusinessHandler) UpsertCoatingRates(w http.ResponseWriter, r *http.Request) {
	var input []models.CoatingContractorRate
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	for i := range input {
		var existing models.CoatingContractorRate
		res := h.db.Where("diameter_mm = ?", input[i].DiameterMm).First(&existing)
		if res.Error != nil {
			if err := h.db.Create(&input[i]).Error; err != nil {
				util.SendError(w, http.StatusInternalServerError, "Failed to save coating rate")
				return
			}
		} else {
			existing.RatePerPipe = input[i].RatePerPipe
			if err := h.db.Save(&existing).Error; err != nil {
				util.SendError(w, http.StatusInternalServerError, "Failed to save coating rate")
				return
			}
		}
	}
	var rates []models.CoatingContractorRate
	h.db.Order("diameter_mm ASC").Find(&rates)
	util.SendSuccess(w, "Coating rates saved", rates)
}

// ─── Spinning Bed Rates ───────────────────────────────────────────────────────

// GetSpinningRates returns all spinning bed rates ordered by bed_size, diameter_mm.
func (h *BusinessHandler) GetSpinningRates(w http.ResponseWriter, r *http.Request) {
	var rates []models.SpinningBedRate
	h.db.Order("bed_size ASC, diameter_mm ASC").Find(&rates)
	util.SendSuccess(w, "Spinning rates fetched", rates)
}

// UpsertSpinningRates bulk-upserts spinning rates. Body: [{bedSize, diameterMm, ratePerPipe}].
func (h *BusinessHandler) UpsertSpinningRates(w http.ResponseWriter, r *http.Request) {
	var input []models.SpinningBedRate
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	for i := range input {
		var existing models.SpinningBedRate
		res := h.db.Where("bed_size = ? AND diameter_mm = ?", input[i].BedSize, input[i].DiameterMm).First(&existing)
		if res.Error != nil {
			if err := h.db.Create(&input[i]).Error; err != nil {
				util.SendError(w, http.StatusInternalServerError, "Failed to save spinning rate")
				return
			}
		} else {
			existing.RatePerPipe = input[i].RatePerPipe
			if err := h.db.Save(&existing).Error; err != nil {
				util.SendError(w, http.StatusInternalServerError, "Failed to save spinning rate")
				return
			}
		}
	}
	var rates []models.SpinningBedRate
	h.db.Order("bed_size ASC, diameter_mm ASC").Find(&rates)
	util.SendSuccess(w, "Spinning rates saved", rates)
}

// ─── Process Contractor Assignments ──────────────────────────────────────────

// GetProcessContractors returns all process→contractor assignments with supplier info.
func (h *BusinessHandler) GetProcessContractors(w http.ResponseWriter, r *http.Request) {
	var assignments []models.ProcessContractorAssignment
	if err := h.db.Preload("Supplier").Find(&assignments).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch process contractors")
		return
	}
	util.SendSuccess(w, "Process contractors retrieved", assignments)
}

// UpsertProcessContractor saves a process→contractor mapping (one per processType).
// Body: { processType: string, supplierId: int }
func (h *BusinessHandler) UpsertProcessContractor(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ProcessType string `json:"processType"`
		SupplierID  int    `json:"supplierId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if body.ProcessType == "" || body.SupplierID == 0 {
		util.SendError(w, http.StatusBadRequest, "processType and supplierId are required")
		return
	}

	var a models.ProcessContractorAssignment
	err := h.db.Where("process_type = ?", body.ProcessType).First(&a).Error
	if err != nil {
		a = models.ProcessContractorAssignment{ProcessType: body.ProcessType, SupplierID: body.SupplierID}
		if err := h.db.Create(&a).Error; err != nil {
			util.SendError(w, http.StatusInternalServerError, "Failed to create assignment")
			return
		}
	} else {
		if err := h.db.Model(&a).Update("supplier_id", body.SupplierID).Error; err != nil {
			util.SendError(w, http.StatusInternalServerError, "Failed to update assignment")
			return
		}
	}

	h.db.Preload("Supplier").First(&a, a.ID)
	util.SendSuccess(w, "Process contractor saved", a)
}

// DeleteProcessContractor removes a specific process→contractor assignment by ID.
func (h *BusinessHandler) DeleteProcessContractor(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	if err := h.db.Delete(&models.ProcessContractorAssignment{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete assignment")
		return
	}
	util.SendSuccess(w, "Process contractor removed", nil)
}

// ─── Challan Photo ────────────────────────────────────────────────────────────

// UploadChallanPhoto POST /api/business/loading-records/{id}/challan-photo
func (h *BusinessHandler) UploadChallanPhoto(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}

	var rec models.LoadingRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Loading record not found")
		return
	}

	if err := r.ParseMultipartForm(h.maxFileSize); err != nil {
		util.SendError(w, http.StatusBadRequest, "Failed to parse form data")
		return
	}

	file, header, err := r.FormFile("photo")
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "No file uploaded (field name: photo)")
		return
	}
	defer file.Close()

	// Delete old photo file if it exists
	if rec.ChallanPhotoURL != nil && *rec.ChallanPhotoURL != "" {
		oldFile := filepath.Join(h.uploadsDir, strings.TrimPrefix(*rec.ChallanPhotoURL, "/uploads/"))
		os.Remove(oldFile) // best-effort
	}

	// Persist new file
	if err := os.MkdirAll(h.uploadsDir, os.ModePerm); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create upload directory")
		return
	}
	filename := fmt.Sprintf("challan_%d_%s", id, header.Filename)
	destPath := filepath.Join(h.uploadsDir, filename)

	out, err := os.Create(destPath)
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to save file")
		return
	}
	defer out.Close()
	if _, err := io.Copy(out, file); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to write file")
		return
	}

	photoURL := "/uploads/" + filename
	if err := h.db.Model(&rec).Update("challan_photo_url", photoURL).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update record")
		return
	}
	rec.ChallanPhotoURL = &photoURL
	util.SendSuccess(w, "Challan photo uploaded", rec)
}

// DeleteChallanPhoto DELETE /api/business/loading-records/{id}/challan-photo
func (h *BusinessHandler) DeleteChallanPhoto(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}

	var rec models.LoadingRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Loading record not found")
		return
	}

	if rec.ChallanPhotoURL != nil && *rec.ChallanPhotoURL != "" {
		oldFile := filepath.Join(h.uploadsDir, strings.TrimPrefix(*rec.ChallanPhotoURL, "/uploads/"))
		os.Remove(oldFile)
	}

	if err := h.db.Model(&rec).Update("challan_photo_url", nil).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to clear photo")
		return
	}
	rec.ChallanPhotoURL = nil
	util.SendSuccess(w, "Challan photo removed", rec)
}

// ─── Third-Party Pipe Purchases ───────────────────────────────────────────────

func (h *BusinessHandler) ListPipePurchases(w http.ResponseWriter, r *http.Request) {
	outletID, err := strconv.Atoi(r.URL.Query().Get("outletId"))
	if err != nil || outletID == 0 {
		util.SendError(w, http.StatusBadRequest, "outletId is required")
		return
	}
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	records, err := h.pipePurchaseSvc.List(outletID, from, to)
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch pipe purchases")
		return
	}
	util.SendSuccess(w, "Pipe purchases fetched", records)
}

func (h *BusinessHandler) CreatePipePurchase(w http.ResponseWriter, r *http.Request) {
	var req models.ThirdPartyPipePurchase
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if req.OutletID == 0 {
		util.SendError(w, http.StatusBadRequest, "outletId is required")
		return
	}
	if req.PipeName == "" {
		util.SendError(w, http.StatusBadRequest, "pipeName is required")
		return
	}
	if req.Quantity <= 0 {
		util.SendError(w, http.StatusBadRequest, "quantity must be greater than zero")
		return
	}
	record, err := h.pipePurchaseSvc.Create(req)
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create pipe purchase")
		return
	}
	util.SendSuccess(w, "Pipe purchase recorded and inventory updated", record)
}

func (h *BusinessHandler) UpdatePipePurchase(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var req models.ThirdPartyPipePurchase
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	record, err := h.pipePurchaseSvc.Update(id, req)
	if err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update pipe purchase")
		return
	}
	util.SendSuccess(w, "Pipe purchase updated", record)
}

func (h *BusinessHandler) DeletePipePurchase(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.pipePurchaseSvc.Delete(id); err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete pipe purchase")
		return
	}
	util.SendSuccess(w, "Pipe purchase deleted and inventory reversed", nil)
}

// ─── Extra Fab ────────────────────────────────────────────────────────────────

func (h *BusinessHandler) ListExtraFab(w http.ResponseWriter, r *http.Request) {
	var rows []models.BizExtraFab
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch extra fab entries")
		return
	}
	util.SendSuccess(w, "Extra fab entries retrieved", rows)
}

func (h *BusinessHandler) CreateExtraFab(w http.ResponseWriter, r *http.Request) {
	var row models.BizExtraFab
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.db.Create(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to create extra fab entry")
		return
	}
	util.SendSuccess(w, "Extra fab entry created", row)
}

func (h *BusinessHandler) UpdateExtraFab(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	var row models.BizExtraFab
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	row.ID = id
	if err := h.db.Save(&row).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to update extra fab entry")
		return
	}
	util.SendSuccess(w, "Extra fab entry updated", row)
}

func (h *BusinessHandler) DeleteExtraFab(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid id")
		return
	}
	if err := h.db.Delete(&models.BizExtraFab{}, id).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to delete extra fab entry")
		return
	}
	util.SendSuccess(w, "Extra fab entry deleted", nil)
}

// ─── Construction ─────────────────────────────────────────────────────────────

func (h *BusinessHandler) adjustInventoryByName(tx *gorm.DB, productName string, deltaKg float64) {
	var prod models.Product
	if tx.Where("name = ?", productName).First(&prod).Error != nil {
		return
	}
	// Convert kg to the product's base unit (e.g. brass) when purchase unit differs from sale unit
	delta := deltaKg
	if prod.SaleUOM != nil && prod.UnitOfMeasure != *prod.SaleUOM && prod.SaleFactor.IsPositive() {
		f, _ := prod.SaleFactor.Float64()
		delta = deltaKg / f
	}
	var inv models.Inventory
	if tx.Where("product_id = ? AND outlet_id = ?", prod.ID, 1).First(&inv).Error != nil {
		inv = models.Inventory{ProductID: prod.ID, OutletID: 1}
		tx.Create(&inv)
	}
	tx.Model(&inv).UpdateColumn("quantity_on_hand", gorm.Expr("quantity_on_hand + ?", delta))
}

func constructionSiloProduct(siloType string) string {
	if siloType == "COATING" {
		return "Silo CEMENT (COATING)"
	}
	return "Silo CEMENT (CORE)"
}

func (h *BusinessHandler) ListConstructions(w http.ResponseWriter, r *http.Request) {
	var rows []models.Construction
	q := applyDateRange(h.db.Order("date DESC, id DESC"), r)
	if err := q.Find(&rows).Error; err != nil {
		util.SendError(w, http.StatusInternalServerError, "Failed to fetch construction entries")
		return
	}
	util.SendSuccess(w, "Construction entries retrieved", rows)
}

func (h *BusinessHandler) CreateConstruction(w http.ResponseWriter, r *http.Request) {
	var row models.Construction
	if err := json.NewDecoder(r.Body).Decode(&row); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	err := h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return trackNamedDeltasTx(tx, constructionDeltas(row, -1), "Construction mix", "CONSTRUCTION", row.ID)
	})
	if err != nil {
		txError(w, err, "Failed to create construction entry")
		return
	}
	util.SendSuccess(w, "Construction entry created", row)
}

func (h *BusinessHandler) UpdateConstruction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	var old models.Construction
	if err := h.db.First(&old, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	var upd models.Construction
	if err := json.NewDecoder(r.Body).Decode(&upd); err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		upd.ID = id
		upd.CreatedAt = old.CreatedAt
		if err := tx.Save(&upd).Error; err != nil {
			return err
		}
		// Net effect of giving the old amounts back and taking the new ones.
		return trackNamedDeltasTx(tx, mergeDeltas(constructionDeltas(old, +1), constructionDeltas(upd, -1)), "Construction mix updated", "CONSTRUCTION", upd.ID)
	})
	if err != nil {
		txError(w, err, "Failed to update construction entry")
		return
	}
	util.SendSuccess(w, "Construction entry updated", upd)
}

func (h *BusinessHandler) DeleteConstruction(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		util.SendError(w, http.StatusBadRequest, "Invalid ID")
		return
	}
	var row models.Construction
	if err := h.db.First(&row, id).Error; err != nil {
		util.SendError(w, http.StatusNotFound, "Entry not found")
		return
	}
	err = h.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.Construction{}, id).Error; err != nil {
			return err
		}
		return trackNamedDeltasTx(tx, constructionDeltas(row, +1), "Construction mix deleted", "CONSTRUCTION", row.ID)
	})
	if err != nil {
		txError(w, err, "Failed to delete construction entry")
		return
	}
	util.SendSuccess(w, "Construction entry deleted", nil)
}
