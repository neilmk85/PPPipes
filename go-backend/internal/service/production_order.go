package service

import (
	"fmt"
	"time"

	"github.com/nilesh/pos-backend/internal/models"
	"github.com/nilesh/pos-backend/internal/util"
	"gorm.io/gorm"
)

type ProductionOrderService struct {
	db *gorm.DB
}

func NewProductionOrderService(db *gorm.DB) *ProductionOrderService {
	return &ProductionOrderService{db: db}
}

// ── DTOs ─────────────────────────────────────────────────────────────────────

type CreateProductionOrderRequest struct {
	SalesOrderID *int       `json:"salesOrderId"`
	PipeConfigID *int       `json:"pipeConfigId"` // optional — assigned at Spinning stage
	DiameterMm   int        `json:"diameterMm"`   // required — pipe diameter in mm
	OutletID     int        `json:"outletId"`
	PlannedQty   int        `json:"plannedQty"`
	PlannedStart *time.Time `json:"plannedStartDate"`
	PlannedEnd   *time.Time `json:"plannedEndDate"`
	Notes        *string    `json:"notes"`
}

type UpdateProductionOrderStatusRequest struct {
	Status          string  `json:"status"`
	HoldReason      *string `json:"holdReason"`
	HoldQtyProduced *int    `json:"holdQtyProduced"`
	CompletionQty   *int    `json:"completionQty"`
	CompletionNote  *string `json:"completionNote"`
}

type EarlyCloseSOItem struct {
	ProductionOrderID int `json:"productionOrderId"`
	CompletionQty     int `json:"completionQty"`
}

type EarlyCloseSORequest struct {
	Note  string             `json:"note"`
	Items []EarlyCloseSOItem `json:"items"`
}

// StageProgress summarises pipe counts for one stage
type StageProgress struct {
	StageType      models.ProdStageType `json:"stageType"`
	PipesProcessed int                  `json:"pipesProcessed"`
	PipesCompleted int                  `json:"pipesCompleted"`
	PipesRejected  int                  `json:"pipesRejected"`
	EntryCount     int                  `json:"entryCount"`
}

type ProductionProgress struct {
	ProductionOrderID int             `json:"productionOrderId"`
	PlannedQty        int             `json:"plannedQty"`
	Stages            []StageProgress `json:"stages"`
}

// ── DTOs (summary) ────────────────────────────────────────────────────────────

// OrderSummary is a lightweight view of a production order used for list pages.
// FinishedPipes is the sum of pipesCompleted for FINAL_TESTING entries.
type OrderSummary struct {
	ID             int       `json:"id"`
	PONumber       string    `json:"poNumber"`
	PlannedQty     int       `json:"plannedQty"`
	Status         string    `json:"status"`
	OutletID       int       `json:"outletId"`
	FinishedPipes  int       `json:"finishedPipes"`
	PipeConfigID   *int      `json:"pipeConfigId"`
	PipeConfigName string    `json:"pipeConfigName"`
	DiameterMm     int       `json:"diameterMm"`
	PressureClass  string    `json:"pressureClass"`
	LengthM        float64   `json:"lengthM"`
	CreatedAt      time.Time `json:"createdAt"`
}

