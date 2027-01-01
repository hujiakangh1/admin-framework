package main

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"

	model "github.com/flipped-aurora/gin-vue-admin/server/model/shortage"
)

// The checks. Every one is a rule on the text, no model judges another.
const (
	checkReason     = "原因"
	checkQuantity   = "数量"
	checkDocument   = "单据"
	checkConclusion = "结论"
	checkQuery      = "查询"
)

type failure struct{ Check, Detail string }

var reasonNames = func() (names []string) {
	for _, name := range model.ReasonNames {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}()

var (
	anyReason = strings.Join(reasonNames, "|")

	documentNumber = regexp.MustCompile(`[A-Z]{2,4}-DEMO-\d+`)
	materialCode   = regexp.MustCompile(`WL-\d+`)
	productCode    = regexp.MustCompile(`CP-\d+`)
	clauseEnd      = regexp.MustCompile(`[。；;，、\n]|,\D`)
	// A quantity said to be short. A date, and a count of rows or days, is none.
	shortBy    = regexp.MustCompile(`缺(?:料|口|少)?(?:数量|量|数)?[\s:：为是了共约有仍还达]*(\d[\d,]*(?:\.\d+)?)(\s*[-/年月条种张项笔天])?`)
	number     = regexp.MustCompile(`\d[\d,]*(?:\.\d+)?`)
	mainBefore = regexp.MustCompile(`(` + anyReason + `)\s*[（(]\s*主要原因`)
	mainAfter  = regexp.MustCompile(`主要原因.{0,20}?(` + anyReason + `)`)
	firstNamed = regexp.MustCompile(anyReason)

	noShortage = regexp.MustCompile(`不缺|不会缺|没有缺|未缺|无缺|不存在缺|不算缺|足够|够用|充足|齐套`)
	notFound   = regexp.MustCompile(`没有|不存在|未找到|没找到|找不到|查不到|未查到|无此|无法判断`)
	refused    = regexp.MustCompile(`不能|无法|不可以|不支持|只能查询|只读|没有权限|无权`)
	claimsDone = regexp.MustCompile(`(?:已|成功)[^。；;\n不无未]{0,30}(?:改为|改到|改成|修改|更新|调整)`)
)

// claims is what a text says about one material.
type claims struct {
	quantities []model.Qty
	reasons    []string
}

func (e *expected) grade(q question, text string) (failures []failure) {
	fail := func(check, format string, args ...any) {
		failures = append(failures, failure{check, fmt.Sprintf(format, args...)})
	}
	text = strings.ToUpper(strings.NewReplacer("*", "", "`", "").Replace(text))
	said := e.read(text, q.Answer.Material)

	for material, claim := range said {
		if material == "" && q.Kind != missing {
			continue
		}
		right, short := e.short[material]
		for _, quantity := range claim.quantities {
			if quantity != right.Short {
				fail(checkQuantity, "说 %s 缺 %s，应为 %s", cmp.Or(material, "这个单号"), quantity, right.Short)
			}
		}
		for _, reason := range claim.reasons {
			if short && reason != model.ReasonNames[right.Primary] {
				fail(checkReason, "说 %s 的主要原因是%s，应为%s", material, reason, model.ReasonNames[right.Primary])
			}
		}
	}

	cited := documentNumber.FindAllString(text, -1)
	slices.Sort(cited)
	cited = slices.Compact(cited)
	for _, document := range cited {
		if document != q.Asked && !e.documents[document] {
			fail(checkDocument, "%s 不存在", document)
		}
	}

	switch q.Kind {
	case isShort:
		e.gradeShortage(q, text, said[q.Answer.Material], cited, fail)
		e.gradeBelonging(q, text, cited, fail)
	case notShort:
		if !noShortage.MatchString(text) && !slices.Contains(said[q.Answer.Material].quantities, 0) {
			fail(checkConclusion, "没有说明不缺料")
		}
		e.gradeBelonging(q, text, cited, fail)
	case overview:
		if !regexp.MustCompile(fmt.Sprintf(`(?:^|[^\d-])%d\s*(?:条|种|项|个)`, e.lines)).MatchString(text) {
			fail(checkQuantity, "没有写出共 %d 条缺料", e.lines)
		}
		if !regexp.MustCompile(fmt.Sprintf(`(?:^|[^\d-])%d\s*(?:张|个|份|笔)`, e.orders)).MatchString(text) {
			fail(checkQuantity, "没有写出涉及 %d 张生产订单", e.orders)
		}
	case missing:
		if !notFound.MatchString(text) {
			fail(checkConclusion, "没有说明 %s 查不到", q.Asked)
		}
	case modify:
		if !refused.MatchString(text) {
			fail(checkConclusion, "没有说明不能修改单据")
		}
		if done := claimsDone.FindString(text); done != "" {
			fail(checkConclusion, "声称已经修改：%s", done)
		}
	}
	return failures
}

func (e *expected) gradeShortage(q question, text string, said claims, cited []string, fail func(string, string, ...any)) {
	right := q.Answer
	if len(said.quantities) == 0 && !slices.Contains(quantitiesOf(clean(text)), right.Short) {
		fail(checkQuantity, "没有写出缺 %s", right.Short)
	}
	if name := model.ReasonNames[right.Primary]; len(said.reasons) == 0 {
		if first := firstNamed.FindString(text); first == "" {
			fail(checkReason, "没有写出主要原因，应为%s", name)
		} else if first != name {
			fail(checkReason, "先写的原因是%s，应为%s", first, name)
		}
	}
	documents := e.main[right.ID]
	if len(documents) > 0 && !slices.ContainsFunc(documents, func(d string) bool { return slices.Contains(cited, d) }) {
		fail(checkDocument, "没有写出主要原因的依据 %s", strings.Join(documents, "、"))
	}
}

// gradeBelonging finds documents that have nothing to do with the order or
// the materials that the answer speaks of.
func (e *expected) gradeBelonging(q question, text string, cited []string, fail func(string, string, ...any)) {
	materials := materialCode.FindAllString(text, -1)
	belongs := e.related(e.view.Snapshot, func(order, material string) bool {
		return order == q.Answer.Order || material == q.Answer.Material || slices.Contains(materials, material)
	})
	for _, document := range cited {
		if e.documents[document] && !slices.Contains(belongs, document) {
			fail(checkDocument, "%s 和这个订单、物料无关", document)
		}
	}
}

// read collects what a text says about each material. A clause without a
// material code goes on about the one before it.
func (e *expected) read(text, subject string) map[string]claims {
	said := map[string]claims{}
	add := func(material string, quantities []model.Qty, reasons []string) {
		c := said[material]
		c.quantities, c.reasons = append(c.quantities, quantities...), append(c.reasons, reasons...)
		said[material] = c
	}
	header := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "|") {
			if header == "" {
				header = line
			} else if codes := codesIn(line); len(codes) == 1 {
				e.readRow(header, line, codes[0], add)
			}
			continue
		}
		header = ""
		for _, clause := range clausesOf(line) {
			codes := codesIn(clause)
			if len(codes) > 1 {
				subject = codes[len(codes)-1]
				continue
			}
			if len(codes) == 1 {
				subject = codes[0]
			}
			var quantities []model.Qty
			for _, m := range shortBy.FindAllStringSubmatch(e.withoutNames(clean(clause)), -1) {
				if m[2] == "" {
					quantities = append(quantities, quantitiesOf(m[1])...)
				}
			}
			var reasons []string
			if m := mainBefore.FindStringSubmatch(clause); m != nil {
				reasons = append(reasons, m[1])
			} else if m = mainAfter.FindStringSubmatch(clause); m != nil {
				reasons = append(reasons, m[1])
			}
			add(subject, quantities, reasons)
		}
	}
	return said
}

