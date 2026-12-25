package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/kingdee"
	"github.com/flipped-aurora/gin-vue-admin/server/service/integration/connectors/transport"
)

// errStepFailed means the failed step has already been printed.
var errStepFailed = errors.New("smoke step failed")

// minPagingRows is one more than a page, so fewer rows prove nothing.
const minPagingRows = 1001

// documents is the part of the Kingdee client the steps use.
type documents interface {
	TestConnection(ctx context.Context) error
	LoginCount() int
	Query(ctx context.Context, q kingdee.BillQuery) ([][]any, error)
	Create(ctx context.Context, req kingdee.CreateRequest) (kingdee.Ref, bool, error)
	Update(ctx context.Context, req kingdee.UpdateRequest) (kingdee.Ref, error)
	Submit(ctx context.Context, form kingdee.Form, numbers []string) error
	Audit(ctx context.Context, form kingdee.Form, numbers []string) error
	UnAudit(ctx context.Context, form kingdee.Form, numbers []string) error
	Statuses(ctx context.Context, form kingdee.Form, numbers []string) (map[string][]string, error)
}

// writeSpec describes the test document.
type writeSpec struct {
	Form          string         `json:"form"`
	KeyField      string         `json:"keyField"`
	NumberField   string         `json:"numberField"`
	ExternalField string         `json:"externalField"`
	EntryKeyField string         `json:"entryKeyField"`
	UpdateField   string         `json:"updateField"`
	UpdateValue   string         `json:"updateValue"`
	Model         map[string]any `json:"model"`
}

func readWriteSpec(path string) (*writeSpec, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("文件打不开")
	}
	defer file.Close()
	var spec writeSpec
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(&spec); err != nil {
		return nil, fmt.Errorf("JSON 不正确：%w", err)
	}
	if spec.Form == "" || spec.ExternalField == "" || spec.UpdateField == "" || spec.UpdateValue == "" || len(spec.Model) == 0 {
		return nil, errors.New("form、externalField、updateField、updateValue、model 都必须填写")
	}
	if spec.KeyField == "" {
		spec.KeyField = "FID"
	}
	return &spec, nil
}

type smoke struct {
	ctx     context.Context
	out     io.Writer
	client  documents
	options options

	externalNo string
	created    []string // documents to delete by hand
	uncertain  bool     // a save may have gone through unseen
}

// runSteps uses second, another client for the same connection, only to see
// whether two sessions of one user can coexist.
func runSteps(ctx context.Context, out io.Writer, client, second documents, accountID string, o options, now time.Time) error {
	if o.spec != nil && o.confirmAccount != accountID {
		return publicError{errors.New("--confirm-account 与连接配置的账套 ID 不一致，没有执行任何操作")}
	}
	s := &smoke{ctx: ctx, out: out, client: client, options: o, externalNo: "SMOKE-" + now.Format("20060102150405")}
	defer s.printCleanup()

	if err := s.step("登录", func() (string, error) { return "", client.TestConnection(ctx) }); err != nil {
		return err
	}
	if err := s.step("分页查询", s.checkPaging); err != nil {
		return err
	}
	if err := s.step("同一用户两个会话", func() (string, error) {
		before := client.LoginCount()
		if err := second.TestConnection(ctx); err != nil {
			return "", err
		}
		if _, err := client.Query(ctx, kingdee.BillQuery{FormID: o.queryForm, FieldKeys: o.queryKey, FilterString: o.queryFilter, OrderString: o.queryKey + " ASC"}); err != nil {
			return "", err
		}
		if client.LoginCount() != before {
			return "会互相踢下线：第二个会话登录后，第一个会话失效并重新登录", nil
		}
		return "没有互相踢下线", nil
	}); err != nil {
		return err
	}
	if o.spec == nil {
		return nil
	}
	return s.write(o.spec)
}

func (s *smoke) step(name string, do func() (string, error)) error {
	start := time.Now()
	detail, err := do()
	elapsed := time.Since(start).Round(time.Millisecond)
	if err != nil {
		if class := transport.ClassOf(err); class != "" {
			detail = fmt.Sprintf("类别=%s 错误码=%d %s", class, transport.CodeOf(err), err)
		} else {
			detail = err.Error()
		}
		fmt.Fprintf(s.out, "[失败] %s（%s）%s\n", name, elapsed, detail)
		return errStepFailed
	}
	fmt.Fprintf(s.out, "[通过] %s（%s）%s\n", name, elapsed, detail)
	return nil
}

func (s *smoke) printCleanup() {
	if len(s.created) > 0 {
		fmt.Fprintf(s.out, "请在金蝶删除测试单据 %s\n", strings.Join(s.created, "、"))
	}
	if s.uncertain {
		fmt.Fprintf(s.out, "可能已经建单，请在金蝶按外部单号 %s 查找并删除\n", s.externalNo)
	}
}

