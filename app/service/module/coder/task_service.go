package coder

import (
	"sort"
	"strings"
	"sync"

	"nebula/app/model"
	coderModel "nebula/app/model/module/coder"
	userService "nebula/app/service/system/user"

	"github.com/gogf/gf/database/gdb"
	"github.com/gogf/gf/errors/gerror"
	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/net/ghttp"
	"github.com/gogf/gf/os/gcache"
	"github.com/gogf/gf/os/gtime"
	"github.com/gogf/gf/util/gconv"
)

const taskTable = "coder_task"

var taskStorageInitOnce sync.Once

func TaskListData(session *ghttp.Session, scope string, projectId int64) g.Map {
	selectedProject := GetProjectForSession(projectId, session)
	tasks := ListTasksForSession(session, scope, projectId)
	taskRows := buildTaskDisplayList(tasks)
	totalCount := len(tasks)
	activeCount := 0
	completedCount := 0
	overdueCount := 0
	milestoneCount := 0

	for _, task := range tasks {
		switch gconv.String(task["status"]) {
		case "Completed", "Confirmed", "Closed":
			completedCount++
		default:
			activeCount++
		}
		if gconv.Int(task["isOverdue"]) == 1 {
			overdueCount++
		}
		if gconv.Int(task["isMilestone"]) == 1 {
			milestoneCount++
		}
	}

	return g.Map{
		"title":           "Tasks",
		"section":         "tasks",
		"taskCount":       totalCount,
		"activeCount":     activeCount,
		"completedCount":  completedCount,
		"overdueCount":    overdueCount,
		"milestoneCount":  milestoneCount,
		"tasks":           taskRows,
		"projects":        ListProjectsForSession(session, "visible"),
		"selectedProject": selectedProject,
		"projectId":       projectId,
		"scope":           normalizeTaskScope(scope),
	}
}

// EnsureTaskManagementStorage prepares task tables and menu metadata at startup.
func EnsureTaskManagementStorage() {
	ensureTaskStorage()
}

func ListTasksForSession(session *ghttp.Session, scope string, projectId int64) []g.Map {
	ensureTaskStorage()

	db, err := gdb.Instance()
	if err != nil {
		return []g.Map{}
	}
	if projectId <= 0 || GetProjectForSession(projectId, session) == nil {
		return []g.Map{}
	}

	user := userService.GetProfile(session)
	owner := sessionLoginName(session)
	model := db.Table(taskTable).Where("is_del=? AND project_id=?", 0, projectId)

	switch normalizeTaskScope(scope) {
	case "mine":
		name := userDisplayName(user)
		if owner == "" && name == "system" {
			return []g.Map{}
		}
		model.Where("_create_by=? OR owner_name=? OR creator_name=?", owner, name, name)
	case "overdue":
		model.Where("task_end_date<>? AND task_end_date<? AND status NOT IN (?)", "", gtime.Now().Format("Y-m-d"), []string{"Completed", "Confirmed", "Closed"})
	case "completed":
		model.Where("status IN (?)", []string{"Completed", "Confirmed", "Closed"})
	case "active":
		model.Where("status NOT IN (?)", []string{"Completed", "Confirmed", "Closed"})
	}

	result, err := model.Order("parent_id asc, table_index asc, id asc").All()
	if err != nil {
		return []g.Map{}
	}

	tasks := make([]g.Map, 0, len(result))
	for _, item := range result {
		tasks = append(tasks, taskRecordToMap(item))
	}
	return tasks
}

func AddTask(req *coderModel.TaskAddReq, session *ghttp.Session) (int64, error) {
	ensureTaskStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	if err := validateTaskInput(req.ProjectId, req.TaskName, req.TaskStartDate, req.TaskEndDate); err != nil {
		return 0, err
	}
	project := GetProjectForSession(req.ProjectId, session)
	if project == nil {
		return 0, gerror.New("project does not exist")
	}

	user := userService.GetProfile(session)
	creator := "system"
	if user != nil && strings.TrimSpace(user.LoginName) != "" {
		creator = strings.TrimSpace(user.LoginName)
	}
	creatorName := userDisplayName(user)

	parentId := normalizeTaskParent(req.ParentId)
	if err := validateTaskParent(db, 0, req.ProjectId, parentId); err != nil {
		return 0, err
	}

	result, err := db.Table(taskTable).Insert(g.Map{
		"project_id":      req.ProjectId,
		"project_name":    gconv.String(project["projectName"]),
		"task_name":       strings.TrimSpace(req.TaskName),
		"task_remark":     strings.TrimSpace(req.TaskRemark),
		"task_start_date": strings.TrimSpace(req.TaskStartDate),
		"task_end_date":   strings.TrimSpace(req.TaskEndDate),
		"plan_days":       normalizeProjectCount(req.PlanDays),
		"actual_days":     normalizeProjectCount(req.ActualDays),
		"owner_name":      strings.TrimSpace(req.OwnerName),
		"confirmers":      strings.TrimSpace(req.Confirmers),
		"creator_name":    creatorName,
		"status":          normalizeTaskStatus(req.Status),
		"status_class":    taskStatusClass(req.Status),
		"priority":        normalizeTaskPriority(req.Priority),
		"is_milestone":    normalizeProjectCommon(req.IsMilestone),
		"parent_id":       parentId,
		"table_index":     nextTaskTableIndex(db, req.ProjectId, parentId),
		"is_del":          0,
		"_create_by":      creator,
		"created_at":      gtime.Now(),
		"updated_at":      gtime.Now(),
	})
	if err != nil {
		return 0, err
	}
	refreshProjectTaskStats(req.ProjectId)
	return result.LastInsertId()
}

