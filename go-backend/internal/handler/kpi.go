package handler

import (
	"net/http"
	"time"

	"github.com/nilesh/pos-backend/internal/service"
	"github.com/nilesh/pos-backend/internal/util"
	"gorm.io/gorm"
)

// KPIHandler serves the management KPI dashboard.
type KPIHandler struct {
	db      *gorm.DB
	prodSvc *service.ProductionOrderService
}

func NewKPIHandler(db *gorm.DB, prodSvc *service.ProductionOrderService) *KPIHandler {
	return &KPIHandler{db: db, prodSvc: prodSvc}
}

type kpiStage struct {
	Stage     string `json:"stage"`
	Completed int64  `json:"completed"`
	Processed int64  `json:"processed"`
	Rejected  int64  `json:"rejected"`
}
type kpiDay struct {
	Date         string `json:"date"`
	Fabrication  int64  `json:"fabrication"`
	FinalTesting int64  `json:"finalTesting"`
	Loaded       int64  `json:"loaded"`
}
type kpiOrder struct {
	PONumber   string  `json:"poNumber"`
	DiameterMm int     `json:"diameterMm"`
	Status     string  `json:"status"`
	Planned    int64   `json:"planned"`
	Produced   int64   `json:"produced"`
	EndDate    *string `json:"endDate"`
}
type kpiCustomer struct {
	Name string `json:"name"`
	Qty  int64  `json:"qty"`
}
type kpiLow struct {
	Name    string  `json:"name"`
	OnHand  float64 `json:"onHand"`
	Reorder int64   `json:"reorder"`
}

