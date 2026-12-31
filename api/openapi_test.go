package api

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Wrath-y/local-rag/internal/storygraph"
	"gopkg.in/yaml.v3"
)

func TestOpenAPIGraphLifecycleDocumentHasRequiredSurface(t *testing.T) {
	data, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	if document["openapi"] != "3.0.3" {
		t.Fatalf("openapi version=%v", document["openapi"])
	}
	paths, ok := document["paths"].(map[string]any)
	if !ok {
		t.Fatal("paths missing")
	}
	for _, path := range []string{"/v1/graphs/{namespace}/snapshots/{version}", "/v1/graphs/{namespace}/snapshots/{version}/activate", "/v1/graphs/{namespace}/active/query", "/v1/graphs/{namespace}/snapshots/{version}/rebuild", "/v1/graphs/{namespace}/traverse", "/v1/graphs/{namespace}/paths", "/v1/graphs/{namespace}/retrieve", "/v1/tasks/{task_id}", "/health", "/v1/graphs/{namespace}/snapshots/query", "/v1/graphs/{namespace}/references/sync", "/v1/graphs/{namespace}/delete", "/v1/namespace-deletion-tasks/{task_id}", "/v1/namespace-deletion-tasks/{task_id}/retry"} {
		if _, ok := paths[path]; !ok {
			t.Fatalf("path %s missing", path)
		}
	}
	components := document["components"].(map[string]any)
	schemas := components["schemas"].(map[string]any)
	for _, name := range []string{"SnapshotRequest", "Snapshot", "Task", "Component", "GraphError", "GraphRetrieveRequest", "GraphRetrieveResponse", "RetrievalGeneration", "RebuildRequest", "RebuildSubmission", "Health", "ActivationRequest", "ActiveSnapshot", "NamespaceQuery", "NamespacePage", "NamespaceReferenceSync", "NamespaceReferenceResult", "NamespaceDeleteRequest", "NamespaceDeletionTask"} {
		if _, ok := schemas[name]; !ok {
			t.Fatalf("schema %s missing", name)
		}
	}
}
func TestStoryContractsMatchTheWireFields(t *testing.T) {
	data, err := os.ReadFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths      map[string]map[string]any `yaml:"paths"`
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(data, &spec); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"draft-context", "story-policy", "retrieve"} {
		if _, ok := spec.Paths["/v1/graphs/{namespace}/"+op]["post"]; !ok {
			t.Errorf("missing POST %s", op)
		}
	}
	schemas := spec.Components.Schemas
	for name, body := range map[string]any{
		"StoryDraftRequest":   storygraph.DraftRequest{},
		"StoryDraftResult":    storygraph.DraftResult{},
		"StoryClosingActor":   storygraph.ClosingActor{},
		"StorySource":         storygraph.DraftSource{},
		"StoryPresence":       storygraph.Presence{},
		"StorySceneCue":       storygraph.SceneCue{},
		"StoryExpense":        storygraph.Expense{},
		"StoryRoleCheck":      storygraph.RoleCheck{},
		"StoryObjectCheck":    storygraph.ObjectCheck{},
		"StoryOrderCheck":     storygraph.OrderCheck{},
		"StoryOrderProof":     storygraph.OrderProof{},
		"StoryObjectProof":    storygraph.ObjectProof{},
		"StoryAssignedAction": storygraph.AssignedAction{},
		"StoryRoleDenial":     storygraph.RoleDenial{},
		"StoryStyleUse":       storygraph.StyleUse{},
		"StoryStyleRepeat":    storygraph.StyleRepeat{},
		"StoryTrace":          storygraph.Trace{},
		"StoryPledgeEvent":    storygraph.PledgeEvent{},
		"StoryPledge":         storygraph.Pledge{},
		"StoryRoleAnswer":     storygraph.RoleAnswer{},
		"StoryPayment":        storygraph.Payment{},
		"StoryReceipt":        storygraph.Receipt{},
		"StoryReference":      storygraph.DraftRef{},
		"StoryComparison":     storygraph.Conflict{},
		"StoryPolicyRequest":  storygraph.PolicyRequest{},
		"StoryPolicy":         storygraph.PublicationPolicy{},
		"StoryPublished":      storygraph.Published{},
	} {
		fields := schemas[name].Properties
		wire := reflect.TypeOf(body)
		if len(fields) != wire.NumField() {
			t.Errorf("%s fields: document=%d wire=%d", name, len(fields), wire.NumField())
		}
		for i := 0; i < wire.NumField(); i++ {
			field, _, _ := strings.Cut(wire.Field(i).Tag.Get("json"), ",")
			if _, ok := fields[field]; !ok {
				t.Errorf("%s.%s is undocumented", name, field)
			}
		}
	}
	limit, _ := schemas["GraphRetrieveRequest"].Properties["relationship_limit"].(map[string]any)
	refs, _ := schemas["GraphRetrieveResponse"].Properties["relationships"].(map[string]any)
	if limit["maximum"] != 32 || refs["$ref"] != "#/components/schemas/StoryPublished" {
		t.Error("published relationship projection is missing")
	}
}
