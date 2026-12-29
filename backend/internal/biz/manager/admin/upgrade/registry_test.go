package upgrade

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	adminv1 "github.com/liujitcn/kratos-kube/backend/api/gen/go/manager/admin/v1"
)

// TestRegistryVersions 验证分页查询、正式版本范围、项目隔离及按清单摘要固定目标镜像。
func TestRegistryVersions(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/team/server/tags/list":
			if r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/team/server/tags/list?last=1.2.8>; rel="next"`)
				if _, err := fmt.Fprint(w, `{"tags":["latest","v2.0.0","1.2.8","1.3.0"]}`); err != nil {
					t.Error(err)
				}
			} else {
				if _, err := fmt.Fprint(w, `{"tags":["1.2.10","1.2.11-rc.1"]}`); err != nil {
					t.Error(err)
				}
			}
		case "/v2/team/server/manifests/1.2.10":
			w.Header().Set("Content-Type", "application/vnd.oci.image.manifest.v1+json")
			w.Header().Set("Docker-Content-Digest", digest)
			w.Header().Set("Content-Length", "123")
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	transport := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = transport })
	repo := strings.TrimPrefix(server.URL, "https://") + "/team/server"
	path := t.TempDir() + "/upgrade.json"
	err := os.WriteFile(path, []byte(fmt.Sprintf(`{"projects":{"12/7":{"%s":{}}}}`, repo)), 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBE_UPGRADE_CONFIG", path)
	if _, err = OpenSource(12, 8, repo+":1.2.3"); err == nil {
		t.Fatal("跨项目读取仓库")
	}
	var source *Source
	source, err = OpenSource(12, 7, repo+":1.2.3@"+digest)
	if err != nil {
		t.Fatal(err)
	}
	var tag, image string
	tag, image, err = source.Latest(t.Context(), "patch")
	if err != nil || tag != "1.2.10" || image != repo+":1.2.10@"+digest {
		t.Fatalf("检测失败: %s %s %v", tag, image, err)
	}
	tags := []string{"v1.2.4", "1.3.0", "1.9.0-rc.2", "2.0.0", "latest"}
	for scope, expected := range map[string]string{"patch": "v1.2.4", "minor": "1.3.0", "major": "2.0.0"} {
		if got := latestTag("1.2.3", "1.2.3", scope, tags); got != expected {
			t.Fatalf("%s: %s", scope, got)
		}
	}
}

// TestUpgradeWindow 验证跨天窗口、配置上下界和空窗口。
func TestUpgradeWindow(t *testing.T) {
	p := &adminv1.ClusterServiceUpgradePolicy{Enabled: true, Workload: "api", Container: "api", IntervalMinutes: 10, TimeoutSeconds: 300, Scope: "patch", WindowStart: "23:00", WindowEnd: "02:00"}
	if Validate(p) != nil {
		t.Fatal("跨天窗口无效")
	}
	for hour, want := range map[int]bool{22: false, 23: true, 1: true, 2: false} {
		if InWindow(p, time.Date(2026, 1, 1, hour, 0, 0, 0, time.UTC)) != want {
			t.Fatalf("时间边界错误 %d", hour)
		}
	}
	p.WindowEnd = ""
	if Validate(p) == nil {
		t.Fatal("允许单侧时间窗口")
	}
	p.WindowStart = ""
	if !InWindow(p, time.Now()) {
		t.Fatal("空窗口应允许执行")
	}
	p.TimeoutSeconds = 0
	if Validate(p) == nil {
		t.Fatal("允许无效超时")
	}
}