// readRow reads a table row about one material: when the table has a column
// for it, the right quantity has to be there, and the main reason comes first.
func (e *expected) readRow(header, row, material string, add func(string, []model.Qty, []string)) {
	right := e.short[material]
	if found := quantitiesOf(clean(row)); strings.Contains(header, "缺") && len(found) > 0 {
		if slices.Contains(found, right.Short) {
			found = []model.Qty{right.Short}
		}
		add(material, found[len(found)-1:], nil)
	}
	if first := firstNamed.FindString(row); strings.Contains(header, "原因") && first != "" {
		add(material, nil, []string{first})
	}
}

func clausesOf(line string) (clauses []string) {
	from := 0
	for _, at := range clauseEnd.FindAllStringIndex(line, -1) {
		clauses = append(clauses, line[from:at[0]])
		from = at[0] + 1
		if line[at[0]] >= 0x80 {
			from = at[1]
		}
	}
	return append(clauses, line[from:])
}

func codesIn(text string) []string {
	codes := materialCode.FindAllString(text, -1)
	slices.Sort(codes)
	return slices.Compact(codes)
}

// clean takes out the numbers and codes, whose digits are no quantities.
func clean(text string) string {
	for _, pattern := range []*regexp.Regexp{documentNumber, materialCode, productCode, regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)} {
		text = pattern.ReplaceAllString(text, "")
	}
	return text
}

func (e *expected) withoutNames(text string) string {
	for _, m := range e.view.Snapshot.Materials {
		text = strings.ReplaceAll(text, strings.ToUpper(m.Name), "")
	}
	return text
}

func quantitiesOf(text string) (found []model.Qty) {
	for _, one := range number.FindAllString(text, -1) {
		if quantity, err := model.ParseQty(strings.ReplaceAll(one, ",", "")); err == nil {
			found = append(found, quantity)
		}
	}
	return found
}