// GetSummaries returns all production orders with their per-stage completed count.
// stage: which stage to measure completion against (defaults to FINAL_TESTING).
// finishedPipes = sum of pipes_completed for the given stage.
func (s *ProductionOrderService) GetSummaries(stage string) ([]OrderSummary, error) {
	if stage == "" {
		stage = "FINAL_TESTING"
	}
	var summaries []OrderSummary
	err := s.db.
		Table("production_orders po").
		Select(`po.id, po.po_number, po.planned_qty, po.status, po.outlet_id, po.pipe_config_id, po.created_at,
			COALESCE(pc.name, CONCAT(po.diameter_mm, 'mm (Pre-Spinning)')) AS pipe_config_name,
			COALESCE(pc.diameter_mm, po.diameter_mm) AS diameter_mm,
			COALESCE(pc.pressure_class, '') AS pressure_class,
			COALESCE(pc.length_m, 5.25) AS length_m,
			COALESCE(SUM(CASE WHEN pe.stage_type = ? THEN pe.pipes_completed ELSE 0 END), 0) AS finished_pipes`, stage).
		Joins("LEFT JOIN pipe_configs pc ON pc.id = po.pipe_config_id").
		Joins("LEFT JOIN production_entries pe ON pe.production_order_id = po.id").
		Group("po.id, po.po_number, po.planned_qty, po.status, po.outlet_id, po.pipe_config_id, po.created_at, pc.name, pc.diameter_mm, pc.pressure_class, pc.length_m").
		Order("po.created_at DESC").
		Scan(&summaries).Error
	return summaries, err
}

// ── Stage Overview ────────────────────────────────────────────────────────────

// StageOverviewRow holds, per pipe config, the total planned quantity from all
// ACTIVE (non-cancelled, non-completed) production orders, plus the cumulative
// pipes_completed at each stage for those same orders.
type StageOverviewRow struct {
	PipeConfigID       int    `gorm:"column:pipe_config_id"    json:"pipeConfigId"`
	PipeName           string `gorm:"column:pipe_name"         json:"pipeName"`
	DiameterMm         int    `gorm:"column:diameter_mm"       json:"diameterMm"`
	PressureClass      string `gorm:"column:pressure_class"    json:"pressureClass"`
	TotalPlanned       int    `gorm:"column:total_planned"     json:"totalPlanned"`
	Fabrication        int    `gorm:"column:fabrication"        json:"fabrication"`
	FabricationTesting int    `gorm:"column:fabrication_testing" json:"fabricationTesting"`
	Moulding           int    `gorm:"column:moulding"           json:"moulding"`
	Spinning           int    `gorm:"column:spinning"           json:"spinning"`
	Demoulding         int    `gorm:"column:demoulding"         json:"demoulding"`
	Curing1            int    `gorm:"column:curing_1"           json:"curing1"`
	Curing2            int    `gorm:"column:curing_2"           json:"curing2"`
	Winding            int    `gorm:"column:winding"            json:"winding"`
	Winding2           int    `gorm:"column:winding_2"          json:"winding2"`
	Coating            int    `gorm:"column:coating"            json:"coating"`
	Coating2           int    `gorm:"column:coating_2"          json:"coating2"`
	FinalTesting       int    `gorm:"column:final_testing"      json:"finalTesting"`
}

// GetStageOverview returns one row per pipe config that has at least one active
// production order (status not in CANCELLED / COMPLETED).
//
// total_planned  = SUM(planned_qty) from active orders only — computed in a
//
//	subquery so it is never inflated by the entry-level join.
//
// per-stage done = SUM(pipes_completed) from entries that belong to active orders.
func (s *ProductionOrderService) GetStageOverview() ([]StageOverviewRow, error) {
	var rows []StageOverviewRow
	err := s.db.Raw(`
		SELECT
			pc.id   AS pipe_config_id,
			pc.name AS pipe_name,
			pc.diameter_mm,
			pc.pressure_class,
			plans.total_planned,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION'         THEN pe.pipes_completed ELSE 0 END), 0) AS fabrication,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION_TESTING' THEN pe.pipes_completed ELSE 0 END), 0) AS fabrication_testing,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'MOULDING'            THEN pe.pipes_completed ELSE 0 END), 0) AS moulding,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'SPINNING'            THEN pe.pipes_completed ELSE 0 END), 0) AS spinning,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'DEMOULDING'          THEN pe.pipes_completed ELSE 0 END), 0) AS demoulding,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_1'            THEN pe.pipes_completed ELSE 0 END), 0) AS curing_1,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_2'            THEN pe.pipes_completed ELSE 0 END), 0) AS curing_2,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'WINDING'             THEN pe.pipes_completed ELSE 0 END), 0) AS winding,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'WINDING_2'           THEN pe.pipes_completed ELSE 0 END), 0) AS winding_2,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING'             THEN pe.pipes_completed ELSE 0 END), 0) AS coating,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING_2'           THEN pe.pipes_completed ELSE 0 END), 0) AS coating_2,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING'       THEN pe.pipes_completed ELSE 0 END), 0) AS final_testing
		FROM pipe_configs pc
		INNER JOIN (
			SELECT pipe_config_id, SUM(planned_qty) AS total_planned
			FROM   production_orders
			WHERE  status NOT IN ('CANCELLED', 'COMPLETED')
			GROUP  BY pipe_config_id
		) plans ON plans.pipe_config_id = pc.id
		LEFT JOIN production_orders po
			ON  po.pipe_config_id = pc.id
			AND po.status NOT IN ('CANCELLED', 'COMPLETED')
		LEFT JOIN production_entries pe
			ON  (pe.production_order_id = po.id)
			OR  (pe.production_order_id IS NULL AND pe.pipe_config_id = pc.id)
		GROUP BY pc.id, pc.name, pc.diameter_mm, pc.pressure_class, plans.total_planned
		ORDER BY pc.name ASC
	`).Scan(&rows).Error
	return rows, err
}

