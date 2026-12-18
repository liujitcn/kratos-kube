package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
	commonv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/common/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// TestParseIssueID 验证 Issue 稳定标识只接受受支持的来源和正整数主键。
func TestParseIssueID(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		source string
		id     int64
		valid  bool
	}{
		{name: "alert", value: "alert:12", source: "alert", id: 12, valid: true},
		{name: "resource", value: "resource:7", source: "resource", id: 7, valid: true},
		{name: "assessment", value: "assessment:3", source: "assessment", id: 3, valid: true},
		{name: "unknown source", value: "event:1"},
		{name: "zero", value: "alert:0"},
		{name: "not number", value: "alert:x"},
		{name: "missing separator", value: "alert"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source, id, err := parseIssueID(test.value)
			if test.valid {
				if err != nil || source != test.source || id != test.id {
					t.Fatalf("parseIssueID(%q) = %q, %d, %v", test.value, source, id, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("parseIssueID(%q) expected error", test.value)
			}
		})
	}
}

// TestIssueFingerprintSeparatesScope 验证指纹包含租户、项目、集群和资源诊断边界。
func TestIssueFingerprintSeparatesScope(t *testing.T) {
	base := issueFingerprint(1, 2, 3, "uid-1", " Pod ", 1, " CrashLoopBackOff ")
	if base != issueFingerprint(1, 2, 3, "uid-1", "pod", 1, "crashloopbackoff") {
		t.Fatal("fingerprint should normalize kind and code")
	}
	for _, change := range []struct {
		name     string
		tenant   int64
		project  int64
		cluster  int64
		uid      string
		kind     string
		category int32
		code     string
	}{
		{name: "tenant", tenant: 2, project: 2, cluster: 3, uid: "uid-1", kind: "pod", category: 1, code: "crashloopbackoff"},
		{name: "project", tenant: 1, project: 3, cluster: 3, uid: "uid-1", kind: "pod", category: 1, code: "crashloopbackoff"},
		{name: "cluster", tenant: 1, project: 2, cluster: 4, uid: "uid-1", kind: "pod", category: 1, code: "crashloopbackoff"},
		{name: "uid", tenant: 1, project: 2, cluster: 3, uid: "uid-2", kind: "pod", category: 1, code: "crashloopbackoff"},
		{name: "kind", tenant: 1, project: 2, cluster: 3, uid: "uid-1", kind: "deployment", category: 1, code: "crashloopbackoff"},
		{name: "category", tenant: 1, project: 2, cluster: 3, uid: "uid-1", kind: "pod", category: 2, code: "crashloopbackoff"},
		{name: "code", tenant: 1, project: 2, cluster: 3, uid: "uid-1", kind: "pod", category: 1, code: "imagepullbackoff"},
	} {
		t.Run(change.name, func(t *testing.T) {
			value := issueFingerprint(change.tenant, change.project, change.cluster, change.uid, change.kind, change.category, change.code)
			if value == base {
				t.Fatalf("fingerprint collision for %s", change.name)
			}
		})
	}
}

// TestSortIssueCandidates 验证 Issue 按严重度、观测时间和稳定 ID 排序。
func TestSortIssueCandidates(t *testing.T) {
	older := time.Date(2026, time.December, 17, 8, 0, 0, 0, time.UTC)
	newer := older.Add(time.Minute)
	items := []issueCandidate{
		{issue: &adminv1.Issue{Id: "resource:2", Severity: commonv1.Severity_SEVERITY_WARNING, LastObservedAt: formatTime(newer)}},
		{issue: &adminv1.Issue{Id: "alert:3", Severity: commonv1.Severity_SEVERITY_CRITICAL, LastObservedAt: formatTime(older)}},
		{issue: &adminv1.Issue{Id: "alert:1", Severity: commonv1.Severity_SEVERITY_WARNING, LastObservedAt: formatTime(newer)}},
	}
	sortIssueCandidates(items)
	got := []string{items[0].issue.GetId(), items[1].issue.GetId(), items[2].issue.GetId()}
	want := []string{"alert:3", "alert:1", "resource:2"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sorted IDs = %v, want %v", got, want)
		}
	}
}

// TestLimitEvidenceSummaryPreservesUTF8 验证摘要预算不会截断成非法 UTF-8。
func TestLimitEvidenceSummaryPreservesUTF8(t *testing.T) {
	value := strings.Repeat("故障", maxEvidenceSummaryBytes)
	got := limitEvidenceSummary(value)
	if len(got) > maxEvidenceSummaryBytes || !utf8.ValidString(got) {
		t.Fatalf("summary length or encoding invalid: %d", len(got))
	}
}