func EditTask(req *coderModel.TaskEditReq, session *ghttp.Session) (int64, error) {
	ensureTaskStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	if req.Id <= 0 {
		return 0, gerror.New("task ID is required")
	}
	if err := validateTaskInput(req.ProjectId, req.TaskName, req.TaskStartDate, req.TaskEndDate); err != nil {
		return 0, err
	}
	current := GetTaskForSession(req.Id, session)
	if current == nil {
		return 0, gerror.New("task does not exist")
	}
	project := GetProjectForSession(req.ProjectId, session)
	if project == nil {
		return 0, gerror.New("project does not exist")
	}
	parentId := normalizeTaskParent(req.ParentId)
	if err := validateTaskParent(db, req.Id, req.ProjectId, parentId); err != nil {
		return 0, err
	}

	data := g.Map{
		"project_id":      req.ProjectId,
		"project_name":    gconv.String(project["projectName"]),
		"task_name":       strings.TrimSpace(req.TaskName),
		"task_remark":     strings.TrimSpace(req.TaskRemark),
		"task_start_date": strings.TrimSpace(req.TaskStartDate),
		"task_end_date":   strings.TrimSpace(req.TaskEndDate),
		"plan_days":       normalizeProjectCount(req.PlanDays),
		"actual_days":     normalizeProjectCount(req.ActualDays),
		"owner_name":      strings.TrimSpace(req.OwnerName),
		"confirmers":      strings.TrimSpace(req.Confirmers),
		"status":          normalizeTaskStatus(req.Status),
		"status_class":    taskStatusClass(req.Status),
		"priority":        normalizeTaskPriority(req.Priority),
		"is_milestone":    normalizeProjectCommon(req.IsMilestone),
		"parent_id":       parentId,
		"updated_at":      gtime.Now(),
	}
	if parentId != gconv.Int64(current["parentId"]) || req.ProjectId != gconv.Int64(current["projectId"]) {
		data["table_index"] = nextTaskTableIndex(db, req.ProjectId, parentId)
	}

	result, err := db.Table(taskTable).Data(data).Where("id=?", req.Id).Update()
	if err != nil {
		return 0, err
	}

	refreshProjectTaskStats(gconv.Int64(current["projectId"]))
	if gconv.Int64(current["projectId"]) != req.ProjectId {
		refreshProjectTaskStats(req.ProjectId)
	}
	return result.RowsAffected()
}

func ReorderTasks(updates []coderModel.TaskReorderReq, session *ghttp.Session) (int64, error) {
	ensureTaskStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}
	if len(updates) == 0 {
		return 0, gerror.New("task order is empty")
	}

	var affected int64
	refreshedProjects := map[int64]bool{}
	for _, update := range updates {
		if update.Id <= 0 {
			return affected, gerror.New("task ID is required")
		}
		current := GetTaskForSession(update.Id, session)
		if current == nil {
			return affected, gerror.New("task does not exist")
		}
		projectId := gconv.Int64(current["projectId"])
		parentId := normalizeTaskParent(update.ParentId)
		if err := validateTaskParent(db, update.Id, projectId, parentId); err != nil {
			return affected, err
		}
		if update.TableIndex <= 0 {
			update.TableIndex = 1000
		}
		result, err := db.Table(taskTable).Data(g.Map{
			"parent_id":   parentId,
			"table_index": update.TableIndex,
			"updated_at":  gtime.Now(),
		}).Where("id=?", update.Id).Update()
		if err != nil {
			return affected, err
		}
		rows, _ := result.RowsAffected()
		affected += rows
		refreshedProjects[projectId] = true
	}
	for projectId := range refreshedProjects {
		refreshProjectTaskStats(projectId)
	}
	return affected, nil
}

