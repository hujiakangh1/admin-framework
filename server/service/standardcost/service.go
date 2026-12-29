// Package standardcost compares the actual cost of a month with the standard
// cost. Finance uploads both; nothing is read from or written to Kingdee.
package standardcost

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/standardcost"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	monthLayout = "2006-01"
	settingID   = 1
)

var beijing = time.FixedZone("CST", 8*3600)

var defaults = model.Setting{ID: settingID, Percent: 5, MinCents: 1000_00}

// Invalid is an error that is shown to the user as it is.
type Invalid string

func (e Invalid) Error() string { return string(e) }

func invalid(format string, args ...any) error { return Invalid(fmt.Sprintf(format, args...)) }

type Service struct {
	db  *gorm.DB
	now func() time.Time
}

func NewService(db *gorm.DB) *Service { return &Service{db: db, now: time.Now} }

// write runs fn while no other write of this module runs.
func (s *Service) write(fn func(tx *gorm.DB, limits model.Setting) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		row := defaults
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
			return err
		}
		var limits model.Setting
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&limits, settingID).Error; err != nil {
			return err
		}
		return fn(tx, limits)
	})
}

func checkMonth(value string) error {
	if month, err := time.Parse(monthLayout, value); err != nil || month.Format(monthLayout) != value {
		return invalid("月份要写成 2026-12 的形式")
	}
	return nil
}

func (s *Service) checkEnded(month string) error {
	if err := checkMonth(month); err != nil {
		return err
	}
	if month >= s.now().In(beijing).Format(monthLayout) {
		return invalid("%s 还没有结束，实际成本算完后再上传", month)
	}
	return nil
}

func reasonText(value, name string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", invalid("请填写%s", name)
	}
	if utf8.RuneCountInString(value) > 500 {
		return "", invalid("%s最多 500 个字", name)
	}
	return value, nil
}

func toCents(yuan float64) int64 { return int64(math.Round(yuan * 100)) }

func yuan(cents int64) float64 { return float64(cents) / 100 }

// Item is one part of the difference of a product.
type Item struct {
	Item   string  `json:"item"`
	Amount float64 `json:"amount"` // more than 0: over the standard
	// Percent of the standard material, labor or overhead; null if that is 0.
	Percent *float64 `json:"percent"`
	// NeedsReason is true for a large difference, with or without a reason.
	NeedsReason bool `json:"needsReason"`
	// Pending is true while it has no reason for this amount.
	Pending   bool       `json:"pending"`
	Reason    string     `json:"reason"`
	Author    string     `json:"author"`
	UpdatedAt *time.Time `json:"updatedAt"`

	cents int64
}

type ProductView struct {
	ID       uint    `json:"id"`
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Output   float64 `json:"output"`
	Standard float64 `json:"standard"`
	Actual   float64 `json:"actual"`
	Amount   float64 `json:"amount"`
	Items    []Item  `json:"items"`
}

type MonthView struct {
	Month      string        `json:"month"`
	ImportedAt *time.Time    `json:"importedAt"` // null: nothing uploaded yet
	FileName   string        `json:"fileName"`
	ClosedAt   *time.Time    `json:"closedAt"`
	Percent    float64       `json:"percent"`
	MinAmount  float64       `json:"minAmount"`
	Pending    int           `json:"pending"`
	Standard   float64       `json:"standard"`
	Actual     float64       `json:"actual"`
	Amount     float64       `json:"amount"`
	Items      []Item        `json:"items"` // sums over all products
	Products   []ProductView `json:"products"`
	// Others are the other months that still wait for reasons.
	Others []string `json:"others"`
}

func standardOf(p model.Product) int64 { return p.StdMaterial + p.StdLabor + p.StdOverhead }

func actualOf(p model.Product) int64 { return p.ActualMaterial + p.ActualLabor + p.ActualOverhead }

