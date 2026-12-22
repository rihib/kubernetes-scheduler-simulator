//go:build integration
// +build integration

package simulator

import (
	"io/ioutil"
	"math/rand"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"

	"github.com/hkust-adsl/kubernetes-scheduler-simulator/pkg/api/v1alpha1"
)

type logCollector struct {
	mu           sync.Mutex
	lines        []string
	onFirstPlace func()
	once         sync.Once
}

func (c *logCollector) Levels() []log.Level { return log.AllLevels }

func (c *logCollector) Fire(entry *log.Entry) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines = append(c.lines, entry.Message)
	if c.onFirstPlace != nil && scheduledLine.MatchString(entry.Message) {
		c.once.Do(c.onFirstPlace)
	}
	return nil
}

var scheduledLine = regexp.MustCompile(`pod\(([^)]*)\) is scheduled to node\(([^)]*)\)`)

func placementsOf(lines []string) []string {
	var placements []string
	for _, line := range lines {
		if m := scheduledLine.FindStringSubmatch(line); m != nil {
			placements = append(placements, m[1]+" "+m[2])
		}
	}
	return placements
}

func runSmallInput(t *testing.T, schedulerConfig string, randomTieBreak bool) []string {
	t.Helper()
	return runSmallInputWithHook(t, schedulerConfig, randomTieBreak, 42, nil)
}

func runSmallInputWithHook(t *testing.T, schedulerConfig string, randomTieBreak bool, tuningSeed int64, onFirstPlacement func()) []string {
	t.Helper()
	collector := &logCollector{onFirstPlace: onFirstPlacement}
	log.AddHook(collector)
	log.SetOutput(ioutil.Discard)
	t.Cleanup(func() { log.StandardLogger().ReplaceHooks(make(log.LevelHooks)) })

	cluster, err := CreateClusterResourceFromClusterConfig(filepath.Join("testdata", "openb_pod_list_small"))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	customConfig := v1alpha1.CustomConfig{
		ShufflePod:              true,
		RandomTieBreak:          randomTieBreak,
		WorkloadInflationConfig: v1alpha1.WorkloadInflationConfig{Ratio: 1, Seed: 233},
		WorkloadTuningConfig:    v1alpha1.WorkloadTuningConfig{Ratio: 1.3, Seed: tuningSeed},
		TypicalPodsConfig:       v1alpha1.TypicalPodsConfig{IsInvolvedCpuPods: true, PodPopularityThreshold: 95, PodIncreaseStep: 1},
	}
	_, err = Simulate(cluster, nil, WithSchedulerConfig(filepath.Join("testdata", schedulerConfig)), WithCustomConfig(customConfig))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	return placementsOf(collector.lines)
}

func goldenPlacements(t *testing.T, name string) []string {
	t.Helper()
	content, err := ioutil.ReadFile(filepath.Join("testdata", name))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func TestTieBreakDefaultKeepsNameOrder(t *testing.T) {
	cases := map[string]string{
		"FGD":        "fgd",
		"name-order": "name-order",
	}
	for name, kind := range cases {
		kind := kind
		t.Run(name, func(t *testing.T) {
			got := runSmallInput(t, "scheduler-"+kind+".yaml", false)
			assert.Equal(t, goldenPlacements(t, "placements-"+kind+".txt"), got)
		})
	}
}

func TestTieBreakRandomIsReproducibleAndDiffersFromNameOrder(t *testing.T) {
	for _, kind := range []string{"fgd", "name-order"} {
		kind := kind
		t.Run(kind, func(t *testing.T) {
			first := runSmallInput(t, "scheduler-"+kind+".yaml", true)
			second := runSmallInput(t, "scheduler-"+kind+".yaml", true)
			assert.Equal(t, first, second)
			assert.NotEqual(t, goldenPlacements(t, "placements-"+kind+".txt"), first)
		})
	}
}

func TestTieBreakDefaultAfterRandomRunInTheSameProcess(t *testing.T) {
	runSmallInput(t, "scheduler-name-order.yaml", true)
	got := runSmallInput(t, "scheduler-name-order.yaml", false)
	assert.Equal(t, goldenPlacements(t, "placements-name-order.txt"), got)
}

func TestTieBreakRandomIsNotChangedByOtherDrawsFromTheGlobalRandomSource(t *testing.T) {
	for _, kind := range []string{"fgd", "name-order"} {
		kind := kind
		t.Run(kind, func(t *testing.T) {
			quiet := runSmallInput(t, "scheduler-"+kind+".yaml", true)
			stop := make(chan struct{})
			defer close(stop)
			noisy := runSmallInputWithHook(t, "scheduler-"+kind+".yaml", true, 42, func() {
				go func() {
					for {
						select {
						case <-stop:
							return
						default:
							rand.Intn(10)
						}
					}
				}()
			})
			assert.Equal(t, quiet, noisy)
		})
	}
}

func TestTieBreakRandomStartsFromTheTuningSeed(t *testing.T) {
	got := runSmallInputWithHook(t, "scheduler-fgd.yaml", true, 43, nil)
	assert.Equal(t, goldenPlacements(t, "placements-fgd-random-seed43.txt"), got)
}
