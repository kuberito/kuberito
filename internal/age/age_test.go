package age

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/serializer/protobuf"
	"k8s.io/client-go/kubernetes/scheme"
)

var (
	created = time.Date(2025, 1, 10, 8, 0, 0, 0, time.UTC)
	changed = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	now     = metav1.NewTime(time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC))
)

func TestRewriteProtobuf(t *testing.T) {
	codec := protobuf.NewSerializer(scheme.Scheme, scheme.Scheme)
	d := &appsv1.Deployment{
		TypeMeta: metav1.TypeMeta{APIVersion: "apps/v1", Kind: "Deployment"},
		ObjectMeta: metav1.ObjectMeta{Name: "api", Namespace: "payments", CreationTimestamp: now,
			ManagedFields: []metav1.ManagedFieldsEntry{
				{Manager: "helm", Operation: metav1.ManagedFieldsOperationApply, Time: &now},
				{Manager: "kube-controller-manager", Subresource: "status", Time: &now},
				{Manager: "helm", Operation: metav1.ManagedFieldsOperationUpdate, Time: &now},
			}},
	}
	var buf bytes.Buffer
	if err := codec.Encode(d, &buf); err != nil {
		t.Fatal(err)
	}
	if _, match, _ := rewrite(codec, buf.Bytes(), Target{Group: "apps", Kind: "Deployment", NS: "other", Name: "api"}); match {
		t.Fatal("matched an object in another namespace")
	}
	out, match, err := rewrite(codec, buf.Bytes(), Target{Group: "apps", Kind: "Deployment", NS: "payments", Name: "api",
		Created: created, Changed: changed})
	if err != nil || !match {
		t.Fatalf("match=%v err=%v", match, err)
	}
	if !bytes.HasPrefix(out, pbMagic) {
		t.Fatal("rewritten value lost the protobuf envelope")
	}
	obj, _, err := codec.Decode(out, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := obj.(*appsv1.Deployment)
	if !got.CreationTimestamp.Time.Equal(created) {
		t.Errorf("creationTimestamp = %v", got.CreationTimestamp)
	}
	mf := got.ManagedFields
	if !mf[0].Time.Time.Equal(created) || !mf[2].Time.Time.Equal(changed) || !mf[1].Time.Time.Equal(now.Time) {
		t.Errorf("managedFields times = %v / %v / %v", mf[0].Time, mf[1].Time, mf[2].Time)
	}
}

func TestRewriteJSON(t *testing.T) {
	raw := []byte(`{"apiVersion":"route.openshift.io/v1","kind":"Route","metadata":{"name":"sso","namespace":"auth",` +
		`"creationTimestamp":"2026-11-17T12:00:00Z","managedFields":[{"manager":"argocd-controller","operation":"Apply",` +
		`"time":"2026-11-17T12:00:00Z","fieldsType":"FieldsV1","fieldsV1":{"f:spec":{}}}]},"spec":{"port":{"targetPort":8080}}}`)
	codec := protobuf.NewSerializer(scheme.Scheme, scheme.Scheme)
	out, match, err := rewrite(codec, raw, Target{Group: "route.openshift.io", Kind: "Route", NS: "auth", Name: "sso", Created: created})
	if err != nil || !match {
		t.Fatalf("match=%v err=%v", match, err)
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	md := m["metadata"].(map[string]any)
	if md["creationTimestamp"] != "2025-01-10T08:00:00Z" {
		t.Errorf("creationTimestamp = %v", md["creationTimestamp"])
	}
	if !bytes.Contains(out, []byte(`"targetPort":8080`)) {
		t.Errorf("numbers changed: %s", out)
	}
	if !bytes.Contains(out, []byte(`"fieldsV1":{"f:spec":{}}`)) {
		t.Errorf("fieldsV1 lost: %s", out)
	}
}

func TestRewriteRefusesEncrypted(t *testing.T) {
	codec := protobuf.NewSerializer(scheme.Scheme, scheme.Scheme)
	if _, _, err := rewrite(codec, []byte("k8s:enc:aescbc:v1:key1:xxx"), Target{Kind: "Secret"}); err == nil {
		t.Fatal("want error for encrypted values")
	}
}
