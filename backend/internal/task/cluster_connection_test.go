package task

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kratos/kratos/v3/errors"
	"github.com/liujitcn/kratos-core/resource/i18n"
	projectI18n "github.com/liujitcn/kratos-kube/backend/internal/i18n"
	"github.com/liujitcn/kube-kit/client"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/rest"
)

// TestClusterIdentityReadFailure 验证集群身份读取失败经底座本地化后仍能区分权限和离线状态。
func TestClusterIdentityReadFailure(t *testing.T) {
	catalog, err := i18n.NewI18n("manager", projectI18n.Assets())
	if err != nil {
		t.Fatal(err)
	}
	for status, want := range map[int]int{403: 403, 503: 409} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "private-backend-detail", status)
		}))
		t.Cleanup(srv.Close)
		var kube *client.Client
		kube, err = client.New(&rest.Config{Host: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		_, err = ClusterIdentity(t.Context(), kube)
		if err == nil {
			t.Fatalf("集群返回 %d 时未阻止读取", status)
		}
		result := errors.FromError(i18n.LocalizeError(catalog, "en-US", "zh-CN", err))
		if int(result.Code) != want || strings.Contains(result.Message, "private-backend-detail") || result.Message == "" {
			t.Errorf("集群返回 %d，期望 %d，得到 %v", status, want, result)
		}
	}
}

// TestClusterReadError 验证集群异常不会泄露上游错误正文或触发平台会话失效。
func TestClusterReadError(t *testing.T) {
	for _, tc := range []struct {
		cause error
		want  int
	}{
		{apierrors.NewUnauthorized("private-detail"), 403},
		{apierrors.NewNotFound(schema.GroupResource{Resource: "pods"}, "private-detail"), 404},
		{&apierrors.StatusError{ErrStatus: metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonGone, Code: http.StatusGone, Message: "private-detail"}}, 409},
		{apierrors.NewTooManyRequests("private-detail", 2), 429},
		{apierrors.NewServiceUnavailable("private-detail"), 409},
	} {
		result := errors.FromError(clusterReadError(tc.cause))
		if int(result.Code) != tc.want || strings.Contains(result.Error(), "private-detail") {
			t.Errorf("期望 %d 和脱敏错误，得到 %v", tc.want, result)
		}
	}
}
