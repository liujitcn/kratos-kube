package datasource

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/liujitcn/kube-kit/cost"
)

// TestNamespaceCosts 验证共享成本数据源只返回对应集群并按命名空间归集。
func TestNamespaceCosts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/allocation" || r.URL.Query().Get("aggregate") != "cluster,namespace,controller" {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
		_, err := w.Write([]byte(`{"code":200,"data":[{"a":{"properties":{"cluster":"allowed","namespace":"dev","controller":"a"},"cpuCost":3,"ramCost":4},"b":{"properties":{"cluster":"allowed","namespace":"dev","controller":"b"},"cpuCost":5,"pvCost":2},"other":{"properties":{"cluster":"other","namespace":"dev"},"cpuCost":99}}]}`))
		if err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	source := Source{Endpoint: server.URL, ClusterScopeType: 2, ClusterLabel: "cluster", ClusterLabelValue: "allowed"}
	client, err := source.Open(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var items []cost.Allocation
	items, err = (cost.Client{Endpoint: client.Endpoint, HTTP: client.HTTP}).Query(t.Context(), time.Now().Add(-time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var rows []cost.Row
	rows, err = NamespaceCosts(source, items, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].CPU != 8 || rows[0].Total != 14 {
		t.Fatalf("unexpected costs: %#v", rows)
	}
	source.ClusterLabel = "custom"
	if _, err = NamespaceCosts(source, items, ""); err == nil {
		t.Fatal("custom shared label must fail")
	}
}