// OrderOverviewRow is one active production order with pipes completed per stage.
type OrderOverviewRow struct {
	ID                 int     `gorm:"column:id"             json:"id"`
	PONumber           string  `gorm:"column:po_number"      json:"poNumber"`
	Status             string  `gorm:"column:status"         json:"status"`
	PlannedQty         int     `gorm:"column:planned_qty"    json:"plannedQty"`
	PipeName           string  `gorm:"column:pipe_name"      json:"pipeName"`
	SONumber           *string `gorm:"column:so_number"      json:"soNumber"`
	CustomerName       *string `gorm:"column:customer_name"  json:"customerName"`
	PlannedEndDate     *string `gorm:"column:planned_end_date" json:"plannedEndDate"`
	Fabrication        int     `gorm:"column:fabrication"         json:"fabrication"`
	FabricationTesting int     `gorm:"column:fabrication_testing" json:"fabricationTesting"`
	Moulding           int     `gorm:"column:moulding"            json:"moulding"`
	Spinning           int     `gorm:"column:spinning"            json:"spinning"`
	Demoulding         int     `gorm:"column:demoulding"          json:"demoulding"`
	Curing1            int     `gorm:"column:curing_1"            json:"curing1"`
	Curing2            int     `gorm:"column:curing_2"            json:"curing2"`
	Winding            int     `gorm:"column:winding"             json:"winding"`
	Winding2           int     `gorm:"column:winding_2"           json:"winding2"`
	Coating            int     `gorm:"column:coating"             json:"coating"`
	Coating2           int     `gorm:"column:coating_2"           json:"coating2"`
	FinalTesting       int     `gorm:"column:final_testing"       json:"finalTesting"`
}

