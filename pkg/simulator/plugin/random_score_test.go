package plugin

import (
	"context"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/kubernetes/pkg/scheduler/framework"
)

func chosenNode(t *testing.T, seed int64, nodeNames []string) string {
	t.Helper()
	plugin := &RandomScorePlugin{}
	nodes := make([]*corev1.Node, 0, len(nodeNames))
	for _, name := range nodeNames {
		nodes = append(nodes, &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: name}})
	}
	state := framework.NewCycleState()
	rand.Seed(seed)
	if status := plugin.PreScore(context.Background(), state, &corev1.Pod{}, nodes); !status.IsSuccess() {
		t.Fatalf("PreScore failed: %v", status)
	}
	var chosen []string
	for _, name := range nodeNames {
		score, status := plugin.Score(context.Background(), state, &corev1.Pod{}, name)
		assert.True(t, status.IsSuccess())
		if score == framework.MaxNodeScore {
			chosen = append(chosen, name)
		}
	}
	if !assert.Len(t, chosen, 1) {
		t.FailNow()
	}
	return chosen[0]
}

func TestRandomScorePlugin_ChoiceDoesNotDependOnTheOrderOfTheNodes(t *testing.T) {
	orders := [][]string{
		{"node-a", "node-b", "node-c", "node-d"},
		{"node-b", "node-c", "node-d", "node-a"},
		{"node-c", "node-d", "node-a", "node-b"},
		{"node-d", "node-a", "node-b", "node-c"},
	}
	want := chosenNode(t, 7, orders[0])
	for _, order := range orders[1:] {
		assert.Equal(t, want, chosenNode(t, 7, order), "order %v", order)
	}
}
