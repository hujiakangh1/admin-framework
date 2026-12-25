// Package hub runs integration flows. A flow says how to poll its source and
// what each step does; the hub removes duplicates, retries, pauses and resumes
// after a crash. Every step must be safe to run again.
package hub

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	integrationModel "github.com/flipped-aurora/gin-vue-admin/server/model/integration"
)

// maxNameLength is the column size of flow and step names.
const maxNameLength = 64

// Flow is one kind of integration, e.g. employees from HR to Kingdee.
type Flow struct {
	Name, Title string
	// Interval is the default polling interval, one of
	// integrationModel.ScheduleIntervals. It is unused without Poll.
	Interval time.Duration
	Poll     PollFunc
	Steps    []Step
}

// Step is one part of processing a business object. The current step is saved,
// so a failed task continues there.
type Step struct {
	Name, Title string
	Run         func(ctx context.Context, x *Exec) error
}

// PollFunc reads changes from the source and hands them to p.Emit.
type PollFunc func(ctx context.Context, p *PollRun) error

// PollRun is one poll of a source.
type PollRun struct {
	Since time.Time
}

// Flows lists every flow of this deployment.
func Flows() []Flow { return nil }

func validateFlows(flows []Flow) error {
	names := map[string]bool{}
	for _, flow := range flows {
		if flow.Name == "" || len(flow.Name) > maxNameLength || names[flow.Name] {
			return fmt.Errorf("flow name %q is empty, too long or used twice", flow.Name)
		}
		names[flow.Name] = true
		if flow.Poll != nil && !slices.Contains(integrationModel.ScheduleIntervals, flow.intervalMinutes()) {
			return fmt.Errorf("flow %s: interval must be one of %v minutes", flow.Name, integrationModel.ScheduleIntervals)
		}
		if len(flow.Steps) == 0 {
			return errors.New("flow " + flow.Name + " has no steps")
		}
		steps := map[string]bool{}
		for _, step := range flow.Steps {
			if step.Name == "" || len(step.Name) > maxNameLength || steps[step.Name] || step.Run == nil {
				return fmt.Errorf("flow %s: step name %q is empty, too long or used twice, or the step does nothing", flow.Name, step.Name)
			}
			steps[step.Name] = true
		}
	}
	return nil
}

func (f Flow) intervalMinutes() int {
	if f.Interval%time.Minute != 0 {
		return -1
	}
	return int(f.Interval / time.Minute)
}

// stepIndex returns -1 for a step the flow does not have.
func (f Flow) stepIndex(name string) int {
	return slices.IndexFunc(f.Steps, func(s Step) bool { return s.Name == name })
}