// GetOrderOverview returns one row per active production order (not CANCELLED /
// COMPLETED) with the pipes completed at each stage, counted only from entries
// recorded against that order.
func (s *ProductionOrderService) GetOrderOverview() ([]OrderOverviewRow, error) {
	var rows []OrderOverviewRow
	err := s.db.Raw(`
		SELECT
			po.id, po.po_number, po.status, po.planned_qty, po.planned_end_date,
			pc.name AS pipe_name,
			so.so_number AS so_number,
			c.name AS customer_name,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION'         THEN pe.pipes_completed ELSE 0 END), 0) AS fabrication,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION_TESTING' THEN pe.pipes_completed ELSE 0 END), 0) AS fabrication_testing,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'MOULDING'            THEN pe.pipes_completed ELSE 0 END), 0) AS moulding,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'SPINNING'            THEN pe.pipes_completed ELSE 0 END), 0) AS spinning,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'DEMOULDING'          THEN pe.pipes_completed ELSE 0 END), 0) AS demoulding,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_1'            THEN pe.pipes_completed ELSE 0 END), 0) AS curing_1,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_2'            THEN pe.pipes_completed ELSE 0 END), 0) AS curing_2,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'WINDING'             THEN pe.pipes_completed ELSE 0 END), 0) AS winding,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'WINDING_2'           THEN pe.pipes_completed ELSE 0 END), 0) AS winding_2,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING'             THEN pe.pipes_completed ELSE 0 END), 0) AS coating,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING_2'           THEN pe.pipes_completed ELSE 0 END), 0) AS coating_2,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING'       THEN pe.pipes_completed ELSE 0 END), 0) AS final_testing
		FROM production_orders po
		INNER JOIN pipe_configs pc ON pc.id = po.pipe_config_id
		LEFT JOIN sales_orders so  ON so.id = po.sales_order_id
		LEFT JOIN customers c      ON c.id  = so.customer_id
		LEFT JOIN production_entries pe ON pe.production_order_id = po.id
		WHERE po.status NOT IN ('CANCELLED', 'COMPLETED')
		GROUP BY po.id, po.po_number, po.status, po.planned_qty, po.planned_end_date,
		         pc.name, so.so_number, c.name
		ORDER BY po.created_at DESC
	`).Scan(&rows).Error
	return rows, err
}

// PipeSummary aggregates production data per pipe type across all orders.
type PipeSummary struct {
	PipeConfigID  int    `json:"pipeConfigId"`
	PipeName      string `json:"pipeName"`
	DiameterMm    int    `json:"diameterMm"`
	PressureClass string `json:"pressureClass"`
	TotalOrdered  int    `json:"totalOrdered"`
	TotalFinished int    `json:"totalFinished"`
	TotalRejected int    `json:"totalRejected"`
}

// GetPipeSummary returns one row per pipe config with totals summed across all
// production orders. Optional filters:
//   - pipeName: partial case-insensitive match on pc.name
//   - fromDate/toDate: restrict FINAL_TESTING entries by entry_date
//
// totalOrdered is always the full plannedQty sum (unaffected by date).
// totalFinished counts FINAL_TESTING pipesCompleted within the date window.
func (s *ProductionOrderService) GetPipeSummary(pipeName, fromDate, toDate string) ([]PipeSummary, error) {
	// Build the conditional expression for finished pipes so the date filter
	// only narrows the FINAL_TESTING rows, not the whole join.
	finishedExpr := `CASE WHEN pe.stage_type = 'FINAL_TESTING'`
	var args []interface{}
	if fromDate != "" {
		finishedExpr += ` AND pe.entry_date >= ?`
		args = append(args, fromDate)
	}
	if toDate != "" {
		finishedExpr += ` AND pe.entry_date <= ?`
		args = append(args, toDate)
	}
	finishedExpr += ` THEN pe.pipes_completed ELSE 0 END`

	q := s.db.
		Table("pipe_configs pc").
		Select(`pc.id AS pipe_config_id, pc.name AS pipe_name, pc.diameter_mm, pc.pressure_class,
			COALESCE(SUM(po.planned_qty), 0) AS total_ordered,
			COALESCE(SUM(`+finishedExpr+`), 0) AS total_finished,
			COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING' THEN pe.pipes_rejected ELSE 0 END), 0) AS total_rejected`, args...).
		Joins("LEFT JOIN production_orders po ON po.pipe_config_id = pc.id").
		Joins("LEFT JOIN production_entries pe ON pe.production_order_id = po.id").
		Group("pc.id, pc.name, pc.diameter_mm, pc.pressure_class").
		Order("pc.name ASC")

	if pipeName != "" {
		q = q.Where("pc.name LIKE ?", "%"+pipeName+"%")
	}

	var rows []PipeSummary
	return rows, q.Scan(&rows).Error
}

