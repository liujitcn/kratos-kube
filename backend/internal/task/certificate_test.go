package task

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"reflect"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"
)

// TestTLSSummary 验证 TLS Secret 仅返回公开证书元数据。
func TestTLSSummary(t *testing.T) {
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	template := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: now, NotAfter: now.AddDate(0, 1, 0), DNSNames: []string{"example.test"}}
	var raw []byte
	raw, err = x509.CreateCertificate(rand.Reader, &template, &template, publicKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	secret := corev1.Secret{Type: corev1.SecretTypeTLS, Data: map[string][]byte{corev1.TLSCertKey: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}), corev1.TLSPrivateKeyKey: []byte("private-data")}}
	summary := tlsSummary(&secret)
	expected := map[string]any{"type": string(corev1.SecretTypeTLS), "key_count": 2, "certificate_not_before": template.NotBefore.Format(time.RFC3339), "certificate_not_after": template.NotAfter.Format(time.RFC3339), "dns_names": template.DNSNames}
	if !reflect.DeepEqual(summary, expected) {
		t.Fatalf("证书摘要错误: %#v", summary)
	}
	secret.ObjectMeta = metav1.ObjectMeta{Name: "tls", Namespace: "default", UID: "tls-uid", ResourceVersion: "2"}
	kube := fake.NewSimpleClientset(&secret)
	obj := &unstructured.Unstructured{}
	obj.SetName(secret.Name)
	obj.SetNamespace(secret.Namespace)
	obj.SetUID(secret.UID)
	obj.SetResourceVersion(secret.ResourceVersion)
	err = enrichTLSMetadata(t.Context(), kube, []*unstructured.Unstructured{obj})
	if err != nil || !reflect.DeepEqual(obj.Object["certificate_summary"], expected) {
		t.Fatalf("增量证书摘要错误: %v, %v", obj.Object["certificate_summary"], err)
	}
	action := kube.Actions()[0].(ktesting.ListAction)
	if action.GetNamespace() != secret.Namespace || action.GetListRestrictions().Fields.String() != "type=kubernetes.io/tls,metadata.name=tls" && action.GetListRestrictions().Fields.String() != "metadata.name=tls,type=kubernetes.io/tls" {
		t.Fatalf("增量证书查询范围错误: %s, %s", action.GetNamespace(), action.GetListRestrictions().Fields.String())
	}
	delete(obj.Object, "certificate_summary")
	obj.SetResourceVersion("1")
	err = enrichTLSMetadata(t.Context(), kube, []*unstructured.Unstructured{obj})
	if err != nil || obj.Object["certificate_summary"] != nil {
		t.Fatalf("不应将其他版本的证书投影至旧资源版本: %v, %v", obj.Object["certificate_summary"], err)
	}
}
