package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/util"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// virtualMaterial maps a formula product name to its physical source product name
// and the factor to convert formula units → inventory units (e.g. kg ÷ 50 = bags).
var virtualMaterial = map[string]struct {
	sourceName string
	factor     decimal.Decimal
}{
	"EXTRA CEMENT": {"Cement Bags", decimal.NewFromFloat(50)}, // formula kg ÷ 50 = bags deducted
}

// resolveVirtualMaterial returns the physical productID and adjusted qty for a formula material.
// If the material is virtual (e.g. EXTRA CEMENT), it redirects to the source product.
// Returns original productID and qty unchanged if not virtual.
func resolveVirtualMaterial(tx *gorm.DB, productID int, qty decimal.Decimal) (int, decimal.Decimal) {
	var prod models.Product
	if tx.First(&prod, productID).Error != nil {
		return productID, qty
	}
	v, ok := virtualMaterial[prod.Name]
	if !ok {
		return productID, qty
	}
	var src models.Product
	if tx.Where("name = ?", v.sourceName).First(&src).Error != nil {
		return productID, qty
	}
	// qty is in formula units (kg); convert to source units (bags = qty / factor)
	return src.ID, qty.Div(v.factor)
}

type ProductionEntryService struct {
	db              *gorm.DB
	costSheetService *CostSheetService
}

func NewProductionEntryService(db *gorm.DB, cs *CostSheetService) *ProductionEntryService {
	return &ProductionEntryService{db: db, costSheetService: cs}
}

// ── DTOs ─────────────────────────────────────────────────────────────────────

type MaterialConsumptionInput struct {
	PipeConfigMaterialID *int            `json:"pipeConfigMaterialId"`
	MaterialProductID    int             `json:"materialProductId"`
	ConsumedQty          decimal.Decimal `json:"consumedQty"`
	UOM                  string          `json:"uom"`
}

type CreateProductionEntryRequest struct {
	ProductionOrderID int                        `json:"productionOrderId"`
	StageType         string                     `json:"stageType"`
	PipeConfigID      *int                       `json:"pipeConfigId"` // required at SPINNING if order has no pipe config yet
	PipesProcessed    int                        `json:"pipesProcessed"`
	PipesCompleted    int                        `json:"pipesCompleted"`
	PipesRejected     *int                       `json:"pipesRejected"`
	EntryDate         *time.Time                 `json:"entryDate"`
	Notes             *string                    `json:"notes"`
	BedType           *string                    `json:"bedType"`
	MachineID         *int                       `json:"machineId"`
	ShiftName         *string                    `json:"shiftName"`
	OperatorUserID    *int                       `json:"operatorUserId"`
	// Optional override of auto-calculated consumptions (for SPINNING/WINDING/COATING)
	Consumptions []MaterialConsumptionInput `json:"consumptions"`
}

type PriorStageInfo struct {
	StageType      models.ProdStageType `json:"stageType"`
	PipesCompleted int                  `json:"pipesCompleted"`
	LastEntryDate  *time.Time           `json:"lastEntryDate"`
}

// ── Query methods ─────────────────────────────────────────────────────────────

func (s *ProductionEntryService) GetByOrder(productionOrderID int) ([]models.ProductionEntry, error) {
	var entries []models.ProductionEntry
	err := s.db.
		Where("production_order_id = ?", productionOrderID).
		Preload("PipeConfig").
		Preload("Machine").
		Preload("Consumptions").
		Preload("Consumptions.MaterialProduct").
		Order("entry_date ASC, created_at ASC").
		Find(&entries).Error
	return entries, err
}

func (s *ProductionEntryService) GetByID(id int) (*models.ProductionEntry, error) {
	var entry models.ProductionEntry
	err := s.db.
		Preload("ProductionOrder").
		Preload("PipeConfig").
		Preload("Machine").
		Preload("Consumptions").
		Preload("Consumptions.MaterialProduct").
		First(&entry, id).Error
	if err == gorm.ErrRecordNotFound {
		return nil, &util.ResourceNotFoundException{Message: fmt.Sprintf("Entry %d not found", id)}
	}
	return &entry, err
}