// IntermediateStock holds pipe counts waiting at key intermediate stages.
type IntermediateStock struct {
	PipeConfigID  int    `json:"pipeConfigId"`
	PipeName      string `json:"pipeName"`
	DiameterMm    int    `json:"diameterMm"`
	PressureClass string `json:"pressureClass"`
	Curing1       int    `json:"curing1"`
	Curing2       int    `json:"curing2"`
	FinalTesting  int    `json:"finalTesting"`
	PDI           int    `json:"pdi"`
	Total         int    `json:"total"`
}

// AllStagesStock holds pipe counts at every production stage.
type AllStagesStock struct {
	PipeConfigID       int    `json:"pipeConfigId"`
	PipeName           string `json:"pipeName"`
	DiameterMm         int    `json:"diameterMm"`
	PressureClass      string `json:"pressureClass"`
	Fabrication        int    `json:"fabrication"`
	FabricationTesting int    `json:"fabricationTesting"`
	Moulding           int    `json:"moulding"`
	Spinning           int    `json:"spinning"`
	Demoulding         int    `json:"demoulding"`
	Curing1            int    `json:"curing1"`
	Winding            int    `json:"winding"`
	Winding2           int    `json:"winding2"`
	Coating            int    `json:"coating"`
	Coating2           int    `json:"coating2"`
	Curing2            int    `json:"curing2"`
	FinalTesting       int    `json:"finalTesting"`
	PDI                int    `json:"pdi"`
	Total              int    `json:"total"`
}

// GetAllStagesStock returns, per pipe config, how many pipes are currently
// sitting at each production stage (WIP). Optionally filtered by entry_date range.
func (s *ProductionOrderService) GetAllStagesStock(fromDate, toDate string) ([]AllStagesStock, error) {
	filterClause := ""
	args := []interface{}{}
	if fromDate != "" {
		filterClause += " AND pe.entry_date >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		filterClause += " AND pe.entry_date <= ?"
		args = append(args, toDate)
	}

	// WIP per stage = completed at this stage − processed at downstream stage(s).
	// Non-linear routing:
	//   CURING_1  drained by WINDING + WINDING_2
	//   COATING   drained by CURING_2
	//   COATING_2 drained by CURING_2 (same CURING_2 pool)
	query := `
		SELECT
			pc.id   AS pipe_config_id,
			pc.name AS pipe_name,
			pc.diameter_mm,
			pc.pressure_class,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION'         THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION_TESTING' THEN pe.pipes_processed ELSE 0 END), 0)
			) AS fabrication,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FABRICATION_TESTING' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'MOULDING'            THEN pe.pipes_processed ELSE 0 END), 0)
			) AS fabrication_testing,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'MOULDING'   THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'SPINNING'   THEN pe.pipes_processed ELSE 0 END), 0)
			) AS moulding,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'SPINNING'   THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'DEMOULDING' THEN pe.pipes_processed ELSE 0 END), 0)
			) AS spinning,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'DEMOULDING' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_1'   THEN pe.pipes_processed ELSE 0 END), 0)
			) AS demoulding,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_1' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type IN ('WINDING','WINDING_2') THEN pe.pipes_processed ELSE 0 END), 0)
			) AS curing1,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'WINDING' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING' THEN pe.pipes_processed ELSE 0 END), 0)
			) AS winding,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'WINDING_2'  THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING_2'  THEN pe.pipes_processed ELSE 0 END), 0)
			) AS winding2,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_2' THEN pe.pipes_processed ELSE 0 END), 0)
			) AS coating,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'COATING_2' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_2'  THEN pe.pipes_processed ELSE 0 END), 0)
			) AS coating2,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_2'      THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING'  THEN pe.pipes_processed ELSE 0 END), 0)
			) AS curing2,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING' THEN pe.pipes_completed ELSE 0 END), 0) +
				COALESCE((SELECT SUM(tp.quantity) FROM biz_third_party_pipe_purchases tp WHERE tp.pipe_name = pc.name AND tp.id > 5), 0) -
				COALESCE((SELECT SUM(lr.quantity) FROM biz_loading_records lr WHERE lr.pipe_name = pc.name OR (pc.length_m = 5.25 AND lr.pipe_name = REPLACE(pc.name, ' 5.25m', ''))), 0)
			) AS final_testing
		FROM pipe_configs pc
		LEFT JOIN production_entries pe ON pe.pipe_config_id = pc.id
		WHERE 1=1` + filterClause + `
		GROUP BY pc.id, pc.name, pc.diameter_mm, pc.pressure_class
		ORDER BY pc.name ASC`

	var rows []AllStagesStock
	if err := s.db.Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}

	// PDI column = pipes cleared in PDI (+ third-party bought) minus loaded, i.e. what can still
	// be loaded. Informational only: NOT added to Total (they are already in Final Testing stock).
	type pdiRow struct {
		PipeName string
		PDI      int
	}
	var pdiRows []pdiRow
	s.db.Raw(`
		SELECT n.pipe_name,
			GREATEST(0,
				COALESCE((SELECT SUM(quantity) FROM biz_pdis WHERE pipe_name = n.pipe_name), 0) +
				COALESCE((SELECT SUM(quantity) FROM biz_third_party_pipe_purchases WHERE pipe_name = n.pipe_name), 0) -
				COALESCE((SELECT SUM(quantity) FROM biz_loading_records WHERE pipe_name = n.pipe_name), 0)
			) AS pdi
		FROM (
			SELECT pipe_name FROM biz_pdis
			UNION SELECT pipe_name FROM biz_third_party_pipe_purchases
		) n
	`).Scan(&pdiRows)
	pdiMap := map[string]int{}
	for _, pr := range pdiRows {
		pdiMap[pr.PipeName] = pr.PDI
	}

	result := rows[:0]
	for _, r := range rows {
		r.PDI = pdiMap[r.PipeName]
		r.Total = r.Fabrication + r.FabricationTesting + r.Moulding +
			r.Spinning + r.Demoulding + r.Curing1 + r.Winding + r.Winding2 +
			r.Coating + r.Coating2 + r.Curing2 + r.FinalTesting
		if r.Total > 0 {
			result = append(result, r)
		}
	}
	return result, nil
}

