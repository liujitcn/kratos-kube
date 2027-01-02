package task

import (
	"fmt"
	"testing"
)

// TestKubeconfigConnection 验证仅接受可直接使用的静态认证配置和不含查询参数的地址。
func TestKubeconfigConnection(t *testing.T) {
	const config = `apiVersion: v1
kind: Config
current-context: test
clusters:
- name: cluster
  cluster:
    server: %s
contexts:
- name: test
  context:
    cluster: cluster
    user: observer
users:
- name: observer
  user:
    token: sample
    %s
`
	for _, sample := range []struct {
		suffix, option string
		valid          bool
	}{
		{"/cluster", "", true}, {"?key=value", "", false}, {"#fragment", "", false}, {"", "as-uid: '42'", false},
	} {
		_, err := KubeconfigConnection(fmt.Appendf(nil, config, "https://example.invalid"+sample.suffix, sample.option), "")
		if (err == nil) != sample.valid {
			t.Errorf("连接配置校验结果不符 %v %v", sample, err)
		}
	}
}
