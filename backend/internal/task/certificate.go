package task

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes"
)

// enrichTLSMetadata 只为现有 Secret 元数据补充 TLS 证书的公开有效期和域名。
func enrichTLSMetadata(ctx context.Context, kube kubernetes.Interface, objects []*unstructured.Unstructured) error {
	if len(objects) == 0 {
		return nil
	}
	candidates := make(map[string]*unstructured.Unstructured, len(objects))
	for _, obj := range objects {
		candidates[string(obj.GetUID())] = obj
	}
	options := metav1.ListOptions{FieldSelector: "type=kubernetes.io/tls", Limit: 100}
	namespace := ""
	if len(objects) == 1 {
		namespace = objects[0].GetNamespace()
		options.FieldSelector += ",metadata.name=" + objects[0].GetName()
	}
	summaries := map[string]map[string]any{}
	for {
		page, err := kube.CoreV1().Secrets(namespace).List(ctx, options)
		if err != nil {
			return err
		}
		for _, secret := range page.Items {
			obj := candidates[string(secret.UID)]
			if obj == nil || obj.GetResourceVersion() != secret.ResourceVersion || secret.Type != corev1.SecretTypeTLS {
				continue
			}
			summaries[string(secret.UID)] = tlsSummary(&secret)
		}
		if page.Continue == "" {
			break
		}
		if options.Continue == page.Continue {
			return fmt.Errorf("TLS 证书采集分页未推进")
		}
		options.Continue = page.Continue
	}
	for uid, summary := range summaries {
		candidates[uid].Object["certificate_summary"] = summary
	}
	return nil
}

// tlsSummary 解析证书公开信息，且不包含 Secret 内容或私钥。
func tlsSummary(secret *corev1.Secret) map[string]any {
	result := map[string]any{"type": string(secret.Type), "key_count": len(secret.Data)}
	block, _ := pem.Decode(secret.Data[corev1.TLSCertKey])
	if block == nil || block.Type != "CERTIFICATE" {
		return result
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return result
	}
	result["certificate_not_after"] = cert.NotAfter.UTC().Format(time.RFC3339)
	result["certificate_not_before"] = cert.NotBefore.UTC().Format(time.RFC3339)
	result["dns_names"] = cert.DNSNames
	return result
}