// GetIntermediateStock returns, per pipe config, WIP pipes at CURING_1, CURING_2, and FINAL_TESTING.
// Optionally filtered by entry_date range (YYYY-MM-DD strings).
func (s *ProductionOrderService) GetIntermediateStock(fromDate, toDate string) ([]IntermediateStock, error) {
	filterClause := ""
	args := []interface{}{}
	if fromDate != "" {
		filterClause += " AND pe.entry_date >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		filterClause += " AND pe.entry_date <= ?"
		args = append(args, toDate)
	}

	query := `
		SELECT
			pc.id   AS pipe_config_id,
			pc.name AS pipe_name,
			pc.diameter_mm,
			pc.pressure_class,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_1' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type IN ('WINDING','WINDING_2') THEN pe.pipes_processed ELSE 0 END), 0)
			) AS curing1,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'CURING_2' THEN pe.pipes_completed ELSE 0 END), 0) -
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING' THEN pe.pipes_processed ELSE 0 END), 0)
			) AS curing2,
			GREATEST(0,
				COALESCE(SUM(CASE WHEN pe.stage_type = 'FINAL_TESTING' THEN pe.pipes_completed ELSE 0 END), 0) +
				COALESCE((SELECT SUM(tp.quantity) FROM biz_third_party_pipe_purchases tp WHERE tp.pipe_name = pc.name AND tp.id > 5), 0) -
				COALESCE((SELECT SUM(lr.quantity) FROM biz_loading_records lr WHERE lr.pipe_name = pc.name OR (pc.length_m = 5.25 AND lr.pipe_name = REPLACE(pc.name, ' 5.25m', ''))), 0)
			) AS final_testing
		FROM pipe_configs pc
		LEFT JOIN production_entries pe ON pe.pipe_config_id = pc.id
		WHERE 1=1` + filterClause + `
		GROUP BY pc.id, pc.name, pc.diameter_mm, pc.pressure_class
		ORDER BY pc.name ASC`

	var rows []IntermediateStock
	if err := s.db.Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := rows[:0]
	for _, r := range rows {
		r.Total = r.Curing1 + r.Curing2 + r.FinalTesting
		if r.Total > 0 {
			result = append(result, r)
		}
	}
	return result, nil
}

