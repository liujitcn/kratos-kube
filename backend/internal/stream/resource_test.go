package stream

import "testing"

// TestResourceIdentity 验证流标识和租户解析结果稳定，便于客户端重连。
func TestResourceIdentity(t *testing.T) {
	stream := NewResource()
	if got := stream.ID(); got != ResourceStreamID {
		t.Fatalf("ID() = %q, want %q", got, ResourceStreamID)
	}
	got, err := stream.ResolveTenant("", 18, 42)
	if err != nil {
		t.Fatalf("ResolveTenant() error = %v", err)
	}
	if got != "cluster.insight.resource:tenant:42" {
		t.Fatalf("ResolveTenant() = %q", got)
	}
}

// TestResourceResolveCompatibility 验证旧版 channel 参数仍可解析但不携带资源明细。
func TestResourceResolveCompatibility(t *testing.T) {
	stream := NewResource()
	got, err := stream.Resolve("legacy", 18)
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if got != "cluster.insight.resource:legacy" {
		t.Fatalf("Resolve() = %q", got)
	}
	got, err = stream.Resolve("", 18)
	if err != nil {
		t.Fatalf("Resolve() empty channel error = %v", err)
	}
	if got != "cluster.insight.resource:user:18" {
		t.Fatalf("Resolve() empty channel = %q", got)
	}
}
