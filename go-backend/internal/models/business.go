package models

import (
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

// ─── Inventory Movement Log ───────────────────────────────────────────────────

type InventoryMovement struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	ProductName string    `gorm:"column:product_name;type:varchar(100);not null;index" json:"productName"`
	Delta       float64   `gorm:"column:delta;type:decimal(14,4);not null" json:"delta"`
	Unit        string    `gorm:"column:unit;type:varchar(20);not null" json:"unit"`
	// Stock on hand around the change. Empty on records made before it was stored.
	BalanceBefore *float64 `gorm:"column:balance_before;type:decimal(14,4)" json:"balanceBefore"`
	BalanceAfter  *float64 `gorm:"column:balance_after;type:decimal(14,4)" json:"balanceAfter"`
	Reason      string    `gorm:"column:reason;type:varchar(200);not null" json:"reason"`
	RefType     string    `gorm:"column:ref_type;type:varchar(50)" json:"refType"`
	RefID       uint      `gorm:"column:ref_id" json:"refId"`
}

func (InventoryMovement) TableName() string { return "biz_inventory_movements" }

// BeforeCreate fills in the balances for callers that log straight after
// changing one product's stock at the factory outlet (1).
func (m *InventoryMovement) BeforeCreate(tx *gorm.DB) error {
	if m.BalanceAfter != nil {
		return nil
	}
	var qty []float64
	if err := tx.Session(&gorm.Session{NewDB: true}).Raw(
		`SELECT i.quantity_on_hand FROM inventory i JOIN products p ON p.id = i.product_id
		 WHERE p.name = ? AND i.outlet_id = 1 LIMIT 1`, m.ProductName).Scan(&qty).Error; err != nil {
		return err
	}
	if len(qty) == 1 {
		after, before := qty[0], qty[0]-m.Delta
		m.BalanceAfter, m.BalanceBefore = &after, &before
	}
	return nil
}

// ─── Silo Fill ────────────────────────────────────────────────────────────────
// Records cement filled INTO the silos from supplier delivery.
// Silo 1 & 2 feed the Spinning stage (Silo CEMENT CORE); Silo 3 feeds Coating.