// ── Query methods ─────────────────────────────────────────────────────────────

func (s *ProductionOrderService) GetAll(outletID, soID, pipeConfigID *int, status *string, page, size int) ([]models.ProductionOrder, int64, error) {
	q := s.db.Model(&models.ProductionOrder{})
	if outletID != nil {
		q = q.Where("outlet_id = ?", *outletID)
	}
	if soID != nil {
		q = q.Where("sales_order_id = ?", *soID)
	}
	if pipeConfigID != nil {
		q = q.Where("pipe_config_id = ?", *pipeConfigID)
	}
	if status != nil {
		q = q.Where("status = ?", *status)
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	var orders []models.ProductionOrder
	err := q.
		Preload("PipeConfig").
		Preload("SalesOrder").
		Preload("SalesOrder.Customer").
		Order("created_at DESC").
		Offset(page * size).Limit(size).
		Find(&orders).Error
	return orders, total, err
}

func (s *ProductionOrderService) GetByID(id int) (*models.ProductionOrder, error) {
	var order models.ProductionOrder
	err := s.db.
		Preload("PipeConfig").
		Preload("PipeConfig.Materials").
		Preload("PipeConfig.Materials.MaterialProduct").
		Preload("Outlet").
		Preload("SalesOrder").
		Preload("SalesOrder.Customer").
		First(&order, id).Error
	if err == gorm.ErrRecordNotFound {
		return nil, &util.ResourceNotFoundException{Message: fmt.Sprintf("Production order %d not found", id)}
	}
	return &order, err
}

// ── Mutation methods ──────────────────────────────────────────────────────────

func (s *ProductionOrderService) Create(req CreateProductionOrderRequest, userID int, createdBy string) (*models.ProductionOrder, error) {
	if req.DiameterMm <= 0 {
		return nil, &util.BusinessException{StatusCode: 400, Message: "diameterMm is required and must be > 0"}
	}
	if req.OutletID == 0 {
		return nil, &util.BusinessException{StatusCode: 400, Message: "outletId is required"}
	}
	if req.PlannedQty <= 0 {
		return nil, &util.BusinessException{StatusCode: 400, Message: "plannedQty must be > 0"}
	}

	// If pipe config provided, verify it exists and its diameter matches
	if req.PipeConfigID != nil {
		var pc models.PipeConfig
		if err := s.db.First(&pc, *req.PipeConfigID).Error; err != nil {
			return nil, &util.BusinessException{StatusCode: 400, Message: "pipeConfigId not found"}
		}
		if pc.DiameterMM != req.DiameterMm {
			return nil, &util.BusinessException{StatusCode: 400, Message: fmt.Sprintf("pipe config diameter (%dmm) does not match diameterMm (%d)", pc.DiameterMM, req.DiameterMm)}
		}
	}

	poNumber, err := util.GenerateProductionOrderNumber(s.db)
	if err != nil {
		return nil, err
	}

	order := &models.ProductionOrder{
		PONumber:        poNumber,
		SalesOrderID:    req.SalesOrderID,
		PipeConfigID:    req.PipeConfigID,
		DiameterMm:      req.DiameterMm,
		OutletID:        req.OutletID,
		PlannedQty:      req.PlannedQty,
		Status:          models.ProdOrderDraft,
		PlannedStart:    req.PlannedStart,
		PlannedEnd:      req.PlannedEnd,
		Notes:           req.Notes,
		CreatedByUserID: &userID,
		CreatedBy:       &createdBy,
		UpdatedBy:       &createdBy,
	}
	if err := s.db.Create(order).Error; err != nil {
		return nil, err
	}
	return s.GetByID(order.ID)
}

func (s *ProductionOrderService) UpdateStatus(id int, req UpdateProductionOrderStatusRequest, updatedBy string) (*models.ProductionOrder, error) {
	order, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}

	newStatus := models.ProductionOrderStatus(req.Status)
	switch newStatus {
	case models.ProdOrderDraft, models.ProdOrderPlanned, models.ProdOrderInProgress,
		models.ProdOrderOnHold, models.ProdOrderCompleted, models.ProdOrderCancelled:
	default:
		return nil, &util.BusinessException{StatusCode: 400, Message: "invalid status value"}
	}

	now := time.Now()
	if newStatus == models.ProdOrderInProgress && order.ActualStart == nil {
		order.ActualStart = &now
	}
	if newStatus == models.ProdOrderCompleted && order.ActualEnd == nil {
		order.ActualEnd = &now
	}
	if newStatus == models.ProdOrderOnHold {
		order.HoldAt = &now
		order.HoldReason = req.HoldReason
		order.HoldQtyProduced = req.HoldQtyProduced
	}
	// Resume from hold — clear hold snapshot
	if newStatus == models.ProdOrderInProgress && order.Status == models.ProdOrderOnHold {
		order.HoldAt = nil
		order.HoldReason = nil
		order.HoldQtyProduced = nil
	}
	// Early / forced completion
	if newStatus == models.ProdOrderCompleted {
		order.CompletionQty = req.CompletionQty
		order.CompletionNote = req.CompletionNote
		if req.CompletionQty != nil && order.PlannedQty > 0 && *req.CompletionQty < order.PlannedQty {
			order.IsEarlyComplete = true
		}
	}

	order.Status = newStatus
	order.UpdatedBy = &updatedBy
	if err := s.db.Save(order).Error; err != nil {
		return nil, err
	}
	return order, nil
}

