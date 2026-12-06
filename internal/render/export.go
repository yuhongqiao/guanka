package render

import (
	"bytes"
	"encoding/csv"
	"html/template"
	"strconv"
	"strings"

	"guanka/internal/domain"
)

// DeliveryDoc is the printable delivery list. Text is already the words to show.
type DeliveryDoc struct {
	Project       string
	ProjectName   string
	Version       string
	Scope         string
	Plan          []string
	Released      int
	InProgress    int
	Skipped       int
	Rows          []DeliveryRow
	HasBaseline   bool
	BaselineName  string
	BaselineAt    string
	BaselineDocs  []string
	BaselineLine  string
	Removed       []DeliveryRemovalDoc
	LeftoverLines []string
	CompanyName   string
}

// DeliveryRemovalDoc is one requirement moved out of the version.
type DeliveryRemovalDoc struct {
	Code   string
	Name   string
	To     string
	Reason string
	At     string
}

// DeliveryRow is one requirement. Phases are the six status labels, in phase order.
type DeliveryRow struct {
	Code         string
	Name         string
	Class        string
	Phases       []string
	DoneTasks    int
	Built        string
	Evidence     string
	Links        []string
	CaseCount    int
	Rate         string
	OpenBugs     int
	Deployments  string
	Boundaries   string
	Appended     string
	AppendReason string
}

// ReviewDoc is the printable acceptance form.
type ReviewDoc struct {
	Project             string
	ProjectName         string
	Version             string
	Phase               string
	Status              string
	Applicant           string
	RequestedAt         string
	SelfCheck           string
	Issues              string
	Deadline            string
	ShowLeftovers       bool
	Items               []ReviewItemDoc
	Criteria            []ReviewCriterionRow
	Votes               []ReviewVoteDoc
	ShowVersionLeftover bool
	VersionLeftovers    []string
	ShowTesting         bool
	ApprovedHeading     string
	ApprovedLines       []string
	CurrentHeading      string
	CurrentLines        []string
	ShowFileSync        bool   // a covered requirement lists repository files
	FileSyncAt          string // that sync's clock, or — when the time is missing
	SyncFailedAt        string // a later failed sync; empty when the latest sync worked
	CompanyName         string
}

// ReviewCriterionRow is one gate or acceptance line, with one cell per approver.
type ReviewCriterionRow struct {
	Text  string
	Cells []string
}

// ReviewItemDoc is one requirement covered by the review.
type ReviewItemDoc struct {
	Code  string
	Name  string
	Links []string
	Files []ReviewFileDoc
}

// ReviewFileDoc is one repository file listed under a requirement.
// Note is empty when the file is unchanged.
type ReviewFileDoc struct {
	Label  string
	Commit string
	Note   string
}

// ReviewVoteDoc is one approver's ballot.
type ReviewVoteDoc struct {
	Name         string
	Conclusion   string
	Comment      string
	VotedAt      string
	Issues       string
	Deadline     string
	ShowLeftover bool
	Checks       []ReviewCheckDoc
}

// ReviewCheckDoc is one criterion judgment.
type ReviewCheckDoc struct {
	Text   string
	Result string
}