func newItem(name string, cents, standard int64) Item {
	item := Item{Item: name, Amount: yuan(cents), cents: cents}
	if standard != 0 {
		percent := math.Round(float64(cents)/float64(standard)*10000) / 100
		item.Percent = &percent
	}
	return item
}

func itemsOf(p model.Product) []Item {
	return []Item{
		newItem(model.ItemMaterialUsage, p.MaterialUsage, p.StdMaterial),
		newItem(model.ItemMaterialPrice, p.MaterialPrice, p.StdMaterial),
		newItem(model.ItemLaborUsage, p.LaborUsage, p.StdLabor),
		newItem(model.ItemLaborRate, p.LaborRateDiff, p.StdLabor),
		newItem(model.ItemOverhead, p.Overhead, p.StdOverhead),
	}
}

type noteKey struct{ product, item string }

func loadNotes(tx *gorm.DB, month string) (map[noteKey]model.Note, error) {
	var notes []model.Note
	if err := tx.Where("month = ?", month).Find(&notes).Error; err != nil {
		return nil, err
	}
	byKey := make(map[noteKey]model.Note, len(notes))
	for _, note := range notes {
		byKey[noteKey{note.ProductCode, note.Item}] = note
	}
	return byKey, nil
}

// judge says which differences are large and which of them have a reason.
func judge(p model.Product, month model.Month, notes map[noteKey]model.Note) []Item {
	items := itemsOf(p)
	for i := range items {
		item := &items[i]
		item.NeedsReason = max(item.cents, -item.cents) > month.MinCents &&
			(item.Percent == nil || math.Abs(*item.Percent) > month.Percent)
		note, found := notes[noteKey{p.Code, item.Item}]
		if found {
			at := note.UpdatedAt
			item.Reason, item.Author, item.UpdatedAt = note.Reason, note.Author, &at
		}
		item.Pending = item.NeedsReason && (!found || note.Cents != item.cents)
	}
	return items
}

// count refreshes how many reasons are missing.
func count(tx *gorm.DB, month model.Month) error {
	var products []model.Product
	if err := tx.Where("month = ?", month.Month).Find(&products).Error; err != nil {
		return err
	}
	notes, err := loadNotes(tx, month.Month)
	if err != nil {
		return err
	}
	pending := 0
	for _, p := range products {
		for _, item := range judge(p, month, notes) {
			if item.Pending {
				pending++
			}
		}
	}
	return tx.Model(&model.Month{}).Where("month = ?", month.Month).Update("pending", pending).Error
}

func (s *Service) Month(month string) (MonthView, error) {
	view := MonthView{Month: month, Items: []Item{}, Products: []ProductView{}, Others: []string{}}
	if err := checkMonth(month); err != nil {
		return view, err
	}
	// One snapshot, so an upload in between cannot mix two files.
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Month{}).Where("closed_at IS NULL AND pending > 0 AND month <> ?", month).Order("month").Pluck("month", &view.Others).Error; err != nil {
			return err
		}
		var row model.Month
		switch err := tx.First(&row, "month = ?", month).Error; {
		case errors.Is(err, gorm.ErrRecordNotFound):
			limits, err := settings(tx)
			view.Percent, view.MinAmount = limits.Percent, yuan(limits.MinCents)
			return err
		case err != nil:
			return err
		}
		view.ImportedAt, view.FileName, view.ClosedAt = &row.ImportedAt, row.FileName, row.ClosedAt
		view.Percent, view.MinAmount, view.Pending = row.Percent, yuan(row.MinCents), row.Pending
		notes, err := loadNotes(tx, month)
		if err != nil {
			return err
		}
		var products []model.Product
		if err := tx.Where("month = ?", month).Order("id").Find(&products).Error; err != nil {
			return err
		}
		var sum model.Product
		for _, p := range products {
			view.Products = append(view.Products, ProductView{
				ID: p.ID, Code: p.Code, Name: p.Name, Output: p.Output,
				Standard: yuan(standardOf(p)), Actual: yuan(actualOf(p)), Amount: yuan(actualOf(p) - standardOf(p)),
				Items: judge(p, row, notes),
			})
			sum.StdMaterial += p.StdMaterial
			sum.StdLabor += p.StdLabor
			sum.StdOverhead += p.StdOverhead
			sum.ActualMaterial += p.ActualMaterial
			sum.ActualLabor += p.ActualLabor
			sum.ActualOverhead += p.ActualOverhead
			sum.MaterialUsage += p.MaterialUsage
			sum.MaterialPrice += p.MaterialPrice
			sum.LaborUsage += p.LaborUsage
			sum.LaborRateDiff += p.LaborRateDiff
			sum.Overhead += p.Overhead
		}
		view.Standard, view.Actual, view.Amount = yuan(standardOf(sum)), yuan(actualOf(sum)), yuan(actualOf(sum)-standardOf(sum))
		view.Items = itemsOf(sum)
		return nil
	})
	return view, err
}