func (s *ProductionEntryService) GetAll(outletID *int, stageType *models.ProdStageType, pipeConfigID *int, from, to *time.Time, page, size int) ([]models.ProductionEntry, int64, error) {
	q := s.db.Model(&models.ProductionEntry{})
	if stageType != nil {
		q = q.Where("stage_type = ?", *stageType)
	}
	if pipeConfigID != nil {
		q = q.Where("pipe_config_id = ?", *pipeConfigID)
	}
	// entry_date is a DATE column: compare with plain YYYY-MM-DD text. Passing a
	// time.Time gets shifted to the DB connection zone (IST, +05:30), which
	// excluded every entry on the "from" day.
	if from != nil {
		q = q.Where("entry_date >= ?", from.Format("2006-01-02"))
	}
	if to != nil {
		q = q.Where("entry_date <= ?", to.Format("2006-01-02"))
	}
	if outletID != nil {
		// Join through production_orders
		q = q.Joins("JOIN production_orders ON production_orders.id = production_entries.production_order_id").
			Where("production_orders.outlet_id = ?", *outletID)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var entries []models.ProductionEntry
	err := q.
		Preload("PipeConfig").
		Preload("ProductionOrder").
		Order("entry_date DESC, created_at DESC").
		Offset(page * size).Limit(size).
		Find(&entries).Error
	return entries, total, err
}

// GetPriorStageCompleted returns the total PipesCompleted from the most recent
// entry of the stage immediately preceding the given stage for a production order.
// For the first stage (FABRICATION) it returns the order's PlannedQty.
func (s *ProductionEntryService) GetPriorStageCompleted(productionOrderID int, stage models.ProdStageType) (*PriorStageInfo, error) {
	idx := models.StageIndex(stage)
	if idx < 0 {
		return nil, &util.BusinessException{StatusCode: 400, Message: fmt.Sprintf("unknown stage: %s", stage)}
	}
	if idx == 0 {
		// First stage — no prior stage exists
		return nil, nil
	}

	priorStage := models.StageSequence[idx-1]

	// Some stages have non-linear prior-stage sources in the actual factory flow:
	//   WINDING_2  ← CURING_1 (not WINDING)
	//   CURING_2   ← COATING or COATING_2
	priorStages := []models.ProdStageType{priorStage}
	switch stage {
	case models.StageWinding2:
		priorStages = []models.ProdStageType{models.StageCuring1}
	case models.StageCuring2:
		priorStages = []models.ProdStageType{models.StageCoating, models.StageCoating2}
	}

	// Sum all PipesCompleted for the prior stage(s) — include opening-balance entries
	// (production_order_id IS NULL) that share the same pipe_config as this order.
	var result struct {
		Total    int
		LastDate *time.Time
	}
	s.db.Model(&models.ProductionEntry{}).
		Where(`stage_type IN ? AND (
			production_order_id = ? OR
			(production_order_id IS NULL AND pipe_config_id = (
				SELECT pipe_config_id FROM production_orders WHERE id = ? LIMIT 1
			))
		)`, priorStages, productionOrderID, productionOrderID).
		Select("COALESCE(SUM(pipes_completed), 0) as total, MAX(entry_date) as last_date").
		Scan(&result)

	return &PriorStageInfo{
		StageType:      priorStage,
		PipesCompleted: result.Total,
		LastEntryDate:  result.LastDate,
	}, nil
}

// GetPriorStageInfoForEntryScreen is what the entry screens (mobile) read to show
// "Left" for an order. Those screens compute Left = pipesCompleted - (pipes this
// order already took at this stage). To make Left equal the pipes that are really
// waiting in the prior stage (for this pipe type, from any source), pipesCompleted
// is returned as: real available + pipes this order already took at this stage.
func (s *ProductionEntryService) GetPriorStageInfoForEntryScreen(productionOrderID int, stage models.ProdStageType) (*PriorStageInfo, error) {
	info, err := s.GetPriorStageCompleted(productionOrderID, stage)
	if err != nil || info == nil {
		return info, err
	}
	var order models.ProductionOrder
	if err := s.db.Select("id", "pipe_config_id").First(&order, productionOrderID).Error; err != nil || order.PipeConfigID == nil {
		return info, nil // pipe type not assigned yet: keep per-order figure
	}
	available, _, err := s.GetStageWipForConfig(*order.PipeConfigID, stage)
	if err != nil {
		return nil, err
	}
	var takenByOrder int
	s.db.Model(&models.ProductionEntry{}).
		Where("stage_type = ? AND production_order_id = ?", string(stage), productionOrderID).
		Select("COALESCE(SUM(pipes_processed), 0)").
		Scan(&takenByOrder)
	info.PipesCompleted = available + takenByOrder
	return info, nil
}

// GetStageWipForConfig returns how many pipes of the given config are currently
// available at the prior stage (i.e. can be moved into `stage` right now).
// Formula: SUM(pipes_completed at prior stage) − SUM(pipes_processed at this stage)
func (s *ProductionEntryService) GetStageWipForConfig(pipeConfigID int, stage models.ProdStageType) (int, models.ProdStageType, error) {
	idx := models.StageIndex(stage)
	if idx <= 0 {
		return 0, "", nil
	}

	priorStage := models.StageSequence[idx-1]
	priorStages := []models.ProdStageType{priorStage}
	switch stage {
	case models.StageWinding2:
		priorStages = []models.ProdStageType{models.StageCuring1}
		priorStage = models.StageCuring1
	case models.StageCuring2:
		priorStages = []models.ProdStageType{models.StageCoating, models.StageCoating2}
		priorStage = models.StageCoating
	}

	var priorCompleted int
	s.db.Model(&models.ProductionEntry{}).
		Where("stage_type IN ? AND pipe_config_id = ?", priorStages, pipeConfigID).
		Select("COALESCE(SUM(pipes_completed), 0)").
		Scan(&priorCompleted)

	var currentProcessed int
	s.db.Model(&models.ProductionEntry{}).
		Where("stage_type = ? AND pipe_config_id = ?", string(stage), pipeConfigID).
		Select("COALESCE(SUM(pipes_processed), 0)").
		Scan(&currentProcessed)

	available := priorCompleted - currentProcessed
	if available < 0 {
		available = 0
	}
	return available, priorStage, nil
}

// GetStageWipBulk returns WIP available for ALL pipe configs at the given stage in one query.
func (s *ProductionEntryService) GetStageWipBulk(stage models.ProdStageType) ([]map[string]interface{}, error) {
	idx := models.StageIndex(stage)

	// First stage — nothing feeds into it, so everything has unlimited available
	if idx <= 0 {
		return []map[string]interface{}{}, nil
	}

	priorStage := models.StageSequence[idx-1]
	priorStages := []string{string(priorStage)}
	priorStageLabel := string(priorStage)

	switch stage {
	case models.StageWinding2:
		priorStages = []string{string(models.StageCuring1)}
		priorStageLabel = string(models.StageCuring1)
	case models.StageCuring2:
		priorStages = []string{string(models.StageCoating), string(models.StageCoating2)}
		priorStageLabel = string(models.StageCoating)
	}

	type row struct {
		PipeConfigID int `gorm:"column:pipe_config_id"`
		Available    int `gorm:"column:available"`
	}

	priorIn := "'" + strings.Join(priorStages, "','") + "'"
	var rows []row
	s.db.Raw(fmt.Sprintf(`
		SELECT
			pipe_config_id,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN stage_type IN (%s) THEN pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN stage_type = ? THEN pipes_processed ELSE 0 END), 0)
			) AS available
		FROM production_entries
		WHERE stage_type IN (%s, ?)
		  AND pipe_config_id > 0
		GROUP BY pipe_config_id
		HAVING available > 0
	`, priorIn, priorIn), string(stage), string(stage)).Scan(&rows)

	result := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		result = append(result, map[string]interface{}{
			"pipeConfigId": r.PipeConfigID,
			"available":    r.Available,
			"priorStage":   priorStageLabel,
		})
	}
	return result, nil
}

