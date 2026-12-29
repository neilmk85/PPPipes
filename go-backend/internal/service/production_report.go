package service

import (
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type ProductionReportService struct {
	db *gorm.DB
}

func NewProductionReportService(db *gorm.DB) *ProductionReportService {
	return &ProductionReportService{db: db}
}

// ── Stage Summary ─────────────────────────────────────────────────────────────
// Returns per-order, per-stage production counts, optionally filtered by date range.

type StageSummaryRow struct {
	PONumber       string `gorm:"column:po_number"       json:"poNumber"`
	PipeConfig     string `gorm:"column:pipe_config"     json:"pipeConfig"`
	DiameterMM     int    `gorm:"column:diameter_mm"     json:"diameterMm"`
	PressureClass  string `gorm:"column:pressure_class"  json:"pressureClass"`
	StageType      string `gorm:"column:stage_type"      json:"stageType"`
	PipesProcessed int    `gorm:"column:pipes_processed" json:"pipesProcessed"`
	PipesCompleted int    `gorm:"column:pipes_completed" json:"pipesCompleted"`
	PipesRejected  int    `gorm:"column:pipes_rejected"  json:"pipesRejected"`
	EntryCount     int    `gorm:"column:entry_count"     json:"entryCount"`
}

func (s *ProductionReportService) GetStageSummary(fromDate, toDate string, outletID *int) ([]StageSummaryRow, error) {
	query := `
		SELECT
			po.po_number,
			pc.name            AS pipe_config,
			pc.diameter_mm,
			pc.pressure_class,
			pe.stage_type,
			SUM(pe.pipes_processed)  AS pipes_processed,
			SUM(pe.pipes_completed)  AS pipes_completed,
			SUM(pe.pipes_rejected)   AS pipes_rejected,
			COUNT(pe.id)             AS entry_count
		FROM production_entries pe
		JOIN production_orders po  ON po.id = pe.production_order_id
		JOIN pipe_configs pc       ON pc.id = pe.pipe_config_id
		WHERE 1=1`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(pe.entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(pe.entry_date) <= ?"
		args = append(args, toDate)
	}
	if outletID != nil {
		query += " AND pe.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += `
		GROUP BY po.po_number, pc.name, pc.diameter_mm, pc.pressure_class, pe.stage_type
		ORDER BY po.po_number, pe.stage_type`

	var rows []StageSummaryRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Cost Summary ──────────────────────────────────────────────────────────────
// Returns per-order cost totals from cost_sheets.

type CostSummaryRow struct {
	PONumber        string          `gorm:"column:po_number"         json:"poNumber"`
	PipeConfig      string          `gorm:"column:pipe_config"       json:"pipeConfig"`
	DiameterMM      int             `gorm:"column:diameter_mm"       json:"diameterMm"`
	PressureClass   string          `gorm:"column:pressure_class"    json:"pressureClass"`
	Status          string          `gorm:"column:status"            json:"status"`
	PlannedQty      int             `gorm:"column:planned_qty"       json:"plannedQty"`
	FinalCompleted  int             `gorm:"column:final_completed"   json:"finalCompleted"`
	MaterialCost    decimal.Decimal `gorm:"column:material_cost"     json:"materialCost"`
	MachineCost     decimal.Decimal `gorm:"column:machine_cost"      json:"machineCost"`
	OverheadCost    decimal.Decimal `gorm:"column:overhead_cost"     json:"overheadCost"`
	TotalCost       decimal.Decimal `gorm:"column:total_cost"        json:"totalCost"`
	CostPerPipe     decimal.Decimal `gorm:"column:cost_per_pipe"     json:"costPerPipe"`
}

func (s *ProductionReportService) GetCostSummary(fromDate, toDate string, outletID *int) ([]CostSummaryRow, error) {
	query := `
		SELECT
			po.po_number,
			pc.name            AS pipe_config,
			pc.diameter_mm,
			pc.pressure_class,
			po.status,
			po.planned_qty,
			COALESCE(cs.final_testing_completed, 0) AS final_completed,
			COALESCE(cs.material_cost,  0)          AS material_cost,
			COALESCE(cs.machine_cost,   0)           AS machine_cost,
			COALESCE(cs.overhead_cost,  0)          AS overhead_cost,
			COALESCE(cs.total_cost,     0)           AS total_cost,
			COALESCE(cs.cost_per_pipe,  0)          AS cost_per_pipe
		FROM production_orders po
		JOIN pipe_configs pc  ON pc.id  = po.pipe_config_id
		LEFT JOIN cost_sheets cs ON cs.production_order_id = po.id
		WHERE 1=1`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(po.created_at) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(po.created_at) <= ?"
		args = append(args, toDate)
	}
	if outletID != nil {
		query += " AND po.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += " ORDER BY po.created_at DESC"

	var rows []CostSummaryRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Material Consumption ──────────────────────────────────────────────────────
// Returns total raw material consumed per product, optionally filtered.

type MaterialConsumptionRow struct {
	MaterialName string          `gorm:"column:material_name" json:"materialName"`
	StageType    string          `gorm:"column:stage_type"    json:"stageType"`
	UOM          string          `gorm:"column:uom"           json:"uom"`
	TotalQty     decimal.Decimal `gorm:"column:total_qty"     json:"totalQty"`
	TotalCost    decimal.Decimal `gorm:"column:total_cost"    json:"totalCost"`
	EntryCount   int             `gorm:"column:entry_count"   json:"entryCount"`
}

func (s *ProductionReportService) GetMaterialConsumption(fromDate, toDate string, outletID *int) ([]MaterialConsumptionRow, error) {
	query := `
		SELECT
			p.name             AS material_name,
			pe.stage_type,
			mc.uom,
			SUM(mc.consumed_qty) AS total_qty,
			SUM(mc.total_cost)   AS total_cost,
			COUNT(mc.id)         AS entry_count
		FROM material_consumptions mc
		JOIN products p              ON p.id  = mc.material_product_id
		JOIN production_entries pe   ON pe.id = mc.production_entry_id
		WHERE 1=1`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(pe.entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(pe.entry_date) <= ?"
		args = append(args, toDate)
	}
	if outletID != nil {
		query += " AND mc.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += `
		GROUP BY p.name, pe.stage_type, mc.uom
		ORDER BY p.name, pe.stage_type`

	var rows []MaterialConsumptionRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Material Consumption By Pipe ─────────────────────────────────────────────
// Returns per-pipe-type breakdown for a specific material.

type MaterialByPipeRow struct {
	PipeName       string          `gorm:"column:pipe_name"        json:"pipeName"`
	PipesProduced  int             `gorm:"column:pipes_produced"   json:"pipesProduced"`
	ConsumedQty    decimal.Decimal `gorm:"column:consumed_qty"     json:"consumedQty"`
	UOM            string          `gorm:"column:uom"              json:"uom"`
	QtyPerPipe     decimal.Decimal `gorm:"column:qty_per_pipe"     json:"qtyPerPipe"`
	TotalCost      decimal.Decimal `gorm:"column:total_cost"       json:"totalCost"`
}

func (s *ProductionReportService) GetMaterialConsumptionByPipe(materialName, fromDate, toDate string) ([]MaterialByPipeRow, error) {
	query := `
		SELECT
			pc.name                              AS pipe_name,
			SUM(pe.pipes_completed)              AS pipes_produced,
			SUM(mc.consumed_qty)                 AS consumed_qty,
			mc.uom                               AS uom,
			ROUND(SUM(mc.consumed_qty) / NULLIF(SUM(pe.pipes_completed), 0), 4) AS qty_per_pipe,
			SUM(mc.total_cost)                   AS total_cost
		FROM material_consumptions mc
		JOIN products p            ON p.id  = mc.material_product_id
		JOIN production_entries pe ON pe.id = mc.production_entry_id
		JOIN pipe_configs pc       ON pc.id = pe.pipe_config_id
		WHERE p.name = ?`

	args := []interface{}{materialName}
	if fromDate != "" {
		query += " AND DATE(pe.entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(pe.entry_date) <= ?"
		args = append(args, toDate)
	}
	query += " GROUP BY pc.name, mc.uom ORDER BY consumed_qty DESC"

	var rows []MaterialByPipeRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Machine Utilization ───────────────────────────────────────────────────────
// Returns per-machine entry counts and pipes completed.

type MachineUtilizationRow struct {
	MachineCode    string          `gorm:"column:machine_code"    json:"machineCode"`
	MachineName    string          `gorm:"column:machine_name"    json:"machineName"`
	MachineType    string          `gorm:"column:machine_type"    json:"machineType"`
	StageType      string          `gorm:"column:stage_type"      json:"stageType"`
	EntryCount     int             `gorm:"column:entry_count"     json:"entryCount"`
	PipesCompleted int             `gorm:"column:pipes_completed" json:"pipesCompleted"`
	TotalHours     decimal.Decimal `gorm:"column:total_hours"     json:"totalHours"`
	MachineCost    decimal.Decimal `gorm:"column:machine_cost"    json:"machineCost"`
}

func (s *ProductionReportService) GetMachineUtilization(fromDate, toDate string, outletID *int) ([]MachineUtilizationRow, error) {
	query := `
		SELECT
			m.machine_code,
			m.name             AS machine_name,
			m.machine_type,
			pe.stage_type,
			COUNT(pe.id)            AS entry_count,
			SUM(pe.pipes_completed) AS pipes_completed,
			0                       AS total_hours,
			0                       AS machine_cost
		FROM production_entries pe
		JOIN production_machines m ON m.id = pe.machine_id
		WHERE 1=1`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(pe.entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(pe.entry_date) <= ?"
		args = append(args, toDate)
	}
	if outletID != nil {
		query += " AND pe.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += `
		GROUP BY m.machine_code, m.name, m.machine_type, pe.stage_type
		ORDER BY m.machine_code, pe.stage_type`

	var rows []MachineUtilizationRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Contractor Cost Report ────────────────────────────────────────────────────
// Returns fabrication and coating contractor costs per production order.

type ContractorCostRow struct {
	PONumber            string          `gorm:"column:po_number"             json:"poNumber"`
	PipeConfig          string          `gorm:"column:pipe_config"           json:"pipeConfig"`
	DiameterMM          int             `gorm:"column:diameter_mm"           json:"diameterMm"`
	PressureClass       string          `gorm:"column:pressure_class"        json:"pressureClass"`
	FabPipesCompleted   int             `gorm:"column:fab_pipes_completed"   json:"fabPipesCompleted"`
	FabKgPerPipe        decimal.Decimal `gorm:"column:fab_kg_per_pipe"       json:"fabKgPerPipe"`
	FabRateKg           decimal.Decimal `gorm:"column:fab_rate_kg"           json:"fabRateKg"`
	FabCost             decimal.Decimal `gorm:"column:fab_cost"              json:"fabCost"`
	CoatPipesCompleted  int             `gorm:"column:coat_pipes_completed"  json:"coatPipesCompleted"`
	CoatRatePerPipe     decimal.Decimal `gorm:"column:coat_rate_per_pipe"    json:"coatRatePerPipe"`
	CoatCost            decimal.Decimal `gorm:"column:coat_cost"             json:"coatCost"`
	TotalContractorCost decimal.Decimal `gorm:"column:total_contractor_cost" json:"totalContractorCost"`
}

func (s *ProductionReportService) GetContractorCostReport(fromDate, toDate string, outletID *int) ([]ContractorCostRow, error) {
	query := `
		SELECT
			po.po_number,
			pc.name                                           AS pipe_config,
			pc.diameter_mm,
			pc.pressure_class,
			COALESCE(fab.pipes_completed, 0)                                   AS fab_pipes_completed,
			COALESCE(fab_kg.kg_per_pipe, 0)                                    AS fab_kg_per_pipe,
			COALESCE(NULLIF(rc.fabrication_rate_kg, ''), '0')                  AS fab_rate_kg,
			COALESCE(fab.pipes_completed, 0)
				* COALESCE(fab_kg.kg_per_pipe, 0)
				* COALESCE(NULLIF(rc.fabrication_rate_kg, ''), '0')            AS fab_cost,
			COALESCE(coat.pipes_completed, 0)                                  AS coat_pipes_completed,
			COALESCE(ccr.rate_per_pipe, 0)                                     AS coat_rate_per_pipe,
			COALESCE(coat.pipes_completed, 0)
				* COALESCE(ccr.rate_per_pipe, 0)                               AS coat_cost,
			COALESCE(fab.pipes_completed, 0)
				* COALESCE(fab_kg.kg_per_pipe, 0)
				* COALESCE(NULLIF(rc.fabrication_rate_kg, ''), '0')
			+ COALESCE(coat.pipes_completed, 0)
				* COALESCE(ccr.rate_per_pipe, 0)                               AS total_contractor_cost
		FROM production_orders po
		JOIN pipe_configs pc ON pc.id = po.pipe_config_id
		LEFT JOIN (
			SELECT production_order_id, SUM(pipes_completed) AS pipes_completed
			FROM production_entries
			WHERE stage_type = 'FABRICATION'`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(entry_date) <= ?"
		args = append(args, toDate)
	}
	query += `
			GROUP BY production_order_id
		) fab ON fab.production_order_id = po.id
		LEFT JOIN (
			SELECT production_order_id, SUM(pipes_completed) AS pipes_completed
			FROM production_entries
			WHERE stage_type IN ('COATING', 'COATING_2')`
	if fromDate != "" {
		query += " AND DATE(entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(entry_date) <= ?"
		args = append(args, toDate)
	}
	query += `
			GROUP BY production_order_id
		) coat ON coat.production_order_id = po.id
		LEFT JOIN (
			SELECT pipe_config_id, SUM(quantity_per_pipe) AS kg_per_pipe
			FROM pipe_config_materials
			WHERE stage_type = 'FABRICATION'
			GROUP BY pipe_config_id
		) fab_kg ON fab_kg.pipe_config_id = po.pipe_config_id
		LEFT JOIN biz_rate_config rc ON rc.id = 1
		LEFT JOIN coating_contractor_rates ccr ON ccr.diameter_mm = pc.diameter_mm
		WHERE 1=1`

	if outletID != nil {
		query += " AND po.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += " ORDER BY po.created_at DESC"

	var rows []ContractorCostRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Spinning Bed Cost Report ──────────────────────────────────────────────────
// Returns spinning contractor cost per production order, inferred from the
// spinning bed_type entry for the same order.

type SpinningCostRow struct {
	PONumber           string          `gorm:"column:po_number"            json:"poNumber"`
	PipeConfig         string          `gorm:"column:pipe_config"          json:"pipeConfig"`
	DiameterMM         int             `gorm:"column:diameter_mm"          json:"diameterMm"`
	PressureClass      string          `gorm:"column:pressure_class"       json:"pressureClass"`
	BedSize            string          `gorm:"column:bed_size"             json:"bedSize"`
	SpinPipesCompleted int             `gorm:"column:spin_pipes_completed" json:"spinPipesCompleted"`
	RatePerPipe        decimal.Decimal `gorm:"column:rate_per_pipe"        json:"ratePerPipe"`
	SpinCost           decimal.Decimal `gorm:"column:spin_cost"            json:"spinCost"`
}

func (s *ProductionReportService) GetSpinningCostReport(fromDate, toDate string, outletID *int) ([]SpinningCostRow, error) {
	query := `
		SELECT
			po.po_number,
			pc.name                                      AS pipe_config,
			pc.diameter_mm,
			pc.pressure_class,
			COALESCE(dem.bed_type, 'UNKNOWN')            AS bed_size,
			COALESCE(spin.pipes_completed, 0)            AS spin_pipes_completed,
			COALESCE(sbr.rate_per_pipe, 0)               AS rate_per_pipe,
			COALESCE(spin.pipes_completed, 0)
				* COALESCE(sbr.rate_per_pipe, 0)         AS spin_cost
		FROM production_orders po
		JOIN pipe_configs pc ON pc.id = po.pipe_config_id
		LEFT JOIN (
			SELECT production_order_id, SUM(pipes_completed) AS pipes_completed
			FROM production_entries
			WHERE stage_type = 'SPINNING'`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(entry_date) <= ?"
		args = append(args, toDate)
	}
	query += `
			GROUP BY production_order_id
		) spin ON spin.production_order_id = po.id
		LEFT JOIN (
			SELECT production_order_id, bed_type
			FROM production_entries
			WHERE stage_type = 'SPINNING' AND bed_type IS NOT NULL
			GROUP BY production_order_id, bed_type
		) dem ON dem.production_order_id = po.id
		LEFT JOIN spinning_bed_rates sbr
			ON sbr.bed_size    = COALESCE(dem.bed_type, 'UNKNOWN')
			AND sbr.diameter_mm = pc.diameter_mm
		WHERE COALESCE(spin.pipes_completed, 0) > 0`

	if outletID != nil {
		query += " AND po.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += " ORDER BY po.created_at DESC"

	var rows []SpinningCostRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Spinning Entries Report ───────────────────────────────────────────────────
// Returns individual spinning entries with entry_date so the caller can assign
// each to a contractor based on contractor_process_assignments.

type SpinningEntryRow struct {
	EntryDate          string          `gorm:"column:entry_date"           json:"entryDate"`
	BedSize            string          `gorm:"column:bed_size"             json:"bedSize"`
	PipeConfig         string          `gorm:"column:pipe_config"          json:"pipeConfig"`
	DiameterMM         int             `gorm:"column:diameter_mm"          json:"diameterMm"`
	PressureClass      string          `gorm:"column:pressure_class"       json:"pressureClass"`
	PipesCompleted     int             `gorm:"column:pipes_completed"      json:"pipesCompleted"`
	RatePerPipe        decimal.Decimal `gorm:"column:rate_per_pipe"        json:"ratePerPipe"`
	SpinCost           decimal.Decimal `gorm:"column:spin_cost"            json:"spinCost"`
}

func (s *ProductionReportService) GetSpinningEntries(fromDate, toDate string, outletID *int) ([]SpinningEntryRow, error) {
	query := `
		SELECT
			DATE(pe.entry_date)                              AS entry_date,
			COALESCE(pe.bed_type, 'UNKNOWN')                 AS bed_size,
			pc.name                                          AS pipe_config,
			pc.diameter_mm,
			pc.pressure_class,
			SUM(pe.pipes_completed)                          AS pipes_completed,
			COALESCE(sbr.rate_per_pipe, 0)                   AS rate_per_pipe,
			SUM(pe.pipes_completed) * COALESCE(sbr.rate_per_pipe, 0) AS spin_cost
		FROM production_entries pe
		JOIN production_orders po ON po.id = pe.production_order_id
		JOIN pipe_configs pc ON pc.id = po.pipe_config_id
		LEFT JOIN spinning_bed_rates sbr
			ON sbr.bed_size = COALESCE(pe.bed_type, 'UNKNOWN')
			AND sbr.diameter_mm = pc.diameter_mm
		WHERE pe.stage_type = 'SPINNING'
		  AND pe.pipes_completed > 0`

	args := []interface{}{}
	if fromDate != "" {
		query += " AND DATE(pe.entry_date) >= ?"
		args = append(args, fromDate)
	}
	if toDate != "" {
		query += " AND DATE(pe.entry_date) <= ?"
		args = append(args, toDate)
	}
	if outletID != nil {
		query += " AND po.outlet_id = ?"
		args = append(args, *outletID)
	}
	query += `
		GROUP BY DATE(pe.entry_date), pe.bed_type, pc.id
		ORDER BY pe.bed_type ASC, DATE(pe.entry_date) ASC`

	var rows []SpinningEntryRow
	err := s.db.Raw(query, args...).Scan(&rows).Error
	return rows, err
}

// ── Stage-Wise Inventory ──────────────────────────────────────────────────────
// Returns pipes_completed per pipe config per stage, aggregated across all POs.

type StageWiseInventoryRow struct {
	PipeConfigID  int    `gorm:"column:pipe_config_id"  json:"pipeConfigId"`
	PipeConfig    string `gorm:"column:pipe_config"     json:"pipeConfig"`
	DiameterMM    int    `gorm:"column:diameter_mm"     json:"diameterMm"`
	PressureClass string `gorm:"column:pressure_class"  json:"pressureClass"`
	StageType     string `gorm:"column:stage_type"      json:"stageType"`
	PipesCompleted int   `gorm:"column:pipes_completed" json:"pipesCompleted"`
}

func (s *ProductionReportService) GetStageWiseInventory(fromDate, toDate string, outletID *int) ([]StageWiseInventoryRow, error) {
	// Build per-filter clause shared by both subqueries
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
	if outletID != nil {
		filterClause += " AND po.outlet_id = ?"
		args = append(args, *outletID)
	}

	// To show pipes currently sitting at each stage we need:
	//   stock = SUM(pipes_completed at this stage) - SUM(pipes_processed at all downstream stages)
	// Non-linear routing:
	//   CURING_1  is drained by both WINDING and WINDING_2
	//   COATING   is drained by CURING_2 (direct path)
	//   COATING_2 is drained by CURING_2 (secondary path)
	// The nxt subquery maps each entry to the source stage it drains, then aggregates.
	argsDouble := append(append(args, args...), args...) // args applied to curr, nxt primary, nxt union-all
	query := `
		SELECT
			pc.id   AS pipe_config_id,
			pc.name AS pipe_config,
			pc.diameter_mm,
			pc.pressure_class,
			curr.stage_type,
			GREATEST(0, curr.completed - COALESCE(nxt.processed, 0)) AS pipes_completed
		FROM (
			SELECT pe.pipe_config_id, pe.stage_type, SUM(pe.pipes_completed) AS completed
			FROM production_entries pe
			WHERE 1=1` + filterClause + `
			GROUP BY pe.pipe_config_id, pe.stage_type
		) curr
		LEFT JOIN (
			SELECT pipe_config_id, drains_from, SUM(pipes_processed) AS processed
			FROM (
				SELECT pe.pipe_config_id, pe.pipes_processed,
					CASE pe.stage_type
						WHEN 'FABRICATION_TESTING' THEN 'FABRICATION'
						WHEN 'MOULDING'            THEN 'FABRICATION_TESTING'
						WHEN 'SPINNING'            THEN 'MOULDING'
						WHEN 'DEMOULDING'          THEN 'SPINNING'
						WHEN 'CURING_1'            THEN 'DEMOULDING'
						WHEN 'WINDING'             THEN 'CURING_1'
						WHEN 'WINDING_2'           THEN 'CURING_1'
						WHEN 'COATING'             THEN 'WINDING'
						WHEN 'COATING_2'           THEN 'WINDING_2'
						WHEN 'CURING_2'            THEN 'COATING'
						WHEN 'FINAL_TESTING'       THEN 'CURING_2'
						ELSE NULL
					END AS drains_from
				FROM production_entries pe
				WHERE 1=1` + filterClause + `
				UNION ALL
				SELECT pe.pipe_config_id, pe.pipes_processed, 'COATING_2' AS drains_from
				FROM production_entries pe
				WHERE pe.stage_type = 'CURING_2'` + filterClause + `
			) mapped
			WHERE drains_from IS NOT NULL
			GROUP BY pipe_config_id, drains_from
		) nxt ON nxt.pipe_config_id = curr.pipe_config_id AND nxt.drains_from = curr.stage_type
		JOIN pipe_configs pc ON pc.id = curr.pipe_config_id
		WHERE pc.is_active = true
		HAVING pipes_completed > 0
		ORDER BY pc.diameter_mm, pc.pressure_class, curr.stage_type`

	var rows []StageWiseInventoryRow
	if err := s.db.Raw(query, argsDouble...).Scan(&rows).Error; err != nil {
		return nil, err
	}

	return rows, nil
}


// ── Contractor report, date-wise ──────────────────────────────────────────────
// One row per entry date, contractor and pipe type: fabrication (kg x rate),
// spinning (bed rate per pipe) and coating (rate per pipe by diameter).

type ContractorDatewiseRow struct {
	Date       string          `gorm:"column:entry_date"  json:"date"`
	Contractor string          `gorm:"column:contractor"  json:"contractor"`
	PipeConfig string          `gorm:"column:pipe_config" json:"pipeConfig"`
	DiameterMM int             `gorm:"column:diameter_mm" json:"diameterMm"`
	BedType    string          `gorm:"column:bed_type"    json:"bedType"`
	Pipes      int             `gorm:"column:pipes"       json:"pipes"`
	KgPerPipe  decimal.Decimal `gorm:"column:kg_per_pipe" json:"kgPerPipe"`
	Rate       decimal.Decimal `gorm:"column:rate"        json:"rate"`
	Amount     decimal.Decimal `gorm:"column:amount"      json:"amount"`
	Name       string          `gorm:"column:contractor_name" json:"contractorName"`
}

func (s *ProductionReportService) GetContractorDatewise(fromDate, toDate string) ([]ContractorDatewiseRow, error) {
	dateSQL := ""
	var dArgs []interface{}
	if fromDate != "" {
		dateSQL += " AND DATE(pe.entry_date) >= ?"
		dArgs = append(dArgs, fromDate)
	}
	if toDate != "" {
		dateSQL += " AND DATE(pe.entry_date) <= ?"
		dArgs = append(dArgs, toDate)
	}

	fab := `
		SELECT DATE_FORMAT(pe.entry_date,'%Y-%m-%d') AS entry_date, 'FABRICATION' AS contractor,
			pc.name AS pipe_config, pc.diameter_mm, '' AS bed_type,
			SUM(pe.pipes_completed) AS pipes,
			COALESCE(MAX(fk.kg_per_pipe),0) AS kg_per_pipe,
			COALESCE(MAX(CAST(NULLIF(rc.fabrication_rate_kg,'') AS DECIMAL(12,4))),0) AS rate,
			SUM(pe.pipes_completed) * COALESCE(MAX(fk.kg_per_pipe),0)
				* COALESCE(MAX(CAST(NULLIF(rc.fabrication_rate_kg,'') AS DECIMAL(12,4))),0) AS amount,
			COALESCE((SELECT c.name FROM contractor_process_assignments a JOIN contractors c ON c.id = a.contractor_id WHERE a.process_type = 'FABRICATION' AND DATE(a.commenced_at) <= pe.entry_date ORDER BY a.commenced_at DESC LIMIT 1), '') AS contractor_name
		FROM production_entries pe
		JOIN pipe_configs pc ON pc.id = pe.pipe_config_id
		LEFT JOIN (SELECT pipe_config_id, SUM(quantity_per_pipe) AS kg_per_pipe
			FROM pipe_config_materials WHERE stage_type='FABRICATION' GROUP BY pipe_config_id) fk
			ON fk.pipe_config_id = pe.pipe_config_id
		LEFT JOIN biz_rate_config rc ON rc.id = 1
		WHERE pe.stage_type='FABRICATION'` + dateSQL + `
		GROUP BY pe.entry_date, pc.id, pc.name, pc.diameter_mm`

	spin := `
		SELECT DATE_FORMAT(pe.entry_date,'%Y-%m-%d') AS entry_date, 'SPINNING' AS contractor,
			pc.name AS pipe_config, pc.diameter_mm, COALESCE(pe.bed_type,'') AS bed_type,
			SUM(pe.pipes_completed) AS pipes, 0 AS kg_per_pipe,
			COALESCE(MAX(sbr.rate_per_pipe),0) AS rate,
			SUM(pe.pipes_completed) * COALESCE(MAX(sbr.rate_per_pipe),0) AS amount,
			COALESCE((SELECT c.name FROM contractor_process_assignments a JOIN contractors c ON c.id = a.contractor_id WHERE a.process_type = CONCAT('SPINNING_', pe.bed_type) AND DATE(a.commenced_at) <= pe.entry_date ORDER BY a.commenced_at DESC LIMIT 1), '') AS contractor_name
		FROM production_entries pe
		JOIN pipe_configs pc ON pc.id = pe.pipe_config_id
		LEFT JOIN spinning_bed_rates sbr ON sbr.bed_size = pe.bed_type AND sbr.diameter_mm = pc.diameter_mm
		WHERE pe.stage_type='SPINNING'` + dateSQL + `
		GROUP BY pe.entry_date, pc.id, pc.name, pc.diameter_mm, pe.bed_type`

	coat := `
		SELECT DATE_FORMAT(pe.entry_date,'%Y-%m-%d') AS entry_date, 'COATING' AS contractor,
			pc.name AS pipe_config, pc.diameter_mm, '' AS bed_type,
			SUM(pe.pipes_completed) AS pipes, 0 AS kg_per_pipe,
			COALESCE(MAX(ccr.rate_per_pipe),0) AS rate,
			SUM(pe.pipes_completed) * COALESCE(MAX(ccr.rate_per_pipe),0) AS amount,
			COALESCE((SELECT c.name FROM contractor_process_assignments a JOIN contractors c ON c.id = a.contractor_id WHERE a.process_type = 'COATING' AND DATE(a.commenced_at) <= pe.entry_date ORDER BY a.commenced_at DESC LIMIT 1), '') AS contractor_name
		FROM production_entries pe
		JOIN pipe_configs pc ON pc.id = pe.pipe_config_id
		LEFT JOIN coating_contractor_rates ccr ON ccr.diameter_mm = pc.diameter_mm
		WHERE pe.stage_type IN ('COATING','COATING_2')` + dateSQL + `
		GROUP BY pe.entry_date, pc.id, pc.name, pc.diameter_mm`

	q := "SELECT * FROM (" + fab + " UNION ALL " + spin + " UNION ALL " + coat + ") x WHERE pipes > 0 ORDER BY entry_date DESC, contractor, pipe_config"
	args := append(append(append([]interface{}{}, dArgs...), dArgs...), dArgs...)
	var rows []ContractorDatewiseRow
	err := s.db.Raw(q, args...).Scan(&rows).Error
	return rows, err
}