type MaterialView struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Unit      string  `json:"unit"`
	StdQty    float64 `json:"stdQty"`
	StdPrice  float64 `json:"stdPrice"`
	ActualQty float64 `json:"actualQty"`
	Standard  float64 `json:"standard"`
	Actual    float64 `json:"actual"`
	Usage     float64 `json:"usage"`
	Price     float64 `json:"price"`
}

type ProductDetail struct {
	StdHours       float64        `json:"stdHours"`
	ActualHours    float64        `json:"actualHours"`
	LaborRate      float64        `json:"laborRate"`
	OverheadRate   float64        `json:"overheadRate"`
	ActualLabor    float64        `json:"actualLabor"`
	ActualOverhead float64        `json:"actualOverhead"`
	Materials      []MaterialView `json:"materials"`
}

func round6(value float64) float64 { return math.Round(value*1e6) / 1e6 }

func (s *Service) Product(id uint) (ProductDetail, error) {
	detail := ProductDetail{Materials: []MaterialView{}}
	var p model.Product
	switch err := s.db.First(&p, id).Error; {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return detail, invalid("这个月的数据已重新上传，请刷新页面")
	case err != nil:
		return detail, err
	}
	detail.StdHours, detail.ActualHours = round6(p.UnitHours*p.Output), p.ActualHours
	detail.LaborRate, detail.OverheadRate = p.LaborRate, p.OverheadRate
	detail.ActualLabor, detail.ActualOverhead = yuan(p.ActualLabor), yuan(p.ActualOverhead)
	var materials []model.Material
	err := s.db.Where("product_id = ?", id).Order("id").Find(&materials).Error
	for _, m := range materials {
		detail.Materials = append(detail.Materials, MaterialView{
			Code: m.Code, Name: m.Name, Unit: m.Unit, StdQty: round6(m.UnitUsage * p.Output), StdPrice: m.StdPrice, ActualQty: m.ActualQty,
			Standard: yuan(m.Std), Actual: yuan(m.Actual), Usage: yuan(m.Usage), Price: yuan(m.Price),
		})
	}
	return detail, err
}

func errClosed(month string) error { return invalid("%s 已完成，要先重新打开", month) }

// openMonth finds a month that can still be changed.
func openMonth(tx *gorm.DB, month string) (model.Month, error) {
	var row model.Month
	err := tx.First(&row, "month = ?", month).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return row, invalid("%s 还没有上传数据", month)
	}
	if err == nil && row.ClosedAt != nil {
		return row, errClosed(month)
	}
	return row, err
}

type NoteInput struct {
	Month       string  `json:"month"`
	ProductCode string  `json:"productCode"`
	Item        string  `json:"item"`
	Amount      float64 `json:"amount"` // the difference that was explained
	Reason      string  `json:"reason"`
}

