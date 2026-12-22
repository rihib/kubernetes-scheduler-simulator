//go:build integration
// +build integration

package apply

import (
	"fmt"
	"io/ioutil"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

type logCollector struct {
	mu    sync.Mutex
	lines []string
}

func (c *logCollector) Levels() []log.Level { return log.AllLevels }

func (c *logCollector) Fire(entry *log.Entry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, entry.Message)
	return nil
}

var scheduledLine = regexp.MustCompile(`pod\(([^)]*)\) is scheduled to node\(([^)]*)\)`)

const simonConfigTemplate = `apiVersion: simon/v1alpha1
kind: Config
metadata:
  name: simon-openb-config
spec:
  cluster:
    customConfig: %s
  newNode: example/newnode/gpushare
  customConfig:
    shufflePod: true
%s    typicalPodsConfig:
      isInvolvedCpuPods: true
      podPopularityThreshold: 95
      podIncreaseStep: 1
    workloadInflationConfig:
      ratio: 1
      seed: 233
    workloadTuningConfig:
      ratio: 1.3
      seed: 42
`

func placementsOfRun(t *testing.T, tieBreakLine string) []string {
	t.Helper()
	input, err := filepath.Abs(filepath.Join("..", "simulator", "testdata", "openb_pod_list_small"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	schedulerConfig, err := filepath.Abs(filepath.Join("..", "simulator", "testdata", "scheduler-name-order.yaml"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	simonConfig := filepath.Join(t.TempDir(), "simon-config.yaml")
	content := fmt.Sprintf(simonConfigTemplate, input, tieBreakLine)
	if !assert.NoError(t, ioutil.WriteFile(simonConfig, []byte(content), 0o644)) {
		t.FailNow()
	}

	collector := &logCollector{}
	log.AddHook(collector)
	log.SetOutput(ioutil.Discard)
	t.Cleanup(func() { log.StandardLogger().ReplaceHooks(make(log.LevelHooks)) })

	applier := NewApplier(Options{SimonConfig: simonConfig, DefaultSchedulerConfigFile: schedulerConfig, ExtendedResources: []string{"gpu"}})
	if !assert.NoError(t, applier.Run()) {
		t.FailNow()
	}
	var placements []string
	for _, line := range collector.lines {
		if m := scheduledLine.FindStringSubmatch(line); m != nil {
			placements = append(placements, m[1]+" "+m[2])
		}
	}
	return placements
}

func goldenNameOrderPlacements(t *testing.T) []string {
	t.Helper()
	content, err := ioutil.ReadFile(filepath.Join("..", "simulator", "testdata", "placements-name-order.txt"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func TestSimonConfigWithoutRandomTieBreakKeepsNameOrder(t *testing.T) {
	assert.Equal(t, goldenNameOrderPlacements(t), placementsOfRun(t, ""))
}

func TestSimonConfigWithRandomTieBreakPicksDifferentNodes(t *testing.T) {
	got := placementsOfRun(t, "    randomTieBreak: true\n")
	assert.NotEqual(t, goldenNameOrderPlacements(t), got)
}