// TestContextLimitReason 验证调查上下文的截断原因可被客户端稳定识别。
func TestContextLimitReason(t *testing.T) {
	if got := contextLimitReason(false, 1, 1, 1, 1); got != "" {
		t.Fatalf("unlimited context reason = %q", got)
	}
	if got := contextLimitReason(true, 1, 1, 1, 100); got != "max_items" {
		t.Fatalf("item limit reason = %q", got)
	}
	if got := contextLimitReason(true, 1, 100, 100, 100); got != "max_bytes" {
		t.Fatalf("byte limit reason = %q", got)
	}
}

// TestIssueContextMarkdown 验证 Markdown 导出包含免责声明、覆盖状态和证据摘要。
func TestIssueContextMarkdown(t *testing.T) {
	content := issueContextMarkdown(&adminv1.IssueContext{
		Issue: &adminv1.Issue{
			Id:              "issue:7",
			Namespace:       "default",
			Kind:            "Pod",
			Name:            "web-0",
			LatestSummary:   "容器重启次数异常",
			LastObservedAt:  "2026-12-17T10:00:00Z",
			LifecycleStatus: adminv1.IssueLifecycleStatus_ISSUE_LIFECYCLE_STATUS_ACTIVE,
			Severity:        commonv1.Severity_SEVERITY_WARNING,
		},
		Evidence: []*adminv1.IssueEvidence{{Type: "event", Source: "resource_event", SourceRef: "event:8", Summary: "Back-off restarting failed container"}},
		Coverage: &adminv1.IssueCoverage{Complete: true, GeneratedAt: "2026-12-17T10:00:01Z"},
	})
	for _, want := range []string{
		"本文件仅包含平台已授权、已脱敏且受预算限制的证据，不代表 AI 已完成诊断。",
		"- Complete: true",
		"### event · resource_event",
		"Back-off restarting failed container",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("Markdown export does not contain %q: %s", want, content)
		}
	}
}

// TestIssueContextJSON 验证 JSON 导出使用稳定的 proto 字段名并包含 coverage。
func TestIssueContextJSON(t *testing.T) {
	payload, err := (protojson.MarshalOptions{Indent: "  ", UseProtoNames: true}).Marshal(&adminv1.IssueContext{
		Issue:    &adminv1.Issue{Id: "issue:7"},
		Coverage: &adminv1.IssueCoverage{Truncated: true, LimitedBy: "max_items"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]json.RawMessage
	if err = json.Unmarshal(payload, &document); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"issue", "coverage"} {
		if _, ok := document[key]; !ok {
			t.Fatalf("JSON export does not contain %q: %s", key, payload)
		}
	}
	var coverage map[string]json.RawMessage
	if err = json.Unmarshal(document["coverage"], &coverage); err != nil {
		t.Fatal(err)
	}
	var truncated bool
	if err = json.Unmarshal(coverage["truncated"], &truncated); err != nil || !truncated {
		t.Fatalf("JSON export truncated = %v, want true", string(coverage["truncated"]))
	}
	var limitedBy string
	if err = json.Unmarshal(coverage["limited_by"], &limitedBy); err != nil || limitedBy != "max_items" {
		t.Fatalf("JSON export limited_by = %v, want max_items", string(coverage["limited_by"]))
	}
}

// TestSafeExportName 验证导出文件名不携带路径分隔符或不可控字符。
func TestSafeExportName(t *testing.T) {
	if got := safeExportName("../issue:7?x"); got != "issue7x" {
		t.Fatalf("safeExportName() = %q, want %q", got, "issue7x")
	}
	if got := safeExportName("../"); got != "export" {
		t.Fatalf("safeExportName() empty = %q, want export", got)
	}
}

// TestExportIssueContextRejectsInvalidFormat 验证非法格式不会触发底层 Issue 查询。
func TestExportIssueContextRejectsInvalidFormat(t *testing.T) {
	_, err := (&IssueCase{}).ExportIssueContext(context.Background(), &adminv1.ExportIssueContextRequest{Id: "issue:7", Format: "yaml"})
	if err == nil || !strings.Contains(err.Error(), "导出格式必须为json或markdown") {
		t.Fatalf("invalid format error = %v", err)
	}
}