func (s *Service) SaveNote(in NoteInput, authorID uint, author string) error {
	if err := checkMonth(in.Month); err != nil {
		return err
	}
	reason, err := reasonText(in.Reason, "原因")
	if err != nil {
		return err
	}
	return s.write(func(tx *gorm.DB, _ model.Setting) error {
		month, err := openMonth(tx, in.Month)
		if err != nil {
			return err
		}
		// Compared here, as the database may ignore the case of a code.
		var products []model.Product
		if err := tx.Where("month = ? AND code = ?", in.Month, in.ProductCode).Find(&products).Error; err != nil {
			return err
		}
		var found *Item
		for _, p := range products {
			for _, item := range itemsOf(p) {
				if p.Code == in.ProductCode && item.Item == in.Item {
					found = &item
				}
			}
		}
		if found == nil || found.cents != toCents(in.Amount) {
			return invalid("差异已经变化，请刷新后再填写")
		}
		notes, err := loadNotes(tx, in.Month)
		if err != nil {
			return err
		}
		note := notes[noteKey{in.ProductCode, in.Item}]
		note.Month, note.ProductCode, note.Item = in.Month, in.ProductCode, in.Item
		note.Cents, note.Reason, note.AuthorID, note.Author = found.cents, reason, authorID, author
		if err := tx.Save(&note).Error; err != nil {
			return err
		}
		return count(tx, month)
	})
}

func (s *Service) Close(month string, operator uint) error {
	if err := checkMonth(month); err != nil {
		return err
	}
	return s.write(func(tx *gorm.DB, _ model.Setting) error {
		row, err := openMonth(tx, month)
		if err != nil {
			return err
		}
		if row.Pending > 0 {
			return invalid("还有 %d 条差异没有写原因", row.Pending)
		}
		return tx.Model(&row).Updates(map[string]any{"closed_at": s.now(), "closed_by": operator}).Error
	})
}

// Reopen keeps the limits that the month was closed with. Who did it and why
// is in the operation records.
func (s *Service) Reopen(month, reason string) error {
	if err := checkMonth(month); err != nil {
		return err
	}
	if _, err := reasonText(reason, "重新打开的原因"); err != nil {
		return err
	}
	return s.write(func(tx *gorm.DB, _ model.Setting) error {
		result := tx.Model(&model.Month{}).Where("month = ? AND closed_at IS NOT NULL", month).Updates(map[string]any{"closed_at": nil, "closed_by": 0})
		if result.Error == nil && result.RowsAffected == 0 {
			return invalid("%s 没有完成，不用重新打开", month)
		}
		return result.Error
	})
}

func settings(tx *gorm.DB) (model.Setting, error) {
	var row model.Setting
	err := tx.First(&row, settingID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return defaults, nil
	}
	return row, err
}

type Limits struct {
	Percent   float64 `json:"percent"`
	MinAmount float64 `json:"minAmount"`
}

func (s *Service) Limits() (Limits, error) {
	row, err := settings(s.db)
	return Limits{Percent: row.Percent, MinAmount: yuan(row.MinCents)}, err
}

// SaveLimits also applies to the months that are not closed.
func (s *Service) SaveLimits(in Limits, operator uint) error {
	if !(in.Percent >= 0 && in.Percent <= 1000) {
		return invalid("差异率要在 0 到 1000 之间")
	}
	if !(in.MinAmount >= 0 && in.MinAmount <= 1e9) {
		return invalid("金额要在 0 到 10 亿之间")
	}
	percent, cents := math.Round(in.Percent*100)/100, toCents(in.MinAmount)
	return s.write(func(tx *gorm.DB, _ model.Setting) error {
		if err := tx.Model(&model.Setting{ID: settingID}).Updates(map[string]any{"percent": percent, "min_cents": cents, "updated_by": operator}).Error; err != nil {
			return err
		}
		var open []model.Month
		if err := tx.Where("closed_at IS NULL").Find(&open).Error; err != nil {
			return err
		}
		for _, month := range open {
			month.Percent, month.MinCents = percent, cents
			if err := tx.Model(&month).Updates(map[string]any{"percent": percent, "min_cents": cents}).Error; err != nil {
				return err
			}
			if err := count(tx, month); err != nil {
				return err
			}
		}
		return nil
	})
}