// GET /api/kpi/dashboard?from=YYYY-MM-DD&to=YYYY-MM-DD
func (h *KPIHandler) Dashboard(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
	if from == "" || to == "" {
		from = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).Format("2006-01-02")
		to = now.Format("2006-01-02")
	}
	f, err1 := time.Parse("2006-01-02", from)
	t, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil || t.Before(f) {
		util.SendError(w, http.StatusBadRequest, "invalid date range")
		return
	}
	days := int(t.Sub(f).Hours()/24) + 1
	pTo := f.AddDate(0, 0, -1)
	pFrom := pTo.AddDate(0, 0, -(days - 1))
	pf, pt := pFrom.Format("2006-01-02"), pTo.Format("2006-01-02")
	db := h.db

	out := map[string]interface{}{
		"from": from, "to": to, "days": days, "prevFrom": pf, "prevTo": pt,
	}

	// ---------------- PRODUCTION ----------------
	var stages []kpiStage
	db.Raw(`SELECT stage_type AS stage, COALESCE(SUM(pipes_completed),0) AS completed,
		COALESCE(SUM(pipes_processed),0) AS processed, COALESCE(SUM(pipes_rejected),0) AS rejected
		FROM production_entries WHERE entry_date BETWEEN ? AND ? GROUP BY stage_type`, from, to).Scan(&stages)
	var prevFT, prevFab int64
	db.Raw(`SELECT COALESCE(SUM(pipes_completed),0) FROM production_entries WHERE stage_type='FINAL_TESTING' AND entry_date BETWEEN ? AND ?`, pf, pt).Scan(&prevFT)
	db.Raw(`SELECT COALESCE(SUM(pipes_completed),0) FROM production_entries WHERE stage_type='FABRICATION' AND entry_date BETWEEN ? AND ?`, pf, pt).Scan(&prevFab)

	// daily series (capped to the last 62 days of the range)
	seriesFrom := f
	if days > 62 {
		seriesFrom = t.AddDate(0, 0, -61)
	}
	sf := seriesFrom.Format("2006-01-02")
	type dayRow struct {
		D string
		N int64
	}
	byDay := map[string]*kpiDay{}
	for d := seriesFrom; !d.After(t); d = d.AddDate(0, 0, 1) {
		k := d.Format("2006-01-02")
		byDay[k] = &kpiDay{Date: k}
	}
	var rows []dayRow
	db.Raw(`SELECT DATE_FORMAT(entry_date,'%Y-%m-%d') AS d, SUM(pipes_completed) AS n FROM production_entries
		WHERE stage_type='FABRICATION' AND entry_date BETWEEN ? AND ? GROUP BY entry_date`, sf, to).Scan(&rows)
	for _, x := range rows {
		if v, ok := byDay[x.D]; ok {
			v.Fabrication = x.N
		}
	}
	rows = nil
	db.Raw(`SELECT DATE_FORMAT(entry_date,'%Y-%m-%d') AS d, SUM(pipes_completed) AS n FROM production_entries
		WHERE stage_type='FINAL_TESTING' AND entry_date BETWEEN ? AND ? GROUP BY entry_date`, sf, to).Scan(&rows)
	for _, x := range rows {
		if v, ok := byDay[x.D]; ok {
			v.FinalTesting = x.N
		}
	}
	rows = nil
	db.Raw(`SELECT DATE_FORMAT(date,'%Y-%m-%d') AS d, SUM(quantity) AS n FROM biz_loading_records
		WHERE date BETWEEN ? AND ? GROUP BY date`, sf, to).Scan(&rows)
	for _, x := range rows {
		if v, ok := byDay[x.D]; ok {
			v.Loaded = x.N
		}
	}
	series := []kpiDay{}
	for d := seriesFrom; !d.After(t); d = d.AddDate(0, 0, 1) {
		series = append(series, *byDay[d.Format("2006-01-02")])
	}

	var orders []kpiOrder
	db.Raw(`SELECT po.po_number AS po_number, po.diameter_mm AS diameter_mm, po.status AS status, po.planned_qty AS planned,
		COALESCE((SELECT SUM(pe.pipes_completed) FROM production_entries pe WHERE pe.production_order_id=po.id AND pe.stage_type='FINAL_TESTING'),0) AS produced,
		DATE_FORMAT(po.planned_end_date,'%Y-%m-%d') AS end_date
		FROM production_orders po WHERE po.status IN ('PLANNED','IN_PROGRESS')
		ORDER BY po.planned_end_date IS NULL, po.planned_end_date LIMIT 10`).Scan(&orders)
	var openOrders, openPlanned, openProduced int64
	db.Raw(`SELECT COUNT(*), COALESCE(SUM(planned_qty),0) FROM production_orders WHERE status IN ('PLANNED','IN_PROGRESS')`).Row().Scan(&openOrders, &openPlanned)
	db.Raw(`SELECT COALESCE(SUM(pe.pipes_completed),0) FROM production_entries pe JOIN production_orders po ON po.id=pe.production_order_id
		WHERE pe.stage_type='FINAL_TESTING' AND po.status IN ('PLANNED','IN_PROGRESS')`).Scan(&openProduced)

	// stock at each stage right now
	wip, finished := 0, 0
	if st, err := h.prodSvc.GetAllStagesStock("", ""); err == nil {
		for _, s := range st {
			wip += s.Fabrication + s.FabricationTesting + s.Moulding + s.Spinning + s.Demoulding + s.Curing1 + s.Winding + s.Winding2 + s.Coating + s.Coating2 + s.Curing2
			finished += s.FinalTesting + s.PDI
		}
	}
	out["production"] = map[string]interface{}{
		"stages": stages, "prevFinalTesting": prevFT, "prevFabrication": prevFab, "series": series,
		"orders": orders, "openOrders": openOrders, "openPlanned": openPlanned, "openProduced": openProduced,
		"wipPipes": wip, "finishedPipes": finished,
	}

	// ---------------- DISPATCH ----------------
	var dCount, dQty, dInv, dVeh, pQty int64
	db.Raw(`SELECT COUNT(*), COALESCE(SUM(quantity),0), COALESCE(SUM(CASE WHEN invoice_id IS NOT NULL AND invoice_id>0 THEN 1 ELSE 0 END),0),
		COUNT(DISTINCT vehicle_no) FROM biz_loading_records WHERE date BETWEEN ? AND ?`, from, to).Row().Scan(&dCount, &dQty, &dInv, &dVeh)
	db.Raw(`SELECT COALESCE(SUM(quantity),0) FROM biz_loading_records WHERE date BETWEEN ? AND ?`, pf, pt).Scan(&pQty)
	var topCust []kpiCustomer
	db.Raw(`SELECT COALESCE(NULLIF(customer_name,''),'(not entered)') AS name, SUM(quantity) AS qty FROM biz_loading_records
		WHERE date BETWEEN ? AND ? GROUP BY 1 ORDER BY qty DESC LIMIT 5`, from, to).Scan(&topCust)
	out["dispatch"] = map[string]interface{}{
		"loadings": dCount, "pipes": dQty, "prevPipes": pQty, "invoiced": dInv, "vehicles": dVeh, "topCustomers": topCust,
	}

	// ---------------- SALES & RECEIVABLES ----------------
	var soNew, soNewVal, soOpenCnt int64
	var soNewValF, soOpenVal float64
	db.Raw(`SELECT COUNT(*), COALESCE(SUM(total_amount),0) FROM sales_orders WHERE order_date BETWEEN ? AND ?`, from, to).Row().Scan(&soNew, &soNewValF)
	_ = soNewVal
	db.Raw(`SELECT COUNT(*), COALESCE(SUM(total_amount),0) FROM sales_orders WHERE status NOT IN ('DELIVERED','CANCELLED','CLOSED')`).Row().Scan(&soOpenCnt, &soOpenVal)
	var invCnt int64
	var invVal, prevInvVal float64
	db.Raw(`SELECT COUNT(*), COALESCE(SUM(total_amount),0) FROM invoices WHERE issue_date BETWEEN ? AND ? AND status NOT IN ('DRAFT','CANCELLED','VOID')`, from, to).Row().Scan(&invCnt, &invVal)
	db.Raw(`SELECT COALESCE(SUM(total_amount),0) FROM invoices WHERE issue_date BETWEEN ? AND ? AND status NOT IN ('DRAFT','CANCELLED','VOID')`, pf, pt).Scan(&prevInvVal)
	var collected float64
	db.Raw(`SELECT COALESCE(SUM(amount),0) FROM invoice_payments WHERE DATE(payment_date) BETWEEN ? AND ?`, from, to).Scan(&collected)
	var recv, overdue float64
	var overdueCnt int64
	db.Raw(`SELECT COALESCE(SUM(GREATEST(x.due,0)),0), COALESCE(SUM(CASE WHEN x.due_date < CURDATE() AND x.due>0 THEN x.due ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN x.due_date < CURDATE() AND x.due>0 THEN 1 ELSE 0 END),0)
		FROM (SELECT i.due_date, i.total_amount - GREATEST(i.paid_amount, COALESCE((SELECT SUM(p.amount) FROM invoice_payments p WHERE p.invoice_id=i.id),0)) AS due
		FROM invoices i WHERE i.status NOT IN ('DRAFT','CANCELLED','VOID','PAID')) x`).Row().Scan(&recv, &overdue, &overdueCnt)
	out["sales"] = map[string]interface{}{
		"newOrders": soNew, "newOrderValue": soNewValF, "openOrders": soOpenCnt, "openOrderValue": soOpenVal,
		"invoices": invCnt, "invoiced": invVal, "prevInvoiced": prevInvVal, "collected": collected,
		"receivable": recv, "overdue": overdue, "overdueInvoices": overdueCnt,
	}

	// ---------------- PURCHASES & EXPENSES ----------------
	var pbCnt int64
	var pbVal, payable, payOverdue, expTotal float64
	db.Raw(`SELECT COUNT(*), COALESCE(SUM(total_amount),0) FROM purchase_bills WHERE bill_date BETWEEN ? AND ?`, from, to).Row().Scan(&pbCnt, &pbVal)
	db.Raw(`SELECT COALESCE(SUM(GREATEST(total_amount-paid_amount,0)),0),
		COALESCE(SUM(CASE WHEN due_date < CURDATE() THEN GREATEST(total_amount-paid_amount,0) ELSE 0 END),0)
		FROM purchase_bills WHERE status NOT IN ('PAID','CANCELLED','VOID')`).Row().Scan(&payable, &payOverdue)
	db.Raw(`SELECT COALESCE(SUM(total_amount),0) FROM expenses WHERE expense_date BETWEEN ? AND ? AND COALESCE(status,'') NOT IN ('REJECTED','CANCELLED')`, from, to).Scan(&expTotal)
	out["costs"] = map[string]interface{}{
		"purchaseBills": pbCnt, "purchased": pbVal, "payable": payable, "payableOverdue": payOverdue, "expenses": expTotal,
	}

	// ---------------- MATERIALS ----------------
	type invRow struct {
		Name string
		Qty  float64
	}
	var silo []invRow
	db.Raw(`SELECT p.name AS name, COALESCE(SUM(i.quantity_on_hand),0) AS qty FROM inventory i JOIN products p ON p.id=i.product_id
		WHERE p.name IN ('Silo CEMENT (CORE)','Silo CEMENT (COATING)','Cement Bags') GROUP BY p.name`).Scan(&silo)
	var low []kpiLow
	db.Raw(`SELECT p.name AS name, i.quantity_on_hand AS on_hand, i.reorder_level AS reorder FROM inventory i JOIN products p ON p.id=i.product_id
		WHERE p.item_type='RAW_MATERIAL' AND p.is_active=1 AND i.reorder_level>0 AND i.quantity_on_hand <= i.reorder_level
		ORDER BY (i.reorder_level - i.quantity_on_hand) DESC LIMIT 8`).Scan(&low)
	var lowCount int64
	db.Raw(`SELECT COUNT(*) FROM inventory i JOIN products p ON p.id=i.product_id
		WHERE p.item_type='RAW_MATERIAL' AND p.is_active=1 AND i.reorder_level>0 AND i.quantity_on_hand <= i.reorder_level`).Scan(&lowCount)
	var cementUsedKg float64
	db.Raw(`SELECT COALESCE(SUM(mc.consumed_qty),0) FROM material_consumptions mc JOIN production_entries pe ON pe.id=mc.production_entry_id
		JOIN products p ON p.id=mc.material_product_id WHERE p.name LIKE 'Silo CEMENT%' AND pe.entry_date BETWEEN ? AND ?`, from, to).Scan(&cementUsedKg)
	siloMap := map[string]float64{}
	for _, s := range silo {
		siloMap[s.Name] = s.Qty
	}
	out["materials"] = map[string]interface{}{
		"siloCoreKg": siloMap["Silo CEMENT (CORE)"], "siloCoatingKg": siloMap["Silo CEMENT (COATING)"], "cementBags": siloMap["Cement Bags"],
		"cementUsedKg": cementUsedKg, "lowCount": lowCount, "low": low,
	}

	util.SendSuccess(w, "KPI dashboard", out)
}