// ── Mutation methods ──────────────────────────────────────────────────────────

func (s *ProductionEntryService) Create(req CreateProductionEntryRequest, userID int, createdBy string) (*models.ProductionEntry, error) {
	// 1. Validate stage
	stage := models.ProdStageType(req.StageType)
	if models.StageIndex(stage) < 0 {
		return nil, &util.BusinessException{StatusCode: 400, Message: "invalid stageType"}
	}

	// 2. Load order (if PO-linked) or resolve pipe config directly (PO-free entry)
	var order models.ProductionOrder
	var entryPipeConfigID *int

	if req.ProductionOrderID != 0 {
		// PO-linked path (existing behaviour)
		if err := s.db.Preload("PipeConfig").First(&order, req.ProductionOrderID).Error; err != nil {
			return nil, &util.BusinessException{StatusCode: 400, Message: "production order not found"}
		}
		if order.Status == models.ProdOrderCancelled || order.Status == models.ProdOrderCompleted {
			return nil, &util.BusinessException{StatusCode: 400, Message: "cannot add entries to a completed or cancelled order"}
		}

		stageIdx := models.StageIndex(stage)
		spinningIdx := models.StageIndex(models.StageSpinning)
		if stage == models.StageSpinning && order.PipeConfigID == nil {
			if req.PipeConfigID == nil {
				return nil, &util.BusinessException{StatusCode: 400, Message: "pipeConfigId is required at SPINNING stage to assign pressure class"}
			}
			var pc models.PipeConfig
			if err := s.db.First(&pc, *req.PipeConfigID).Error; err != nil {
				return nil, &util.BusinessException{StatusCode: 400, Message: "pipeConfigId not found"}
			}
			if pc.DiameterMM != order.DiameterMm {
				return nil, &util.BusinessException{StatusCode: 400, Message: fmt.Sprintf("pipe config diameter (%dmm) does not match order diameter (%dmm)", pc.DiameterMM, order.DiameterMm)}
			}
			if err := s.db.Model(&order).Updates(map[string]interface{}{"pipe_config_id": *req.PipeConfigID}).Error; err != nil {
				return nil, err
			}
			order.PipeConfigID = req.PipeConfigID
			order.PipeConfig = &pc
		}
		if stageIdx > spinningIdx && order.PipeConfigID == nil {
			return nil, &util.BusinessException{StatusCode: 400, Message: "pipe config (pressure class) must be assigned at SPINNING before proceeding to this stage"}
		}

		// Prior-stage constraint: an entry can never be larger than the pipes
		// currently waiting in the prior stage (finished there minus already taken here).
		if order.PipeConfigID != nil {
			// Pipe type known: count by pipe type, wherever the pipes came from.
			available, priorStage, err := s.GetStageWipForConfig(*order.PipeConfigID, stage)
			if err != nil {
				return nil, err
			}
			if priorStage != "" && req.PipesProcessed > available {
				return nil, &util.BusinessException{
					StatusCode: 400,
					Message: fmt.Sprintf("pipesProcessed (%d) exceeds available at %s (%d)",
						req.PipesProcessed, priorStage, available),
				}
			}
		} else {
			// Pipe type not assigned yet (before SPINNING): count within this order.
			priorInfo, err := s.GetPriorStageCompleted(req.ProductionOrderID, stage)
			if err != nil {
				return nil, err
			}
			if priorInfo != nil {
				var alreadyTaken int
				s.db.Model(&models.ProductionEntry{}).
					Where("stage_type = ? AND production_order_id = ?", string(stage), req.ProductionOrderID).
					Select("COALESCE(SUM(pipes_processed), 0)").
					Scan(&alreadyTaken)
				available := priorInfo.PipesCompleted - alreadyTaken
				if available < 0 {
					available = 0
				}
				if req.PipesProcessed > available {
					return nil, &util.BusinessException{
						StatusCode: 400,
						Message: fmt.Sprintf("pipesProcessed (%d) exceeds available at %s (%d)",
							req.PipesProcessed, priorInfo.StageType, available),
					}
				}
			}
		}
		entryPipeConfigID = order.PipeConfigID
	} else {
		// PO-free path: pipe config is required
		if req.PipeConfigID == nil {
			return nil, &util.BusinessException{StatusCode: 400, Message: "pipeConfigId is required when no production order is specified"}
		}
		var pc models.PipeConfig
		if err := s.db.First(&pc, *req.PipeConfigID).Error; err != nil {
			return nil, &util.BusinessException{StatusCode: 400, Message: "pipeConfigId not found"}
		}
		entryPipeConfigID = req.PipeConfigID

		// Prior-stage constraint (aggregate WIP for this pipe config)
		available, priorStage, err := s.GetStageWipForConfig(*req.PipeConfigID, stage)
		if err != nil {
			return nil, err
		}
		if priorStage != "" && req.PipesProcessed > available {
			return nil, &util.BusinessException{
				StatusCode: 400,
				Message: fmt.Sprintf("pipesProcessed (%d) exceeds available at %s (%d)",
					req.PipesProcessed, priorStage, available),
			}
		}
	}

	// 4. Basic sanity checks
	if req.PipesCompleted > req.PipesProcessed {
		return nil, &util.BusinessException{StatusCode: 400, Message: "pipesCompleted cannot exceed pipesProcessed"}
	}
	if req.PipesProcessed < 0 || req.PipesCompleted < 0 {
		return nil, &util.BusinessException{StatusCode: 400, Message: "pipe counts cannot be negative"}
	}

	// 5. BedType validation
	var bedTypePtr *models.BedType
	if stage == models.StageSpinning {
		if req.BedType == nil || *req.BedType == "" {
			return nil, &util.BusinessException{StatusCode: 400, Message: "bedType is required for SPINNING stage"}
		}
		bt := models.BedType(*req.BedType)
		if bt != models.BedSmall && bt != models.BedLarge && bt != models.BedExtraLarge {
			return nil, &util.BusinessException{StatusCode: 400, Message: "bedType must be SMALL_BED, LARGE_BED or EXTRA_LARGE_BED"}
		}
		bedTypePtr = &bt
	} else if req.BedType != nil && *req.BedType != "" {
		return nil, &util.BusinessException{StatusCode: 400, Message: "bedType is only valid for the SPINNING stage"}
	}

	// 6. Compute rejected count
	rejected := req.PipesProcessed - req.PipesCompleted
	if req.PipesRejected != nil {
		rejected = *req.PipesRejected
	}

	// 7. Entry date
	entryDate := time.Now()
	if req.EntryDate != nil {
		entryDate = *req.EntryDate
	}

	// 8. Shift name
	var shiftNamePtr *models.ProdShiftName
	if req.ShiftName != nil {
		sn := models.ProdShiftName(*req.ShiftName)
		shiftNamePtr = &sn
	}

	var productionOrderIDPtr *int
	if req.ProductionOrderID != 0 {
		productionOrderIDPtr = &req.ProductionOrderID
	}

	entry := &models.ProductionEntry{
		ProductionOrderID: productionOrderIDPtr,
		StageType:         stage,
		PipeConfigID:      entryPipeConfigID,
		PipesProcessed:    req.PipesProcessed,
		PipesCompleted:    req.PipesCompleted,
		PipesRejected:     rejected,
		EntryDate:         entryDate,
		Notes:             req.Notes,
		BedType:           bedTypePtr,
		MachineID:         req.MachineID,
		ShiftName:         shiftNamePtr,
		OperatorUserID:    req.OperatorUserID,
		CreatedByUserID:   &userID,
		CreatedBy:         &createdBy,
		UpdatedBy:         &createdBy,
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(entry).Error; err != nil {
			return err
		}

		// 9. Auto-create material consumptions for SPINNING / WINDING / COATING
		if models.MaterialStages[stage] && req.PipesCompleted > 0 && req.ProductionOrderID != 0 {
			if string(stage) == "COATING" || string(stage) == "COATING_2" {
				req.Consumptions = expandCoatingConsumptions(tx, entry, req.Consumptions)
			}
			if err := s.checkMaterialStock(tx, entry, req, order); err != nil {
				return err
			}
			if err := TrackStock(tx, order.OutletID, nil, "Production: "+string(stage), "PRODUCTION", uint(entry.ID), func() error {
				return s.createConsumptions(tx, entry, req, order)
			}); err != nil {
				return err
			}
		}

		// 10. Auto-advance order status to IN_PROGRESS (PO-linked only)
		if req.ProductionOrderID != 0 && (order.Status == models.ProdOrderDraft || order.Status == models.ProdOrderPlanned) {
			tx.Model(&models.ProductionOrder{}).Where("id = ?", order.ID).
				Updates(map[string]interface{}{
					"status":            models.ProdOrderInProgress,
					"actual_start_date": time.Now(),
				})
		}

		// 11. On FINAL_TESTING completion, credit finished-goods inventory
		if stage == models.StageFinalTesting && entry.PipesCompleted > 0 {
			creditOrder := order
			if req.ProductionOrderID == 0 && entry.PipeConfigID != nil {
				// PO-free: load pipe config and default to factory outlet (1)
				var pc models.PipeConfig
				if err := tx.First(&pc, *entry.PipeConfigID).Error; err == nil {
					creditOrder.PipeConfig = &pc
				}
				creditOrder.OutletID = 1
			}
			if err := s.creditFinishedGoodsInventory(tx, creditOrder, entry.PipesCompleted, createdBy); err != nil {
				return err
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// 11. Trigger async cost sheet computation (PO-linked only)
	if req.ProductionOrderID != 0 {
		go func() {
			_, _ = s.costSheetService.ComputeForOrder(req.ProductionOrderID)
		}()
	}

	return s.GetByID(entry.ID)
}

func (s *ProductionEntryService) createConsumptions(
	tx *gorm.DB,
	entry *models.ProductionEntry,
	req CreateProductionEntryRequest,
	order models.ProductionOrder,
) error {
	// Use caller-provided consumptions if supplied (actual qty override)
	if len(req.Consumptions) > 0 {
		for _, c := range req.Consumptions {
			// Reject inactive products
			var prod models.Product
			if err := tx.First(&prod, c.MaterialProductID).Error; err != nil {
				return fmt.Errorf("material product %d not found", c.MaterialProductID)
			}
			if !prod.Active {
				return fmt.Errorf("material product %q is inactive and cannot be used in production", prod.Name)
			}
			// Get unit cost from inventory
			unitCost := decimal.Zero
			var inv models.Inventory
			if err := tx.Where("product_id = ? AND outlet_id = ?", c.MaterialProductID, order.OutletID).
				First(&inv).Error; err == nil {
				if inv.AverageCost != nil {
					unitCost = *inv.AverageCost
				}
			}
			consumption := &models.MaterialConsumption{
				ProductionEntryID:    entry.ID,
				PipeConfigMaterialID: c.PipeConfigMaterialID,
				MaterialProductID:    c.MaterialProductID,
				OutletID:             order.OutletID,
				ConsumedQty:          c.ConsumedQty,
				UOM:                  c.UOM,
				UnitCost:             unitCost,
				TotalCost:            unitCost.Mul(c.ConsumedQty),
				CreatedBy:            entry.CreatedBy,
			}
			if err := tx.Create(consumption).Error; err != nil {
				return err
			}
			// Resolve virtual + convert units before deducting
			deductProductID, deductQty := resolveVirtualMaterial(tx, c.MaterialProductID, c.ConsumedQty)
			if deductProductID == c.MaterialProductID {
				var prod models.Product
				if tx.First(&prod, c.MaterialProductID).Error == nil {
					if prod.SaleUOM != nil && prod.UnitOfMeasure != *prod.SaleUOM && prod.SaleFactor.GreaterThan(decimal.Zero) {
						deductQty = c.ConsumedQty.Div(prod.SaleFactor)
					}
				}
			}
			s.deductInventory(tx, deductProductID, order.OutletID, deductQty)
		}
		return nil
	}

	// Auto-calculate from pipe config formula — deduplicate by material per stage
	var allMatsC []models.PipeConfigMaterial
	tx.Where("pipe_config_id = ? AND stage_type = ?", entry.PipeConfigID, entry.StageType).Find(&allMatsC)
	seenC := map[int]bool{}
	var materials []models.PipeConfigMaterial
	for _, m := range allMatsC {
		if !seenC[m.MaterialProductID] {
			seenC[m.MaterialProductID] = true
			materials = append(materials, m)
		}
	}

	qty := decimal.NewFromInt(int64(entry.PipesCompleted))
	for _, mat := range materials {
		consumedQty := mat.QuantityPerPipe.Mul(qty)
		// Apply scrap percent: gross = qty_net × (1 + scrap%/100)
		if mat.ScrapPercent.GreaterThan(decimal.Zero) {
			factor := decimal.NewFromInt(1).Add(mat.ScrapPercent.Div(decimal.NewFromInt(100)))
			consumedQty = consumedQty.Mul(factor)
		}

		unitCost := decimal.Zero
		var inv models.Inventory
		if err := tx.Where("product_id = ? AND outlet_id = ?", mat.MaterialProductID, order.OutletID).
			First(&inv).Error; err == nil {
			if inv.AverageCost != nil {
				unitCost = *inv.AverageCost
			}
		}

		pcMatID := mat.ID
		consumption := &models.MaterialConsumption{
			ProductionEntryID:    entry.ID,
			PipeConfigMaterialID: &pcMatID,
			MaterialProductID:    mat.MaterialProductID,
			OutletID:             order.OutletID,
			ConsumedQty:          consumedQty,
			UOM:                  mat.UOM,
			UnitCost:             unitCost,
			TotalCost:            unitCost.Mul(consumedQty),
			CreatedBy:            entry.CreatedBy,
		}
		if err := tx.Create(consumption).Error; err != nil {
			// Non-fatal: material product may not exist in this DB instance
			continue
		}
		// Resolve virtual materials (e.g. EXTRA CEMENT → Cement Bags) then deduct
		deductProductID, deductQty := resolveVirtualMaterial(tx, mat.MaterialProductID, consumedQty)
		// Also convert UOM if inventory unit differs from formula unit (e.g. brass nos → kg)
		if deductProductID == mat.MaterialProductID {
			var prod models.Product
			if tx.First(&prod, mat.MaterialProductID).Error == nil {
				if prod.UnitOfMeasure != mat.UOM && prod.SaleUOM != nil && *prod.SaleUOM == mat.UOM && prod.SaleFactor.GreaterThan(decimal.Zero) {
					deductQty = consumedQty.Div(prod.SaleFactor)
				}
			}
		}
		s.deductInventory(tx, deductProductID, order.OutletID, deductQty)
	}
	return nil
}

func (s *ProductionEntryService) checkMaterialStock(tx *gorm.DB, entry *models.ProductionEntry, req CreateProductionEntryRequest, order models.ProductionOrder) error {
	// If caller provided explicit consumptions, check each one
	if len(req.Consumptions) > 0 {
		for _, c := range req.Consumptions {
			checkProductID, checkQty := resolveVirtualMaterial(tx, c.MaterialProductID, c.ConsumedQty)
			var inv models.Inventory
			if err := tx.Where("product_id = ? AND outlet_id = ?", checkProductID, order.OutletID).First(&inv).Error; err != nil {
				inv = models.Inventory{} // no stock record means zero stock
			}
			// Convert inventory QOH to formula units if product is stored in a different unit (e.g. brass → kg)
			var checkProd models.Product
			effectiveQOH := inv.QuantityOnHand
			if tx.First(&checkProd, checkProductID).Error == nil {
				if checkProd.AllowNegativeStock {
					continue
				}
				if checkProd.SaleUOM != nil && checkProd.UnitOfMeasure != *checkProd.SaleUOM && checkProd.SaleFactor.GreaterThan(decimal.Zero) {
					effectiveQOH = inv.QuantityOnHand.Mul(checkProd.SaleFactor)
				}
			}
			if effectiveQOH.LessThan(checkQty) {
				var prod models.Product
				name := fmt.Sprintf("product #%d", c.MaterialProductID)
				if tx.First(&prod, c.MaterialProductID).Error == nil {
					name = prod.Name
				}
				return &util.BusinessException{
					StatusCode: 400,
					Message: fmt.Sprintf("insufficient stock for %s: available %.2f, required %.2f",
						name, effectiveQOH.InexactFloat64(), checkQty.InexactFloat64()),
				}
			}
		}
		return nil
	}

	// Auto-calculated consumptions from pipe config formula
	var allMaterials []models.PipeConfigMaterial
	tx.Where("pipe_config_id = ? AND stage_type = ?", entry.PipeConfigID, entry.StageType).Find(&allMaterials)
	// Deduplicate by material_product_id (keep first occurrence)
	seen := map[int]bool{}
	var materials []models.PipeConfigMaterial
	for _, m := range allMaterials {
		if !seen[m.MaterialProductID] {
			seen[m.MaterialProductID] = true
			materials = append(materials, m)
		}
	}

	qty := decimal.NewFromInt(int64(entry.PipesCompleted))
	var shortfalls []string
	for _, mat := range materials {
		consumedQty := mat.QuantityPerPipe.Mul(qty)
		if mat.ScrapPercent.GreaterThan(decimal.Zero) {
			factor := decimal.NewFromInt(1).Add(mat.ScrapPercent.Div(decimal.NewFromInt(100)))
			consumedQty = consumedQty.Mul(factor)
		}
		// Resolve virtual materials (e.g. EXTRA CEMENT → Cement Bags)
		checkProductID, checkQty := resolveVirtualMaterial(tx, mat.MaterialProductID, consumedQty)
		var inv models.Inventory
		if err := tx.Where("product_id = ? AND outlet_id = ?", checkProductID, order.OutletID).First(&inv).Error; err != nil {
			inv = models.Inventory{} // no stock record means zero stock
		}
		var prod models.Product
		name := fmt.Sprintf("product #%d", mat.MaterialProductID)
		tx.First(&prod, mat.MaterialProductID)
		if prod.Name != "" {
			name = prod.Name
		}
		var checkProd models.Product
		tx.First(&checkProd, checkProductID)
		if checkProd.AllowNegativeStock {
			continue
		}
		// Convert inventory QOH to check units if they differ (e.g. brass → kg via sale_factor)
		effectiveQOH := inv.QuantityOnHand
		if checkProd.UnitOfMeasure != "" && checkProd.SaleUOM != nil && checkProd.UnitOfMeasure != *checkProd.SaleUOM && checkProd.SaleFactor.GreaterThan(decimal.Zero) {
			effectiveQOH = inv.QuantityOnHand.Mul(checkProd.SaleFactor)
			checkQty = consumedQty // compare in formula units (kg) when using sale_factor expansion
		}
		if effectiveQOH.LessThan(checkQty) {
			shortfalls = append(shortfalls, fmt.Sprintf("%s (available: %.2f %s, required: %.2f %s)",
				name, effectiveQOH.InexactFloat64(), mat.UOM, consumedQty.InexactFloat64(), mat.UOM))
		}
	}
	if len(shortfalls) > 0 {
		return &util.BusinessException{
			StatusCode: 400,
			Message:    "insufficient raw material stock:\n" + strings.Join(shortfalls, "\n"),
		}
	}
	return nil
}

func (s *ProductionEntryService) deductInventory(tx *gorm.DB, productID, outletID int, qty decimal.Decimal) {
	var inv models.Inventory
	if err := tx.Where("product_id = ? AND outlet_id = ?", productID, outletID).First(&inv).Error; err != nil {
		return // inventory record doesn't exist yet — non-blocking
	}
	newQOH := inv.QuantityOnHand.Sub(qty)
	now := time.Now()
	tx.Model(&inv).Updates(map[string]interface{}{
		"quantity_on_hand":  newQOH,
		"last_stock_update": now,
	})
}

// creditFinishedGoodsInventory finds-or-creates a FINISHED_PIPE product for the
// pipe config and adds pipesCompleted to its inventory for the outlet.
func (s *ProductionEntryService) creditFinishedGoodsInventory(
	tx *gorm.DB,
	order models.ProductionOrder,
	pipesCompleted int,
	updatedBy string,
) error {
	if order.PipeConfig == nil {
		// Reload pipe config if not preloaded
		var pc models.PipeConfig
		if err := tx.First(&pc, order.PipeConfigID).Error; err != nil {
			return fmt.Errorf("pipe config %d not found: %w", order.PipeConfigID, err)
		}
		order.PipeConfig = &pc
	}

	productName := order.PipeConfig.Name // e.g. "PCCP 500mm 10kg"

	// 1. Find or create the finished-goods product
	var product models.Product
	result := tx.Where("name = ? AND item_type = ?", productName, "FINISHED_PIPE").First(&product)
	if result.Error == gorm.ErrRecordNotFound {
		product = models.Product{
			Name:           productName,
			ItemType:       "FINISHED_PIPE",
			ProductType:    "PHYSICAL",
			UnitOfMeasure:  "pcs",
			TrackInventory: true,
			Active:         true,
			UpdatedBy:      &updatedBy,
			CreatedBy:      &updatedBy,
		}
		if err := tx.Create(&product).Error; err != nil {
			return fmt.Errorf("failed to create finished-goods product: %w", err)
		}
	} else if result.Error != nil {
		return fmt.Errorf("error looking up finished-goods product: %w", result.Error)
	}

	// 2. Upsert the inventory record — add pipesCompleted to quantity_on_hand
	qty := decimal.NewFromInt(int64(pipesCompleted))
	now := time.Now()

	var inv models.Inventory
	invResult := tx.Where("product_id = ? AND outlet_id = ? AND variant_id IS NULL", product.ID, order.OutletID).First(&inv)
	if invResult.Error == gorm.ErrRecordNotFound {
		// Create fresh inventory record
		inv = models.Inventory{
			ProductID:       product.ID,
			OutletID:        order.OutletID,
			QuantityOnHand:  qty,
			ReorderLevel:    0,
			ReorderQuantity: 0,
			LastStockUpdate: &now,
			CreatedBy:       &updatedBy,
			UpdatedBy:       &updatedBy,
		}
		return tx.Create(&inv).Error
	} else if invResult.Error != nil {
		return fmt.Errorf("error looking up inventory: %w", invResult.Error)
	}

	// Increment existing record
	return tx.Model(&inv).Updates(map[string]interface{}{
		"quantity_on_hand":  inv.QuantityOnHand.Add(qty),
		"last_stock_update": now,
		"updated_by":        updatedBy,
	}).Error
}

// expandCoatingConsumptions makes a coating entry consume every material in the
// pipe formula for the sand route the user picked. The apps send only the picked
// sand, which left dust and cement undeducted.
//   - Plaster Sand route:   plaster sand + cement + extra cement (no crushed sand / dust)
//   - Crushed & Dust route: crushed sand + dust + cement + extra cement (no plaster sand)
// Quantities the user sent are kept; missing ones come from the formula.
func expandCoatingConsumptions(tx *gorm.DB, entry *models.ProductionEntry, sent []MaterialConsumptionInput) []MaterialConsumptionInput {
	if len(sent) == 0 || entry.PipeConfigID == nil {
		return sent
	}
	var all []models.PipeConfigMaterial
	tx.Where("pipe_config_id = ? AND stage_type = ?", entry.PipeConfigID, entry.StageType).Order("id").Find(&all)
	if len(all) == 0 {
		return sent
	}
	names := map[int]string{}
	for _, m := range all {
		var p models.Product
		if tx.First(&p, m.MaterialProductID).Error == nil {
			names[m.MaterialProductID] = strings.ToLower(strings.TrimSpace(p.Name))
		}
	}
	plaster, crushed := false, false
	sentBy := map[int]MaterialConsumptionInput{}
	for _, c := range sent {
		sentBy[c.MaterialProductID] = c
		n := names[c.MaterialProductID]
		if strings.Contains(n, "plaster sand") {
			plaster = true
		} else if strings.Contains(n, "crushed sand") {
			crushed = true
		}
	}
	if plaster == crushed { // unclear route (neither, or both): leave as sent
		return sent
	}
	qty := decimal.NewFromInt(int64(entry.PipesCompleted))
	seen := map[int]bool{}
	var out []MaterialConsumptionInput
	for _, m := range all {
		if seen[m.MaterialProductID] {
			continue
		}
		seen[m.MaterialProductID] = true
		n := names[m.MaterialProductID]
		isPlaster := strings.Contains(n, "plaster sand")
		isCrushedRoute := strings.Contains(n, "crushed sand") || n == "dust"
		if (plaster && isCrushedRoute) || (crushed && isPlaster) {
			continue
		}
		if c, ok := sentBy[m.MaterialProductID]; ok {
			out = append(out, c)
			continue
		}
		q := m.QuantityPerPipe.Mul(qty)
		if m.ScrapPercent.GreaterThan(decimal.Zero) {
			q = q.Mul(decimal.NewFromInt(1).Add(m.ScrapPercent.Div(decimal.NewFromInt(100))))
		}
		id := m.ID
		out = append(out, MaterialConsumptionInput{
			PipeConfigMaterialID: &id,
			MaterialProductID:    m.MaterialProductID,
			ConsumedQty:          q,
			UOM:                  m.UOM,
		})
	}
	return out
}
