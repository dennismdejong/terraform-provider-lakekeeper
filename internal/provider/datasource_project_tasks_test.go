//go:build acceptance

package provider

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/api"
	"github.com/lakekeeper/terraform-provider-lakekeeper/internal/provider/testutil"
)

// projectTasksTestParentTaskID is a UUID that no task has as its parent.
const projectTasksTestParentTaskID = "00000000-0000-0000-0000-000000000001"

// projectTasksFilter describes the filters a step configures and verifies
// against every returned task. Zero values leave that check out.
type projectTasksFilter struct {
	statuses      []string
	queueName     string
	createdAfter  time.Time
	createdBefore time.Time
	parentTaskID  string
}

// projectTasksConfig renders the data source with the given filter attributes.
func projectTasksConfig(projectID, filters string) string {
	if filters != "" {
		filters += "\n"
	}
	return fmt.Sprintf(`
data "lakekeeper_project_tasks" "this" {
  project_id = %q
%s}
`, projectID, filters)
}

// checkProjectTasks verifies every task in the project tasks listing belongs to
// the project, has its required schema attributes, and matches the configured
// filters. The list may be empty: creating a project schedules a
// task_log_cleanup task whose anchor is spread randomly within 24 hours, so a
// fresh project can legitimately already have a task at any moment.
func checkProjectTasks(resourceName, projectID string, filter projectTasksFilter) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[resourceName]
		if !ok {
			return fmt.Errorf("%s not found in state", resourceName)
		}
		attrs := rs.Primary.Attributes
		count, err := strconv.Atoi(attrs["tasks.#"])
		if err != nil {
			return fmt.Errorf("%s tasks.# = %q: %w", resourceName, attrs["tasks.#"], err)
		}
		if count == 0 {
			return nil
		}
		for i := 0; i < count; i++ {
			prefix := fmt.Sprintf("tasks.%d.", i)
			if got := attrs[prefix+"project_id"]; got != projectID {
				return fmt.Errorf("tasks.%d.project_id = %q, want %q", i, got, projectID)
			}
			for _, attr := range []string{"task_id", "status", "queue_name", "project_id", "attempt", "progress", "scheduled_for", "created_at"} {
				if attrs[prefix+attr] == "" {
					return fmt.Errorf("tasks.%d.%s is missing from the data source schema", i, attr)
				}
			}
			if len(filter.statuses) > 0 && !slices.Contains(filter.statuses, attrs[prefix+"status"]) {
				return fmt.Errorf("tasks.%d.status = %q, want one of %v", i, attrs[prefix+"status"], filter.statuses)
			}
			if filter.queueName != "" && attrs[prefix+"queue_name"] != filter.queueName {
				return fmt.Errorf("tasks.%d.queue_name = %q, want %q", i, attrs[prefix+"queue_name"], filter.queueName)
			}
			if filter.parentTaskID != "" && attrs[prefix+"parent_task_id"] != filter.parentTaskID {
				return fmt.Errorf("tasks.%d.parent_task_id = %q, want %q", i, attrs[prefix+"parent_task_id"], filter.parentTaskID)
			}
			if !filter.createdAfter.IsZero() || !filter.createdBefore.IsZero() {
				createdAt, err := time.Parse(time.RFC3339, attrs[prefix+"created_at"])
				if err != nil {
					return fmt.Errorf("tasks.%d.created_at = %q: %w", i, attrs[prefix+"created_at"], err)
				}
				if !filter.createdAfter.IsZero() && createdAt.Before(filter.createdAfter) {
					return fmt.Errorf("tasks.%d.created_at = %s, want after %s", i, createdAt, filter.createdAfter)
				}
				if !filter.createdBefore.IsZero() && createdAt.After(filter.createdBefore) {
					return fmt.Errorf("tasks.%d.created_at = %s, want before %s", i, createdAt, filter.createdBefore)
				}
			}
		}
		return nil
	}
}