// DeliveryHTML renders a printable page. User text is escaped. Only http(s) links become hrefs.
func DeliveryHTML(doc DeliveryDoc) ([]byte, error) {
	var buf bytes.Buffer
	if err := deliveryTpl.Execute(&buf, doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DeliveryCSV renders the same rows. The file starts with a UTF-8 BOM so a spreadsheet opens the Chinese headers.
func DeliveryCSV(doc DeliveryDoc) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	header := []string{"需求编号", "名称", "归类", "需求", "原型", "方案", "开发", "测试", "上线", "已完成任务", "完成依据", "链接", "用例数", "通过率", "未关闭缺陷", "部署", "边界", "交付基线", "需求说明版本", "原型版本", "开发方案版本", "测试方案版本", "追加", "追加原因", "基线说明"}
	if err := w.Write(header); err != nil {
		return nil, err
	}
	for _, row := range doc.Rows {
		phases := make([]string, 6)
		for i := 0; i < 6 && i < len(row.Phases); i++ {
			phases[i] = row.Phases[i]
		}
		done := strconv.Itoa(row.DoneTasks)
		if row.Built != "" {
			done = row.Built
		}
		name := doc.BaselineName
		if name == "" {
			name = "先打基线"
		}
		versions := doc.BaselineDocs
		if len(versions) < 4 {
			padded := []string{"—", "—", "—", "—"}
			copy(padded, versions)
			versions = padded
		}
		record := []string{
			row.Code, row.Name, row.Class,
			phases[0], phases[1], phases[2], phases[3], phases[4], phases[5],
			done, row.Evidence, strings.Join(row.Links, " "),
			strconv.Itoa(row.CaseCount), row.Rate, strconv.Itoa(row.OpenBugs),
			row.Deployments, row.Boundaries,
			name, versions[0], versions[1], versions[2], versions[3],
			row.Appended, row.AppendReason, doc.BaselineLine,
		}
		if err := w.Write(record); err != nil {
			return nil, err
		}
	}
	if err := w.Write([]string{"本版本移出的需求", "编号", "名称", "移到", "原因", "日期"}); err != nil {
		return nil, err
	}
	for _, item := range doc.Removed {
		if err := w.Write([]string{"移出", item.Code, item.Name, item.To, item.Reason, item.At}); err != nil {
			return nil, err
		}
	}
	if err := w.Write([]string{"遗留", "类型", "编号", "名称"}); err != nil {
		return nil, err
	}
	for _, line := range doc.LeftoverLines {
		if err := w.Write([]string{"遗留", line}); err != nil {
			return nil, err
		}
	}
	if err := w.Write([]string{"计划"}); err != nil {
		return nil, err
	}
	for _, line := range doc.Plan {
		if err := w.Write([]string{line}); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

// ReviewHTML renders a printable acceptance form with signature and date lines.
func ReviewHTML(doc ReviewDoc) ([]byte, error) {
	var buf bytes.Buffer
	if err := reviewTpl.Execute(&buf, doc); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func safeURL(raw string) template.URL {
	if !domain.AcceptArtifactLink(raw) {
		return ""
	}
	return template.URL(raw)
}

var funcs = template.FuncMap{"safeURL": safeURL}

const pageCSS = `html,body{background:#fff;color-scheme:light}body{font:14px/1.5 sans-serif;color:#1c1917;margin:24px}
h1{font-size:20px;margin:0 0 8px} h2{font-size:16px;margin:24px 0 8px}
table{border-collapse:collapse;width:100%} th,td{text-align:left;padding:6px 8px;border-bottom:1px solid #e7e5e4;vertical-align:top}
.muted{color:#57534e} .line{border-bottom:1px solid #1c1917;height:28px;margin:8px 0 16px}
a{color:#0f766e} @media print { body{margin:0} }`

const deliverySrc = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>{{.ProjectName}} {{.Version}} 交付清单 / Delivery</title>
<style>` + pageCSS + `</style></head><body>
{{if .CompanyName}}<p>{{.CompanyName}}</p>{{end}}
<h1>{{.ProjectName}}（{{.Project}}）{{.Version}} 交付清单 / Delivery list</h1>
<p>交付基线 / Delivery baseline：{{if .HasBaseline}}{{.BaselineName}}{{if .BaselineAt}}（{{.BaselineAt}}）{{end}}{{else}}先打基线 / Take a baseline first{{end}} · {{.BaselineLine}}</p>
<p class="muted">范围 / Scope：{{.Scope}}</p>
<p>已上线 / Released {{.Released}} · 进行中 / In progress {{.InProgress}} · 不做 / Skipped {{.Skipped}}</p>
<h2>计划 / Plan</h2>
<ul>{{range .Plan}}<li>{{.}}</li>{{end}}</ul>
<h2>需求 / Requirements</h2>
<table><thead><tr>
<th>需求 / Requirement</th><th>归类 / Class</th><th>阶段 / Phases</th><th>实现 / Built</th><th>验证 / Checked</th><th>部署 / Deployed</th><th>边界 / Boundary</th>
</tr></thead><tbody>
{{range .Rows}}<tr>
<td>{{.Code}} {{.Name}}{{if .Appended}} 追加{{if .AppendReason}}（{{.AppendReason}}）{{end}}{{end}}</td>
<td>{{.Class}}</td>
<td>{{range .Phases}}{{.}} {{end}}</td>
<td>{{if .Built}}{{.Built}}{{else}}任务 {{.DoneTasks}}{{end}}<br>{{.Evidence}}<br>{{range .Links}}{{if safeURL .}}<a href="{{safeURL .}}">{{.}}</a> {{end}}{{end}}</td>
<td>用例 {{.CaseCount}} · 通过率 {{.Rate}} · 缺陷 {{.OpenBugs}}</td>
<td>{{.Deployments}}</td>
<td>{{.Boundaries}}</td>
</tr>{{end}}
</tbody></table>
<h2>本版本移出的需求 / Moved out</h2>
{{if .Removed}}<table><thead><tr><th>编号 / Code</th><th>名称 / Name</th><th>移到 / To</th><th>原因 / Reason</th><th>日期 / Date</th></tr></thead><tbody>
{{range .Removed}}<tr><td>{{.Code}}</td><td>{{.Name}}</td><td>{{.To}}</td><td>{{.Reason}}</td><td>{{.At}}</td></tr>{{end}}
</tbody></table>{{else}}<p>无 / None</p>{{end}}
<h2>遗留 / Leftovers</h2>
<ul>{{range .LeftoverLines}}<li>{{.}}</li>{{end}}</ul>
<h2>签字 / Signature</h2>
<p>甲方签字 / Client</p>
<div class="line"></div>
<p>日期 / Date</p>
<div class="line"></div>
<p>乙方签字 / Supplier</p>
<div class="line"></div>
<p>日期 / Date</p>
<div class="line"></div>
</body></html>`

const reviewSrc = `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>{{.ProjectName}} {{.Version}} {{.Phase}} 验收单 / Acceptance</title>
<style>` + pageCSS + `</style></head><body>
{{if .CompanyName}}<p>{{.CompanyName}}</p>{{end}}
<h1>{{.ProjectName}}（{{.Project}}）验收单 / Acceptance form</h1>
<p>结论 / Conclusion：{{.Status}}</p>
<p>申请人 / Applicant：{{.Applicant}}{{if .RequestedAt}} · {{.RequestedAt}}{{end}}</p>
{{if .Votes}}<p>投票时间 / Voted：{{range $i, $v := .Votes}}{{if $i}}；{{end}}{{$v.Name}} {{if $v.VotedAt}}{{$v.VotedAt}}{{else}}—{{end}}{{end}}</p>{{end}}
<p>版本 / Version：{{.Version}} · 阶段 / Phase：{{.Phase}}</p>
<p>自查 / Self check：{{.SelfCheck}}</p>
<h2>覆盖需求 / Requirements</h2>
<ul>{{range .Items}}<li>{{.Code}} {{.Name}}{{range .Links}} {{if safeURL .}}<a href="{{safeURL .}}">{{.}}</a>{{end}}{{end}}{{if .Files}}<ul>{{range .Files}}<li>{{.Label}}{{if .Commit}} {{.Commit}}{{end}}{{if .Note}} {{.Note}}{{end}}</li>{{end}}</ul>{{end}}</li>{{end}}</ul>
{{if .ShowFileSync}}<p>文件状态按 {{.FileSyncAt}} 的同步比较 / File status compared with the sync at {{.FileSyncAt}}</p>{{end}}
{{if .SyncFailedAt}}<p>之后 {{.SyncFailedAt}} 的同步失败 / A later sync at {{.SyncFailedAt}} failed</p>{{end}}
<h2>过闸标准与验收标准 / Criteria</h2>
<table><thead><tr>
<th>标准 / Criterion</th>
{{range .Votes}}<th>{{.Name}}<br>{{if .VotedAt}}{{.VotedAt}}{{else}}—{{end}}</th>{{end}}
</tr></thead><tbody>
{{range .Criteria}}<tr><td>{{.Text}}</td>{{range .Cells}}<td>{{.}}</td>{{end}}</tr>{{end}}
</tbody></table>
<h2>验收人 / Approvers</h2>
{{range .Votes}}<section>
<p><strong>{{.Name}}</strong> {{.Conclusion}}</p>
<p>意见 / Comment：{{.Comment}}</p>
{{if .ShowLeftover}}<p>遗留 / Issues：{{.Issues}}　期限 / Deadline：{{.Deadline}}</p>{{end}}
</section>{{end}}
{{if .ShowLeftovers}}<h2>本次遗留 / Leftovers</h2>
<p>{{.Issues}}</p>
<p>期限 / Deadline：{{.Deadline}}</p>{{end}}
{{if .ShowVersionLeftover}}<h2>版本遗留 / Version leftovers</h2>
<ul>{{range .VersionLeftovers}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{if .ShowTesting}}<h2>测试 / Testing</h2>
{{if .ApprovedHeading}}<p>{{.ApprovedHeading}}</p><ul>{{range .ApprovedLines}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{if .CurrentHeading}}<p>{{.CurrentHeading}}</p>{{end}}
{{if .CurrentLines}}<ul>{{range .CurrentLines}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{end}}
<h2>签字 / Signature</h2>
<p>甲方签字 / Signed by</p>
<div class="line"></div>
<p>日期 / Date</p>
<div class="line"></div>
</body></html>`

var deliveryTpl = template.Must(template.New("delivery").Funcs(funcs).Parse(deliverySrc))
var reviewTpl = template.Must(template.New("review").Funcs(funcs).Parse(reviewSrc))