func DeleteTask(id int64, session *ghttp.Session) (int64, error) {
	ensureTaskStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, gerror.New("task ID is required")
	}
	current := GetTaskForSession(id, session)
	if current == nil {
		return 0, gerror.New("task does not exist")
	}

	result, err := db.Table(taskTable).Data(g.Map{
		"is_del":     1,
		"updated_at": gtime.Now(),
	}).Where("id=?", id).Update()
	if err != nil {
		return 0, err
	}
	refreshProjectTaskStats(gconv.Int64(current["projectId"]))
	return result.RowsAffected()
}

func GetTaskForSession(id int64, session *ghttp.Session) g.Map {
	ensureTaskStorage()
	db, err := gdb.Instance()
	if err != nil {
		return nil
	}
	item, err := db.Table(taskTable).Where("id=? AND is_del=?", id, 0).One()
	if err != nil || item == nil || item.IsEmpty() {
		return nil
	}
	return taskRecordToMap(item)
}

func ensureTaskStorage() {
	ensureProjectStorage()
	taskStorageInitOnce.Do(func() {
		db, err := gdb.Instance()
		if err != nil {
			return
		}

		_, _ = db.Exec(`
CREATE TABLE IF NOT EXISTS coder_task (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_id INTEGER NOT NULL,
	project_name VARCHAR(96) NOT NULL DEFAULT '',
	task_name VARCHAR(128) NOT NULL,
	task_remark TEXT NOT NULL DEFAULT '',
	task_start_date VARCHAR(32) NOT NULL DEFAULT '',
	task_end_date VARCHAR(32) NOT NULL DEFAULT '',
	plan_days INTEGER NOT NULL DEFAULT 0,
	actual_days INTEGER NOT NULL DEFAULT 0,
	owner_name VARCHAR(64) NOT NULL DEFAULT '',
	confirmers VARCHAR(255) NOT NULL DEFAULT '',
	creator_name VARCHAR(64) NOT NULL DEFAULT '',
	status VARCHAR(32) NOT NULL DEFAULT 'To Assign',
	status_class VARCHAR(32) NOT NULL DEFAULT 'default',
	priority VARCHAR(32) NOT NULL DEFAULT 'Normal',
	is_milestone INTEGER NOT NULL DEFAULT 0,
	parent_id INTEGER NOT NULL DEFAULT 0,
	table_index INTEGER NOT NULL DEFAULT 1000,
	assignment_status VARCHAR(32) NOT NULL DEFAULT '',
	assignment_branch VARCHAR(128) NOT NULL DEFAULT '',
	assignment_pr_url VARCHAR(512) NOT NULL DEFAULT '',
	codex_task_file VARCHAR(255) NOT NULL DEFAULT '',
	codex_status VARCHAR(32) NOT NULL DEFAULT '',
	codex_log_file VARCHAR(512) NOT NULL DEFAULT '',
	assigned_at DATETIME,
	is_del INTEGER NOT NULL DEFAULT 0,
	_create_by VARCHAR(64) NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
)`)

		ensureTableColumn(db, taskTable, "actual_days", `ALTER TABLE coder_task ADD COLUMN actual_days INTEGER NOT NULL DEFAULT 0`)
		ensureTableColumn(db, taskTable, "confirmers", `ALTER TABLE coder_task ADD COLUMN confirmers VARCHAR(255) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "priority", `ALTER TABLE coder_task ADD COLUMN priority VARCHAR(32) NOT NULL DEFAULT 'Normal'`)
		ensureTableColumn(db, taskTable, "is_milestone", `ALTER TABLE coder_task ADD COLUMN is_milestone INTEGER NOT NULL DEFAULT 0`)
		ensureTableColumn(db, taskTable, "parent_id", `ALTER TABLE coder_task ADD COLUMN parent_id INTEGER NOT NULL DEFAULT 0`)
		ensureTableColumn(db, taskTable, "table_index", `ALTER TABLE coder_task ADD COLUMN table_index INTEGER NOT NULL DEFAULT 1000`)
		ensureTableColumn(db, taskTable, "assignment_status", `ALTER TABLE coder_task ADD COLUMN assignment_status VARCHAR(32) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "assignment_branch", `ALTER TABLE coder_task ADD COLUMN assignment_branch VARCHAR(128) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "assignment_pr_url", `ALTER TABLE coder_task ADD COLUMN assignment_pr_url VARCHAR(512) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "codex_task_file", `ALTER TABLE coder_task ADD COLUMN codex_task_file VARCHAR(255) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "codex_status", `ALTER TABLE coder_task ADD COLUMN codex_status VARCHAR(32) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "codex_log_file", `ALTER TABLE coder_task ADD COLUMN codex_log_file VARCHAR(512) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, taskTable, "assigned_at", `ALTER TABLE coder_task ADD COLUMN assigned_at DATETIME`)

		_, _ = db.Exec(`DELETE FROM sys_role_menu WHERE menu_id=1158`)
		_, _ = db.Exec(`DELETE FROM sys_menu WHERE menu_id=1158`)
		gcache.Remove(model.MENU_CACHE)
	})
}

func taskRecordToMap(item gdb.Record) g.Map {
	status := item["status"].String()
	endDate := item["task_end_date"].String()
	isOverdue := 0
	if endDate != "" && endDate < gtime.Now().Format("Y-m-d") && !isTaskDone(status) {
		isOverdue = 1
	}

	return g.Map{
		"id":                    item["id"].Int64(),
		"projectId":             item["project_id"].Int64(),
		"projectName":           item["project_name"].String(),
		"taskName":              item["task_name"].String(),
		"taskRemark":            item["task_remark"].String(),
		"taskStartDate":         item["task_start_date"].String(),
		"taskEndDate":           endDate,
		"planDays":              item["plan_days"].Int(),
		"actualDays":            item["actual_days"].Int(),
		"ownerName":             item["owner_name"].String(),
		"confirmers":            item["confirmers"].String(),
		"creatorName":           item["creator_name"].String(),
		"status":                status,
		"statusClass":           item["status_class"].String(),
		"priority":              item["priority"].String(),
		"isMilestone":           item["is_milestone"].Int(),
		"parentId":              item["parent_id"].Int64(),
		"tableIndex":            item["table_index"].Int(),
		"assignmentStatus":      item["assignment_status"].String(),
		"assignmentBranch":      item["assignment_branch"].String(),
		"assignmentPrUrl":       item["assignment_pr_url"].String(),
		"assignmentPrReviewUrl": taskPRReviewURL(item["assignment_pr_url"].String()),
		"assignmentPrCloseUrl":  taskPRCloseURL(item["assignment_pr_url"].String()),
		"codexTaskFile":         item["codex_task_file"].String(),
		"codexStatus":           item["codex_status"].String(),
		"codexLogFile":          item["codex_log_file"].String(),
		"assignedAt":            item["assigned_at"].String(),
		"isOverdue":             isOverdue,
		"createdBy":             item["_create_by"].String(),
		"createdAt":             item["created_at"].String(),
		"updatedAt":             item["updated_at"].String(),
	}
}

func taskPRReviewURL(prURL string) string {
	prURL = strings.TrimRight(strings.TrimSpace(prURL), "/")
	if prURL == "" {
		return ""
	}
	if strings.Contains(prURL, "/pull/") {
		return prURL + "/files"
	}
	return prURL
}

func taskPRCloseURL(prURL string) string {
	return strings.TrimSpace(prURL)
}

func refreshProjectTaskStats(projectId int64) {
	if projectId <= 0 {
		return
	}
	db, err := gdb.Instance()
	if err != nil {
		return
	}
	total, _ := db.Table(taskTable).Where("project_id=? AND is_del=?", projectId, 0).Count()
	completed, _ := db.Table(taskTable).Where("project_id=? AND is_del=? AND status IN (?)", projectId, 0, []string{"Completed", "Confirmed", "Closed"}).Count()
	overdue, _ := db.Table(taskTable).Where("project_id=? AND is_del=? AND task_end_date<>? AND task_end_date<? AND status NOT IN (?)", projectId, 0, "", gtime.Now().Format("Y-m-d"), []string{"Completed", "Confirmed", "Closed"}).Count()
	_, _ = db.Table(projectTable).Data(g.Map{
		"task_count":          total,
		"task_complete_count": completed,
		"task_overdue_count":  overdue,
		"updated_at":          gtime.Now(),
	}).Where("id=?", projectId).Update()
}

func validateTaskInput(projectId int64, taskName string, startDate string, endDate string) error {
	if projectId <= 0 {
		return gerror.New("project is required")
	}
	taskName = strings.TrimSpace(taskName)
	if taskName == "" {
		return gerror.New("task name is required")
	}
	if len(taskName) > 128 {
		return gerror.New("task name must be 128 characters or fewer")
	}
	if startDate != "" && endDate != "" && startDate > endDate {
		return gerror.New("task start date cannot be after end date")
	}
	return nil
}

func normalizeTaskScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "mine", "overdue", "completed", "active":
		return strings.ToLower(strings.TrimSpace(scope))
	default:
		return "all"
	}
}

func normalizeTaskStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "In Progress":
		return "In Progress"
	case "Completed":
		return "Completed"
	case "Confirmed":
		return "Confirmed"
	case "Closed":
		return "Closed"
	default:
		return "To Assign"
	}
}

func taskStatusClass(status string) string {
	switch normalizeTaskStatus(status) {
	case "In Progress":
		return "warning"
	case "Completed", "Confirmed":
		return "success"
	case "Closed":
		return "default"
	default:
		return "default"
	}
}

func normalizeTaskPriority(value string) string {
	switch strings.TrimSpace(value) {
	case "Low", "High", "Urgent":
		return strings.TrimSpace(value)
	default:
		return "Normal"
	}
}

func normalizeTaskParent(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func nextTaskTableIndex(db gdb.DB, projectId int64, parentId int64) int {
	max, err := db.Table(taskTable).
		Where("project_id=? AND parent_id=? AND is_del=?", projectId, parentId, 0).
		Value("MAX(table_index)")
	if err != nil {
		return 1000
	}
	next := gconv.Int(max) + 1000
	if next <= 0 {
		return 1000
	}
	return next
}

func validateTaskParent(db gdb.DB, taskId int64, projectId int64, parentId int64) error {
	if parentId <= 0 {
		return nil
	}
	if parentId == taskId {
		return gerror.New("a task cannot be its own parent")
	}
	parent, err := db.Table(taskTable).Where("id=? AND project_id=? AND is_del=?", parentId, projectId, 0).One()
	if err != nil {
		return err
	}
	if parent == nil || parent.IsEmpty() {
		return gerror.New("parent task does not exist")
	}
	if taskId > 0 {
		if createsTaskCycle(db, taskId, parentId) {
			return gerror.New("cannot move a task under its descendant")
		}
	}
	return nil
}

func createsTaskCycle(db gdb.DB, taskId int64, parentId int64) bool {
	visited := map[int64]bool{}
	for parentId > 0 {
		if parentId == taskId || visited[parentId] {
			return true
		}
		visited[parentId] = true
		parent, err := db.Table(taskTable).Where("id=? AND is_del=?", parentId, 0).One()
		if err != nil || parent == nil || parent.IsEmpty() {
			return false
		}
		parentId = parent["parent_id"].Int64()
	}
	return false
}

func buildTaskDisplayList(tasks []g.Map) []g.Map {
	if len(tasks) == 0 {
		return []g.Map{}
	}

	children := map[int64][]g.Map{}
	for _, task := range tasks {
		parentId := gconv.Int64(task["parentId"])
		children[parentId] = append(children[parentId], task)
	}
	for parentId := range children {
		sort.SliceStable(children[parentId], func(i, j int) bool {
			left := gconv.Int(children[parentId][i]["tableIndex"])
			right := gconv.Int(children[parentId][j]["tableIndex"])
			if left == right {
				return gconv.Int64(children[parentId][i]["id"]) < gconv.Int64(children[parentId][j]["id"])
			}
			return left < right
		})
	}

	rows := make([]g.Map, 0, len(tasks))
	seen := map[int64]bool{}
	var appendTask func(task g.Map, depth int, num string)
	appendTask = func(task g.Map, depth int, num string) {
		id := gconv.Int64(task["id"])
		if seen[id] {
			return
		}
		task["num"] = num
		task["depth"] = depth
		task["childCount"] = len(children[id])
		task["childCompletedCount"] = completedTaskChildCount(children[id])
		rows = append(rows, task)
		seen[id] = true

		index := 1
		for _, child := range children[id] {
			childId := gconv.Int64(child["id"])
			if seen[childId] {
				continue
			}
			childNum := num + "-" + gconv.String(index)
			appendTask(child, depth+1, childNum)
			index++
		}
	}
	rootIndex := 1
	for _, task := range children[0] {
		appendTask(task, 0, gconv.String(rootIndex))
		rootIndex++
	}
	for _, task := range tasks {
		id := gconv.Int64(task["id"])
		if seen[id] {
			continue
		}
		task["parentId"] = int64(0)
		appendTask(task, 0, gconv.String(rootIndex))
		rootIndex++
	}
	return rows
}

func completedTaskChildCount(tasks []g.Map) int {
	count := 0
	for _, task := range tasks {
		if isTaskDone(gconv.String(task["status"])) {
			count++
		}
	}
	return count
}

func isTaskDone(status string) bool {
	switch normalizeTaskStatus(status) {
	case "Completed", "Confirmed", "Closed":
		return true
	default:
		return false
	}
}