// TestAccDataLakekeeperProjectTasks_basic verifies that the project tasks data
// source reads the project listing and accepts its filters. A fresh project
// may already have a task: creating a project schedules a task_log_cleanup
// task with a randomly spread anchor within 24 hours, so the unfiltered
// listing is never assumed to be empty. Deterministic emptiness comes from
// filters that cannot match any task, and any returned task is checked against
// the configured filters and schema. Warehouse task listings with a real task
// are covered by TestAccDataLakekeeperWarehouseTasks_basic.
func TestAccDataLakekeeperProjectTasks_basic(t *testing.T) {
	requireServerQueue(t, api.QueueTaskLogCleanup)

	project := testutil.CreateProject(t)

	const (
		resourceName  = "data.lakekeeper_project_tasks.this"
		createdAfter  = "2020-01-01T00:00:00Z"
		createdBefore = "2030-01-01T00:00:00Z"
	)

	after, err := time.Parse(time.RFC3339, createdAfter)
	if err != nil {
		t.Fatal(err)
	}
	before, err := time.Parse(time.RFC3339, createdBefore)
	if err != nil {
		t.Fatal(err)
	}

	resource.ParallelTest(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: projectTasksConfig(project.ID, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					checkProjectTasks(resourceName, project.ID, projectTasksFilter{}),
				),
			},
			{
				// A queue that does not exist cannot match any task.
				Config: projectTasksConfig(project.ID, `  queue_name = ["not_a_real_queue"]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					resource.TestCheckResourceAttr(resourceName, "queue_name.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "queue_name.0", "not_a_real_queue"),
					resource.TestCheckResourceAttr(resourceName, "tasks.#", "0"),
				),
			},
			{
				// Every filter attribute is accepted and echoed back. The
				// parent task ID cannot match (it is not a real task), so the
				// result may still be empty or contain only tasks that match
				// every filter.
				Config: projectTasksConfig(project.ID, fmt.Sprintf(`  status         = [%q]
  queue_name     = [%q]
  created_after  = %q
  created_before = %q
  parent_task_id = %q`,
					api.TaskStatusScheduled, api.QueueTaskLogCleanup, createdAfter, createdBefore, projectTasksTestParentTaskID)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					resource.TestCheckResourceAttr(resourceName, "status.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "status.0", api.TaskStatusScheduled),
					resource.TestCheckResourceAttr(resourceName, "queue_name.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "queue_name.0", api.QueueTaskLogCleanup),
					resource.TestCheckResourceAttr(resourceName, "created_after", createdAfter),
					resource.TestCheckResourceAttr(resourceName, "created_before", createdBefore),
					resource.TestCheckResourceAttr(resourceName, "parent_task_id", projectTasksTestParentTaskID),
					checkProjectTasks(resourceName, project.ID, projectTasksFilter{
						statuses:      []string{api.TaskStatusScheduled},
						queueName:     api.QueueTaskLogCleanup,
						createdAfter:  after,
						createdBefore: before,
						parentTaskID:  projectTasksTestParentTaskID,
					}),
				),
			},
			{
				// The real queue and a wide window: the listing may hold the
				// scheduled cleanup task, and any returned task must match.
				Config: projectTasksConfig(project.ID, fmt.Sprintf(`  queue_name     = [%q]
  created_after  = %q
  created_before = %q`,
					api.QueueTaskLogCleanup, createdAfter, createdBefore)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(resourceName, "project_id", project.ID),
					resource.TestCheckResourceAttr(resourceName, "queue_name.#", "1"),
					resource.TestCheckResourceAttr(resourceName, "queue_name.0", api.QueueTaskLogCleanup),
					checkProjectTasks(resourceName, project.ID, projectTasksFilter{
						queueName:     api.QueueTaskLogCleanup,
						createdAfter:  after,
						createdBefore: before,
					}),
				),
			},
		},
	})
}