type SiloFill struct {
	ID         uint            `gorm:"primaryKey;autoIncrement" json:"id"`
	Date       DateOnly        `gorm:"column:date;type:date;not null" json:"date"`
	SiloNumber int             `gorm:"column:silo_number;not null" json:"siloNumber"`
	QuantityMT decimal.Decimal `gorm:"column:quantity_mt;type:decimal(10,4);not null" json:"quantityMt"`
	Notes      string          `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt  time.Time       `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt  time.Time       `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (SiloFill) TableName() string { return "biz_silo_fills" }

// ─── Silo Extraction ──────────────────────────────────────────────────────────
// Records cement extracted FROM silos in one entry (all 3 silos captured together).
// Silo 1 & 2 → deduct from Silo CEMENT (CORE); Silo 3 → Silo CEMENT (COATING).

type SiloExtraction struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date       DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Silo1Value string    `gorm:"column:silo1_value;type:varchar(20);default:''" json:"silo1Value"`
	Silo1Unit  string    `gorm:"column:silo1_unit;type:varchar(5);default:'MT'" json:"silo1Unit"`
	Silo2Value string    `gorm:"column:silo2_value;type:varchar(20);default:''" json:"silo2Value"`
	Silo2Unit  string    `gorm:"column:silo2_unit;type:varchar(5);default:'MT'" json:"silo2Unit"`
	Silo3Value string    `gorm:"column:silo3_value;type:varchar(20);default:''" json:"silo3Value"`
	Silo3Unit  string    `gorm:"column:silo3_unit;type:varchar(5);default:'MT'" json:"silo3Unit"`
	Notes      string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (SiloExtraction) TableName() string { return "biz_silo_extractions" }

// SiloReset marks a point in time where a silo's running balance is zeroed.
// Only fills and production consumption AFTER this timestamp are counted.
type SiloReset struct {
	ID         uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	SiloNumber int       `gorm:"column:silo_number;not null" json:"siloNumber"`
	Notes      string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
}

func (SiloReset) TableName() string { return "biz_silo_resets" }

// ─── Cement Bags ──────────────────────────────────────────────────────────────

type CementBag struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Quantity  float64   `gorm:"column:quantity;not null" json:"quantity"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (CementBag) TableName() string { return "biz_cement_bags" }

// ─── Vehicles ─────────────────────────────────────────────────────────────────

type Vehicle struct {
	ID           uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date         DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	CraneEnabled bool      `gorm:"column:crane_enabled;default:false" json:"craneEnabled"`
	CraneDiesel  string    `gorm:"column:crane_diesel" json:"craneDiesel"`
	CraneHours   string    `gorm:"column:crane_hours" json:"craneHours"`
	JcbEnabled   bool      `gorm:"column:jcb_enabled;default:false" json:"jcbEnabled"`
	JcbDiesel    string    `gorm:"column:jcb_diesel" json:"jcbDiesel"`
	JcbHours     string    `gorm:"column:jcb_hours" json:"jcbHours"`
	Notes        string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt    time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt    time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (Vehicle) TableName() string { return "biz_vehicles" }

// ─── Maintenance ──────────────────────────────────────────────────────────────

type Maintenance struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Process   string    `gorm:"column:process;not null" json:"process"`
	Vendor    string    `gorm:"column:vendor;not null" json:"vendor"`
	Amount    string    `gorm:"column:amount" json:"amount"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (Maintenance) TableName() string { return "biz_maintenance" }

// ─── Silo ─────────────────────────────────────────────────────────────────────

type Silo struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Silo1Value string   `gorm:"column:silo1_value" json:"silo1Value"`
	Silo1Unit  string   `gorm:"column:silo1_unit;default:MT" json:"silo1Unit"`
	Silo2Value string   `gorm:"column:silo2_value" json:"silo2Value"`
	Silo2Unit  string   `gorm:"column:silo2_unit;default:MT" json:"silo2Unit"`
	Silo3Value string   `gorm:"column:silo3_value" json:"silo3Value"`
	Silo3Unit  string   `gorm:"column:silo3_unit;default:MT" json:"silo3Unit"`
	Notes      string   `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt  time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt  time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (Silo) TableName() string { return "biz_silos" }


// ─── Diesel Maintenance ───────────────────────────────────────────────────────

type DieselMaintenance struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Process   string    `gorm:"column:process;not null" json:"process"`
	Quantity  string    `gorm:"column:quantity" json:"quantity"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (DieselMaintenance) TableName() string { return "biz_diesel_maintenance" }

// ─── Store Room Material ──────────────────────────────────────────────────────

type StoreRoomMaterial struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	ItemName  string    `gorm:"column:item_name;not null" json:"itemName"`
	ItemType  string    `gorm:"column:item_type" json:"itemType"`
	ProductID *uint     `gorm:"column:product_id" json:"productId"`
	Quantity  string    `gorm:"column:quantity" json:"quantity"`
	Uom       string    `gorm:"column:uom" json:"uom"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (StoreRoomMaterial) TableName() string { return "biz_store_room_materials" }

// ─── Extra Vehicles ───────────────────────────────────────────────────────────

type ExtraVehicle struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Vendor    string    `gorm:"column:vendor" json:"vendor"`
	Vehicles  string    `gorm:"column:vehicles;type:json" json:"vehicles"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (ExtraVehicle) TableName() string { return "biz_extra_vehicles" }

// ─── Testing Lab ──────────────────────────────────────────────────────────────

type TestingLab struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date        DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	CsEnabled   bool      `gorm:"column:cs_enabled;default:false" json:"csEnabled"`
	CsDay7      string    `gorm:"column:cs_day7" json:"csDay7"`
	CsDay28     string    `gorm:"column:cs_day28" json:"csDay28"`
	PpEnabled   bool      `gorm:"column:pp_enabled;default:false" json:"ppEnabled"`
	PpNotes     string    `gorm:"column:pp_notes;type:text" json:"ppNotes"`
	NpEnabled   bool      `gorm:"column:np_enabled;default:false" json:"npEnabled"`
	NpNotes     string    `gorm:"column:np_notes;type:text" json:"npNotes"`
	BtEnabled   bool      `gorm:"column:bt_enabled;default:false" json:"btEnabled"`
	BtNotes     string    `gorm:"column:bt_notes;type:text" json:"btNotes"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (TestingLab) TableName() string { return "biz_testing_labs" }

// ─── Conversion ───────────────────────────────────────────────────────────────

type BizConversion struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	FromPipe  string    `gorm:"column:from_pipe" json:"fromPipe"`
	ToPipe    string    `gorm:"column:to_pipe" json:"toPipe"`
	Quantity  string    `gorm:"column:quantity" json:"quantity"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BizConversion) TableName() string { return "biz_conversions" }

// ─── Cutting ──────────────────────────────────────────────────────────────────

type BizCutting struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	FromSheet string    `gorm:"column:from_sheet;size:100;not null" json:"fromSheet"`
	ToSheet   string    `gorm:"column:to_sheet;size:100;not null" json:"toSheet"`
	Quantity  int       `gorm:"column:quantity;not null" json:"quantity"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BizCutting) TableName() string { return "biz_cuttings" }

// ─── Discard ──────────────────────────────────────────────────────────────────

type Discard struct {
	ID        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date      DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	Process   string    `gorm:"column:process" json:"process"`
	PipeName  string    `gorm:"column:pipe_name" json:"pipeName"`
	Quantity  string    `gorm:"column:quantity" json:"quantity"`
	Notes     string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (Discard) TableName() string { return "biz_discards" }

// ─── PDI ──────────────────────────────────────────────────────────────────────

type PDI struct {
	ID            uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date          DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	ThirdParty    string    `gorm:"column:third_party" json:"thirdParty"`
	PipeName      string    `gorm:"column:pipe_name" json:"pipeName"`
	Quantity      int       `gorm:"column:quantity;default:0" json:"quantity"`
	Finishing     bool      `gorm:"column:finishing;default:false" json:"finishing"`
	Colour        bool      `gorm:"column:colour;default:false" json:"colour"`
	Numbering     bool      `gorm:"column:numbering;default:false" json:"numbering"`
	Ghola         bool      `gorm:"column:ghola;default:false" json:"ghola"`
	QualityCheck  bool      `gorm:"column:quality_check;default:false" json:"qualityCheck"`
	DiameterCheck bool      `gorm:"column:diameter_check;default:false" json:"diameterCheck"`
	Notes         string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt     time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt     time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (PDI) TableName() string { return "biz_pdis" }

// ─── Loading Record ───────────────────────────────────────────────────────────

type LoadingRecord struct {
	ID               uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date             DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	PipeName         string    `gorm:"column:pipe_name;not null" json:"pipeName"`
	LengthM          float64   `gorm:"column:length_m;type:decimal(5,2);default:5.25" json:"lengthM"`
	Quantity         int       `gorm:"column:quantity;not null" json:"quantity"`
	VehicleNo        string    `gorm:"column:vehicle_no" json:"vehicleNo"`
	DriverName       string    `gorm:"column:driver_name" json:"driverName"`
	DriverContact    string    `gorm:"column:driver_contact" json:"driverContact"`
	Vendor           string    `gorm:"column:vendor" json:"vendor"`
	SiteAddress      string    `gorm:"column:site_address;type:text" json:"siteAddress"`
	TransportRate    string    `gorm:"column:transport_rate" json:"transportRate"`
	RateType         string    `gorm:"column:rate_type;default:per_pipe" json:"rateType"` // per_pipe | per_trip
	Notes            string    `gorm:"column:notes;type:text" json:"notes"`
	CustomerName     string    `gorm:"column:customer_name" json:"customerName"`
	CustomerPONo     string    `gorm:"column:customer_po_no" json:"customerPoNo"`
	PipeNo           string    `gorm:"column:pipe_no" json:"pipeNo"`
	DeliveryChallanNo string    `gorm:"column:delivery_challan_no;size:100" json:"deliveryChallanNo"`
	ChallanPhotoURL  *string   `gorm:"column:challan_photo_url" json:"challanPhotoUrl"`
	InvoiceID        *int      `gorm:"column:invoice_id" json:"invoiceId"`
	InvoiceNumber    string    `gorm:"column:invoice_number" json:"invoiceNumber"`
	CreatedAt        time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt        time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (LoadingRecord) TableName() string { return "biz_loading_records" }

// ─── Labour ───────────────────────────────────────────────────────────────────

type Labour struct {
	ID                  uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date                DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	ContractorName      string    `gorm:"column:contractor_name;not null" json:"contractorName"`
	LabourCount         int       `gorm:"column:labour_count;not null" json:"labourCount"`
	RatePerDay          string    `gorm:"column:rate_per_day" json:"ratePerDay"`
	OvertimeHours        string    `gorm:"column:overtime_hours" json:"overtimeHours"`                          // optional decimal hours
	OvertimeLabourCount  int       `gorm:"column:overtime_labour_count;default:0" json:"overtimeLabourCount"`   // how many labours did OT
	OvertimeRatePerHour  string    `gorm:"column:overtime_rate_per_hour" json:"overtimeRatePerHour"`            // optional ₹ per hour per labour
	Notes               string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt           time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt           time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (Labour) TableName() string { return "biz_labour" }

// ─── Business Rate Config ─────────────────────────────────────────────────────
// Single-row settings table (always upserted on ID = 1).

type BusinessRateConfig struct {
	ID                        uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	SmallBedRate      string `gorm:"column:small_bed_rate" json:"smallBedRate"`           // ₹ per pipe (small bed)
	LargeBedRate      string `gorm:"column:large_bed_rate" json:"largeBedRate"`           // ₹ per pipe (large bed)
	ExtraLargeBedRate string `gorm:"column:extra_large_bed_rate" json:"extraLargeBedRate"` // ₹ per pipe (extra large bed)
	LabourRatePerDay  string `gorm:"column:labour_rate_per_day" json:"labourRatePerDay"`  // ₹ per labour per day
	OTRatePerHour     string `gorm:"column:ot_rate_per_hour" json:"otRatePerHour"`        // ₹ per labour per OT hour
	FabricationRateKg string `gorm:"column:fabrication_rate_kg" json:"fabricationRateKg"` // ₹ per kg
	CoatingRate       string `gorm:"column:coating_rate" json:"coatingRate"`              // ₹ per pipe (coating)
	Winding2Rate      string `gorm:"column:winding_2_rate" json:"winding2Rate"`           // ₹ per pipe (winding 2)
	Coating2Rate      string `gorm:"column:coating_2_rate" json:"coating2Rate"`           // ₹ per pipe (coating 2)
	CreatedAt                 time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt                 time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BusinessRateConfig) TableName() string { return "biz_rate_config" }

// ─── Coating Contractor Rate ──────────────────────────────────────────────────
// Per-diameter flat rate paid to the coating contractor (₹ per pipe).

type CoatingContractorRate struct {
	ID          uint            `gorm:"primaryKey;autoIncrement" json:"id"`
	DiameterMm  int             `gorm:"column:diameter_mm;uniqueIndex" json:"diameterMm"`
	RatePerPipe decimal.Decimal `gorm:"column:rate_per_pipe;type:decimal(10,2)" json:"ratePerPipe"`
	CreatedAt   time.Time       `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time       `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (CoatingContractorRate) TableName() string { return "coating_contractor_rates" }

// ─── Spinning Bed Rate ────────────────────────────────────────────────────────
// Per-diameter, per-bed-size rate paid to the spinning contractor (₹ per pipe).

type SpinningBedRate struct {
	ID          uint            `gorm:"primaryKey;autoIncrement" json:"id"`
	BedSize     string          `gorm:"column:bed_size;index:idx_spinning_bed_dia" json:"bedSize"` // SMALL_BED | LARGE_BED
	DiameterMm  int             `gorm:"column:diameter_mm;index:idx_spinning_bed_dia" json:"diameterMm"`
	RatePerPipe decimal.Decimal `gorm:"column:rate_per_pipe;type:decimal(10,2)" json:"ratePerPipe"`
	CreatedAt   time.Time       `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time       `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (SpinningBedRate) TableName() string { return "spinning_bed_rates" }

// ─── Third-Party Pipe Purchase ────────────────────────────────────────────────
// Records a direct purchase of finished pipes from an external vendor.
// On creation the matching finished-goods inventory record is credited.
// On deletion the inventory credit is reversed.

type ThirdPartyPipePurchase struct {
	ID            uint            `gorm:"primaryKey;autoIncrement" json:"id"`
	OutletID      int             `gorm:"column:outlet_id;not null;index" json:"outletId"`
	SupplierID    *int            `gorm:"column:supplier_id" json:"supplierId"`
	VendorName    string          `gorm:"column:vendor_name;size:255" json:"vendorName"`
	InvoiceNumber string          `gorm:"column:invoice_number;size:100" json:"invoiceNumber"`
	PurchaseDate  DateOnly        `gorm:"column:purchase_date;type:date;not null" json:"purchaseDate"`
	PipeConfigID  *int            `gorm:"column:pipe_config_id" json:"pipeConfigId"`
	PipeName      string          `gorm:"column:pipe_name;size:255;not null" json:"pipeName"`
	Quantity      int             `gorm:"column:quantity;not null" json:"quantity"`
	UnitRate      decimal.Decimal `gorm:"column:unit_rate;type:decimal(12,2);default:0" json:"unitRate"`
	TotalAmount   decimal.Decimal `gorm:"column:total_amount;type:decimal(14,2);default:0" json:"totalAmount"`
	GstPercent    float64         `gorm:"column:gst_percent;type:decimal(5,2);default:18" json:"gstPercent"`
	GstAmount     decimal.Decimal `gorm:"column:gst_amount;type:decimal(14,2);default:0" json:"gstAmount"`
	GrandTotal    decimal.Decimal `gorm:"column:grand_total;type:decimal(14,2);default:0" json:"grandTotal"`
	Notes         string          `gorm:"column:notes;type:text" json:"notes"`
	CreatedBy     string          `gorm:"column:created_by;size:255" json:"createdBy"`
	CreatedAt     time.Time       `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt     time.Time       `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`

	Supplier   *Supplier   `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
	PipeConfig *PipeConfig `gorm:"foreignKey:PipeConfigID" json:"pipeConfig,omitempty"`
}

func (ThirdPartyPipePurchase) TableName() string { return "biz_third_party_pipe_purchases" }

// ─── Extra Fabrication Charges ────────────────────────────────────────────────
type BizExtraFab struct {
	ID              uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date            DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	VendorName      string    `gorm:"column:vendor_name;size:255;not null" json:"vendorName"`
	Particular      string    `gorm:"column:particular;size:255;default:'Fabrication Charges'" json:"particular"`
	Rate            string    `gorm:"column:rate;type:decimal(12,2)" json:"rate"`
	Quantity        string    `gorm:"column:quantity" json:"quantity"`
	TaxPercent      string    `gorm:"column:tax_percent;type:decimal(5,2);default:0" json:"taxPercent"`
	LineTotal       string    `gorm:"column:line_total;type:decimal(14,2)" json:"lineTotal"`
	Notes           string    `gorm:"column:notes;type:text" json:"notes"`
	InvoiceNo       string    `gorm:"column:invoice_no;size:100" json:"invoiceNo"`
	VehicleNo       string    `gorm:"column:vehicle_no;size:100" json:"vehicleNo"`
	InvoiceData     string    `gorm:"column:invoice_data;type:text" json:"invoiceData"`
	SubTotal        string    `gorm:"column:sub_total;type:decimal(14,2)" json:"subTotal"`
	DiscountPercent string    `gorm:"column:discount_percent;type:decimal(5,2);default:0" json:"discountPercent"`
	BillPrice       string    `gorm:"column:bill_price;type:decimal(14,2)" json:"billPrice"`
	Taxable         string    `gorm:"column:taxable;type:decimal(14,2)" json:"taxable"`
	GstInclusive    bool      `gorm:"column:gst_inclusive;default:false" json:"gstInclusive"`
	RoundingOff     string    `gorm:"column:rounding_off;type:decimal(6,2);default:0" json:"roundingOff"`
	FinalBill       string    `gorm:"column:final_bill;type:decimal(14,2)" json:"finalBill"`
	CreatedAt       time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (BizExtraFab) TableName() string { return "biz_extra_fab" }

// ─── Construction ─────────────────────────────────────────────────────────────
// Records material consumed for civil/construction work (separate from production).

type Construction struct {
	ID          uint      `gorm:"primaryKey;autoIncrement" json:"id"`
	Date        DateOnly  `gorm:"column:date;type:date;not null" json:"date"`
	SiloType    string    `gorm:"column:silo_type;size:50" json:"siloType"`
	CementKg    float64   `gorm:"column:cement_kg;type:decimal(12,2);default:0" json:"cementKg"`
	CrushSandKg float64   `gorm:"column:crush_sand_kg;type:decimal(12,2);default:0" json:"crushSandKg"`
	DustKg      float64   `gorm:"column:dust_kg;type:decimal(12,2);default:0" json:"dustKg"`
	Metal10mmKg float64   `gorm:"column:metal_10mm_kg;type:decimal(12,2);default:0" json:"metal10mmKg"`
	Metal20mmKg float64   `gorm:"column:metal_20mm_kg;type:decimal(12,2);default:0" json:"metal20mmKg"`
	Notes       string    `gorm:"column:notes;type:text" json:"notes"`
	CreatedAt   time.Time `gorm:"column:created_at;autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updated_at;autoUpdateTime" json:"updatedAt"`
}

func (Construction) TableName() string { return "biz_constructions" }