func (s *ProductionOrderService) EarlyCloseSalesOrder(soID int, req EarlyCloseSORequest, updatedBy string) error {
	for _, item := range req.Items {
		qty := item.CompletionQty
		note := req.Note
		updateReq := UpdateProductionOrderStatusRequest{
			Status:         string(models.ProdOrderCompleted),
			CompletionQty:  &qty,
			CompletionNote: &note,
		}
		if _, err := s.UpdateStatus(item.ProductionOrderID, updateReq, updatedBy); err != nil {
			return err
		}
	}
	now := time.Now()
	if err := s.db.Model(&models.SalesOrder{}).Where("id = ?", soID).Updates(map[string]interface{}{
		"early_close_note": req.Note,
		"early_closed_at":  now,
		"updated_by":       updatedBy,
	}).Error; err != nil {
		return err
	}
	return nil
}

func (s *ProductionOrderService) GetProgress(id int) (*ProductionProgress, error) {
	order, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}

	var entries []models.ProductionEntry
	s.db.Where("production_order_id = ?", id).Find(&entries)

	// Aggregate per stage
	stageMap := make(map[models.ProdStageType]*StageProgress)
	for _, stage := range models.StageSequence {
		stageMap[stage] = &StageProgress{StageType: stage}
	}
	for _, e := range entries {
		sp := stageMap[e.StageType]
		sp.PipesProcessed += e.PipesProcessed
		sp.PipesCompleted += e.PipesCompleted
		sp.PipesRejected += e.PipesRejected
		sp.EntryCount++
	}

	stages := make([]StageProgress, 0, len(models.StageSequence))
	for _, stage := range models.StageSequence {
		stages = append(stages, *stageMap[stage])
	}

	return &ProductionProgress{
		ProductionOrderID: id,
		PlannedQty:        order.PlannedQty,
		Stages:            stages,
	}, nil
}