func (s *smoke) checkPaging() (string, error) {
	o := s.options
	rows, err := s.client.Query(s.ctx, kingdee.BillQuery{FormID: o.queryForm, FieldKeys: o.queryKey, FilterString: o.queryFilter, OrderString: o.queryKey + " ASC"})
	if err != nil {
		return "", err
	}
	distinct := map[string]bool{}
	for _, row := range rows {
		distinct[kingdee.CellString(row, 0)] = true
	}
	detail := fmt.Sprintf("共 %d 行，去重后 %d 行；请与金蝶界面的总数核对", len(rows), len(distinct))
	if len(distinct) != len(rows) {
		return "", errors.New(detail)
	}
	if len(rows) < minPagingRows {
		detail += fmt.Sprintf("。数据不足 %d 条，不能证明分页正确", minPagingRows)
	}
	return detail, nil
}

func (s *smoke) write(spec *writeSpec) error {
	form := kingdee.Form{ID: spec.Form, KeyField: spec.KeyField, NumberField: spec.NumberField}
	request := kingdee.CreateRequest{Form: form, ExternalField: spec.ExternalField, ExternalNo: s.externalNo, Model: spec.Model}
	var ref kingdee.Ref
	if err := s.step("新增", func() (string, error) {
		got, created, err := s.create(request)
		if err != nil {
			return "", err
		}
		if !created {
			return "", fmt.Errorf("外部单号 %s 已存在，请稍后重试", s.externalNo)
		}
		ref = got
		return fmt.Sprintf("单号 %s，内码 %s，外部单号 %s", ref.Number, ref.ID, s.externalNo), nil
	}); err != nil {
		return err
	}
	if err := s.step("重复新增", func() (string, error) {
		got, created, err := s.create(request)
		if err != nil {
			return "", err
		}
		if created || got.ID != ref.ID {
			return "", fmt.Errorf("得到了另一张单据 %s", got.Number)
		}
		return "返回同一张单据", nil
	}); err != nil {
		return err
	}
	if err := s.step("更新", func() (string, error) { return s.update(form, ref, spec) }); err != nil {
		return err
	}
	if !s.options.audit {
		return nil
	}
	for _, change := range []struct {
		name   string
		run    func(context.Context, kingdee.Form, []string) error
		wanted []string
	}{
		{"提交", s.client.Submit, []string{"B", "C"}},
		{"审核", s.client.Audit, []string{"C"}},
		{"反审核", s.client.UnAudit, []string{"A", "D"}},
	} {
		if err := s.step(change.name, func() (string, error) {
			numbers := []string{ref.Number}
			if err := change.run(s.ctx, form, numbers); err != nil {
				return "", err
			}
			statuses, err := s.client.Statuses(s.ctx, form, numbers)
			if err != nil {
				return "", err
			}
			got := statuses[ref.Number]
			if len(got) != 1 || !slices.Contains(change.wanted, got[0]) {
				return "", fmt.Errorf("操作返回成功，但状态为 %s，应为 %s", strings.Join(got, "、"), strings.Join(change.wanted, " 或 "))
			}
			return "状态为 " + got[0], nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// create also remembers what has to be deleted by hand.
func (s *smoke) create(request kingdee.CreateRequest) (kingdee.Ref, bool, error) {
	ref, created, err := s.client.Create(s.ctx, request)
	if transport.ClassOf(err) == transport.ClassUnknown {
		s.uncertain = true
	}
	if err == nil && created {
		s.created = append(s.created, ref.Number)
	}
	return ref, created, err
}

func (s *smoke) update(form kingdee.Form, ref kingdee.Ref, spec *writeSpec) (string, error) {
	before, err := s.countEntries(spec)
	if err != nil {
		return "", err
	}
	if _, err := s.client.Update(s.ctx, kingdee.UpdateRequest{Form: form, ID: ref.ID, Fields: []string{spec.UpdateField}, Model: map[string]any{spec.UpdateField: spec.UpdateValue}}); err != nil {
		return "", err
	}
	rows, err := s.queryDocument(spec, spec.UpdateField)
	if err != nil {
		return "", err
	}
	if len(rows) == 0 || kingdee.CellString(rows[0], 1) != spec.UpdateValue {
		return "", fmt.Errorf("操作返回成功，但 %s 没有变为新值", spec.UpdateField)
	}
	after, err := s.countEntries(spec)
	if err != nil {
		return "", err
	}
	if after != before {
		return "", fmt.Errorf("分录行数由 %d 变为 %d", before, after)
	}
	if spec.EntryKeyField == "" {
		return "字段已更新；没有填写 entryKeyField，未检查分录", nil
	}
	return fmt.Sprintf("字段已更新，分录仍为 %d 行", after), nil
}

func (s *smoke) countEntries(spec *writeSpec) (int, error) {
	if spec.EntryKeyField == "" {
		return 0, nil
	}
	rows, err := s.queryDocument(spec, spec.EntryKeyField)
	return len(rows), err
}

// queryDocument reads one field of the test document.
func (s *smoke) queryDocument(spec *writeSpec, field string) ([][]any, error) {
	return s.client.Query(s.ctx, kingdee.BillQuery{
		FormID:       spec.Form,
		FieldKeys:    spec.KeyField + "," + field,
		FilterString: spec.ExternalField + " = '" + s.externalNo + "'",
		OrderString:  spec.KeyField + " ASC",
	})
}
