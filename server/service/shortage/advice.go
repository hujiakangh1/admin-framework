package shortage

import (
	"fmt"
	"strings"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// advise words what to do about one reason. It only repeats calculated
// numbers, and always names the documents. The line must have its reasons.
func advise(base model.Date, line *model.Line, reason model.Reason) string {
	amount := func(qty model.Qty) string { return strings.TrimSpace(qty.String() + " " + line.Unit) }
	var parts []string
	text := ""
	switch reason.Code {
	case model.EngineeringChanged:
		for _, e := range reason.Evidence {
			parts = append(parts, e.Number)
		}
		text = fmt.Sprintf("确认工程变更 %s 的切换日期，", strings.Join(parts, "、"))
		if missing := notUnderway(line); missing > 0 {
			return text + fmt.Sprintf("为新增物料 %s 备货 %s。", line.Material, amount(missing))
		}
		return text + fmt.Sprintf("能否推迟到新增物料 %s 可用之后。", line.Material)
	case model.StockUnavailable:
		for _, e := range reason.Evidence {
			parts = append(parts, releaseStock(e, amount(e.Qty)))
		}
		text = strings.Join(parts, "、") + "。"
	case model.PurchaseLate:
		text = hurry(base, line, reason.Evidence)
	case model.NotPurchased:
		for _, e := range reason.Evidence {
			parts = append(parts, fmt.Sprintf("%s 剩余的 %s", e.Number, amount(e.Qty)))
		}
		text = "把计划订单 " + strings.Join(parts, "、") + "转成采购订单。"
	case model.StockTaken:
		for _, e := range reason.Evidence {
			parts = append(parts, fmt.Sprintf("%s（已占用 %s）", e.Number, amount(e.Qty)))
		}
		return "与生产订单 " + strings.Join(parts, "、") + "协调先后，调整会影响对方。"
	case model.LeadTimeWrong:
		for _, e := range reason.Evidence {
			parts = append(parts, fmt.Sprint(e.Days))
		}
		return fmt.Sprintf("复核物料 %s 的提前期：设定 %d 天，最近 %d 次实际 %s 天。", line.Material, reason.Evidence[0].LeadDays, len(parts), strings.Join(parts, "、"))
	default:
		return "没有找到依据，需要人工核对。已查过库存、采购、计划订单、工程变更和到货记录。"
	}
	if reason.Covers == 0 {
		text += "这些数量已用于其他订单，不能补上这个缺口。"
	}
	return text
}

// notUnderway is the part of a shortage that no document covers yet.
func notUnderway(line *model.Line) model.Qty {
	missing := line.Short
	for _, r := range line.Reasons {
		if r.Code == model.StockUnavailable || r.Code == model.PurchaseLate || r.Code == model.NotPurchased {
			missing -= r.Covers
		}
	}
	return missing
}

func releaseStock(e model.Evidence, amount string) string {
	action, state := "催检", "待检"
	document := "催检验单"
	if e.Kind == model.ByFreeze {
		action, state = "处理", "冻结"
		document = "处理冻结单"
	}
	if e.Number != "" {
		return fmt.Sprintf("%s %s（%s）", document, e.Number, amount)
	}
	place := "仓库 " + e.Warehouse
	if e.Lot != "" {
		place += " 批号 " + e.Lot
	}
	return fmt.Sprintf("%s%s 的%s库存（%s，无单据号）", action, place, state, amount)
}

func hurry(base model.Date, line *model.Line, purchases []model.Evidence) string {
	var missing, coming []string
	for _, e := range purchases {
		switch {
		case e.Date < base:
			missing = append(missing, fmt.Sprintf("%s 已过预计到货日 %d 天", e.Number, e.Days))
		case line.Overdue:
			coming = append(coming, fmt.Sprintf("%s（预计 %s）", e.Number, e.Date))
		default:
			coming = append(coming, fmt.Sprintf("%s 提前 %d 天", e.Number, e.Days))
		}
	}
	text := ""
	if len(missing) > 0 {
		text = "采购订单 " + strings.Join(missing, "、") + "，向供应商确认到货日期。"
	}
	switch {
	case len(coming) == 0:
	case line.Overdue:
		text += "需求日期已过，催采购订单 " + strings.Join(coming, "、") + "尽快到货。"
	default:
		text += fmt.Sprintf("催采购订单 %s，不晚于 %s 到货。", strings.Join(coming, "、"), line.NeedDate)
	}
	return text
}
