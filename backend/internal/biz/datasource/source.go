package datasource

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/liujitcn/gorm-kit/repository"
	"github.com/liujitcn/kratos-kit/sdk"
	"github.com/liujitcn/kratos-kit/secretcrypto"
	gendata "github.com/liujitcn/kratos-kube/backend/internal/data/gen/data"
	"github.com/liujitcn/kratos-kube/backend/internal/data/gen/models"
)

// Source 表示集群绑定的数据源与所属项目。
type Source struct {
	ClusterID, TenantID, ProjectID, CredentialID           int64
	ClusterName, Endpoint, ClusterLabel, ClusterLabelValue string
	ClusterScopeType                                       int
}

// Client 提供已配置的服务地址和认证 HTTP 客户端。
type Client struct {
	Endpoint *url.URL
	HTTP     *http.Client
}

// Open 校验服务地址并按所属项目加载数据源认证信息。
func (s Source) Open(ctx context.Context, repo *gendata.ClusterCredentialRepository) (Client, error) {
	endpoint, err := url.Parse(s.Endpoint)
	if err != nil || endpoint.Hostname() == "" || endpoint.User != nil || endpoint.RawQuery != "" || endpoint.Fragment != "" || (endpoint.Scheme != "https" && endpoint.Scheme != "http") {
		return Client{}, fmt.Errorf("数据源服务地址无效")
	}
	httpClient := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	if s.CredentialID > 0 {
		if endpoint.Scheme != "https" {
			return Client{}, fmt.Errorf("认证数据源必须使用 TLS")
		}
		q := repo.Query(ctx).ClusterCredential
		var credential *models.ClusterCredential
		credential, err = repo.Find(ctx, repository.Select(q.SecretData), repository.Where(q.ID.Eq(s.CredentialID), q.TenantID.Eq(s.TenantID), q.ProjectID.Eq(s.ProjectID), q.CredentialType.Eq(2), q.Status.Eq(1)))
		if err != nil {
			return Client{}, err
		}
		key := sdk.Runtime.GetKey()
		if key == nil {
			return Client{}, fmt.Errorf("凭据密钥不可用")
		}
		var values []byte
		values, err = key.Derive(ctx, "kratos-kube:cluster:credential")
		if err != nil {
			return Client{}, err
		}
		var raw string
		raw, err = secretcrypto.DecryptFieldEnvelope(values, fmt.Sprintf("cluster_credential:%d:%d:%d", s.TenantID, s.ProjectID, s.CredentialID), credential.SecretData)
		if err != nil {
			return Client{}, err
		}
		var auth sourceAuth
		err = json.Unmarshal([]byte(raw), &auth)
		if err != nil {
			return Client{}, err
		}
		httpClient.Transport = &auth
	}
	return Client{Endpoint: endpoint, HTTP: httpClient}, nil
}

type sourceAuth struct {
	Token    string `json:"token"`
	Username string `json:"username"`
	Password string `json:"password"`
}

// RoundTrip 为配置的数据源添加静态认证信息。
func (a *sourceAuth) RoundTrip(req *http.Request) (*http.Response, error) {
	request := req.Clone(req.Context())
	if a.Token != "" {
		request.Header.Set("Authorization", "Bearer "+a.Token)
	} else if a.Username != "" {
		request.SetBasicAuth(a.Username, a.Password)
	}
	return http.DefaultTransport.RoundTrip(request)
}
