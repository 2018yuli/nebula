package coder

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"strings"
	"sync"

	"nebula/app/model"
	coderModel "nebula/app/model/module/coder"
	userModel "nebula/app/model/system/user"
	userService "nebula/app/service/system/user"

	"github.com/gogf/gf/database/gdb"
	"github.com/gogf/gf/errors/gerror"
	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/net/ghttp"
	"github.com/gogf/gf/os/gcache"
	"github.com/gogf/gf/os/gtime"
	"github.com/gogf/gf/util/gconv"
)

const projectTable = "coder_project"

var projectStorageInitOnce sync.Once

func ProjectListData(session *ghttp.Session, scope string) g.Map {
	projects := ListProjectsForSession(session, scope)
	totalCount := len(projects)
	publicCount := 0
	managedCount := 0
	activeCount := 0
	totalTasks := 0
	doneTasks := 0
	owner := sessionLoginName(session)

	for _, project := range projects {
		if gconv.Int(project["isCommon"]) == 1 {
			publicCount++
		}
		if owner != "" && gconv.String(project["createdBy"]) == owner {
			managedCount++
		}
		if gconv.String(project["status"]) == "Active" {
			activeCount++
		}
		totalTasks += gconv.Int(project["taskCount"])
		doneTasks += gconv.Int(project["taskCompleteCount"])
	}

	completionRate := 0
	if totalTasks > 0 {
		completionRate = doneTasks * 100 / totalTasks
	}

	return g.Map{
		"title":          "Projects",
		"section":        "projects",
		"projectCount":   totalCount,
		"publicCount":    publicCount,
		"managedCount":   managedCount,
		"activeCount":    activeCount,
		"completionRate": completionRate,
		"projects":       projects,
		"scope":          normalizeProjectScope(scope),
	}
}

// EnsureProjectManagementStorage prepares project tables and menu metadata at startup.
func EnsureProjectManagementStorage() {
	ensureProjectStorage()
}

func ListProjectsForSession(session *ghttp.Session, scope string) []g.Map {
	ensureProjectStorage()

	db, err := gdb.Instance()
	if err != nil {
		return []g.Map{}
	}

	user := userService.GetProfile(session)
	owner := sessionLoginName(session)
	model := db.Table(projectTable).Where("is_del=?", 0)

	switch normalizeProjectScope(scope) {
	case "managed":
		if owner == "" {
			return []g.Map{}
		}
		model.Where("_create_by=? OR leader_username=?", owner, userDisplayName(user))
	case "public":
		model.Where("is_common=?", 1)
	case "active":
		model.Where("status=?", "Active")
	case "visible":
		if owner != "" {
			model.Where("(is_common=? OR _create_by=? OR leader_username=?)", 1, owner, userDisplayName(user))
		} else {
			model.Where("is_common=?", 1)
		}
	}

	result, err := model.Order("id desc").All()
	if err != nil {
		return []g.Map{}
	}

	projects := make([]g.Map, 0, len(result))
	for _, item := range result {
		projects = append(projects, projectRecordToMap(item))
	}
	return projects
}

func AddProject(req *coderModel.ProjectAddReq, session *ghttp.Session) (int64, error) {
	ensureProjectStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	if err := validateProjectInput(req.ProjectNo, req.ProjectName, req.GitRepositoryUrl, req.ProjectStartDate, req.ProjectEndDate); err != nil {
		return 0, err
	}
	if exists, err := ProjectNoExists(req.ProjectNo, 0); err != nil {
		return 0, err
	} else if exists {
		return 0, gerror.New("project code already exists")
	}
	if exists, err := ProjectNameExists(req.ProjectName, 0); err != nil {
		return 0, err
	} else if exists {
		return 0, gerror.New("project name already exists")
	}

	user := userService.GetProfile(session)
	creator := "system"
	if user != nil && strings.TrimSpace(user.LoginName) != "" {
		creator = strings.TrimSpace(user.LoginName)
	}
	publicKey, privateKey, err := generateProjectSSHKeyPair(req.ProjectNo)
	if err != nil {
		return 0, err
	}

	result, err := db.Table(projectTable).Insert(g.Map{
		"project_no":          strings.TrimSpace(req.ProjectNo),
		"project_name":        strings.TrimSpace(req.ProjectName),
		"project_remark":      strings.TrimSpace(req.ProjectRemark),
		"project_avatar":      strings.TrimSpace(req.ProjectAvatar),
		"git_repository_url":  strings.TrimSpace(req.GitRepositoryUrl),
		"ssh_public_key":      publicKey,
		"ssh_private_key":     privateKey,
		"project_start_date":  strings.TrimSpace(req.ProjectStartDate),
		"project_end_date":    strings.TrimSpace(req.ProjectEndDate),
		"leader_user_id":      userID(user),
		"leader_username":     userDisplayName(user),
		"leader_avatar":       userAvatar(user),
		"dept_name":           userDeptName(user),
		"is_common":           normalizeProjectCommon(req.IsCommon),
		"is_del":              0,
		"status":              normalizeProjectStatus(req.Status),
		"status_class":        projectStatusClass(req.Status),
		"task_count":          normalizeProjectCount(req.TaskCount),
		"task_complete_count": normalizeProjectCount(req.TaskCompleteCount),
		"task_overdue_count":  normalizeProjectCount(req.TaskOverdueCount),
		"_create_by":          creator,
		"created_at":          gtime.Now(),
		"updated_at":          gtime.Now(),
	})
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func EditProject(req *coderModel.ProjectEditReq, session *ghttp.Session) (int64, error) {
	ensureProjectStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	if req.Id <= 0 {
		return 0, gerror.New("project ID is required")
	}
	if err := validateProjectInput(req.ProjectNo, req.ProjectName, req.GitRepositoryUrl, req.ProjectStartDate, req.ProjectEndDate); err != nil {
		return 0, err
	}
	if GetProjectForSession(req.Id, session) == nil {
		return 0, gerror.New("project does not exist")
	}
	if exists, err := ProjectNoExists(req.ProjectNo, req.Id); err != nil {
		return 0, err
	} else if exists {
		return 0, gerror.New("project code already exists")
	}
	if exists, err := ProjectNameExists(req.ProjectName, req.Id); err != nil {
		return 0, err
	} else if exists {
		return 0, gerror.New("project name already exists")
	}

	result, err := db.Table(projectTable).Data(g.Map{
		"project_no":          strings.TrimSpace(req.ProjectNo),
		"project_name":        strings.TrimSpace(req.ProjectName),
		"project_remark":      strings.TrimSpace(req.ProjectRemark),
		"project_avatar":      strings.TrimSpace(req.ProjectAvatar),
		"git_repository_url":  strings.TrimSpace(req.GitRepositoryUrl),
		"project_start_date":  strings.TrimSpace(req.ProjectStartDate),
		"project_end_date":    strings.TrimSpace(req.ProjectEndDate),
		"is_common":           normalizeProjectCommon(req.IsCommon),
		"status":              normalizeProjectStatus(req.Status),
		"status_class":        projectStatusClass(req.Status),
		"task_count":          normalizeProjectCount(req.TaskCount),
		"task_complete_count": normalizeProjectCount(req.TaskCompleteCount),
		"task_overdue_count":  normalizeProjectCount(req.TaskOverdueCount),
		"updated_at":          gtime.Now(),
	}).Where("id=?", req.Id).Update()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func DeleteProject(id int64, session *ghttp.Session) (int64, error) {
	ensureProjectStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}
	if id <= 0 {
		return 0, gerror.New("project ID is required")
	}
	if GetProjectForSession(id, session) == nil {
		return 0, gerror.New("project does not exist")
	}

	result, err := db.Table(projectTable).Data(g.Map{
		"is_del":     1,
		"updated_at": gtime.Now(),
	}).Where("id=?", id).Update()
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func GetProjectForSession(id int64, session *ghttp.Session) g.Map {
	ensureProjectStorage()
	db, err := gdb.Instance()
	if err != nil {
		return nil
	}
	item, err := db.Table(projectTable).Where("id=? AND is_del=?", id, 0).One()
	if err != nil || item == nil || item.IsEmpty() {
		return nil
	}
	return projectRecordToMap(item)
}

func ProjectNoExists(projectNo string, id int64) (bool, error) {
	return projectValueExists("project_no", projectNo, id)
}

func ProjectNameExists(projectName string, id int64) (bool, error) {
	return projectValueExists("project_name", projectName, id)
}

func projectValueExists(field string, value string, id int64) (bool, error) {
	ensureProjectStorage()
	db, err := gdb.Instance()
	if err != nil {
		return false, err
	}
	model := db.Table(projectTable).Where(field+"=? AND is_del=?", strings.TrimSpace(value), 0)
	if id > 0 {
		model.Where("id<>?", id)
	}
	count, err := model.Count()
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func ensureProjectStorage() {
	ensureStorage()
	projectStorageInitOnce.Do(func() {
		db, err := gdb.Instance()
		if err != nil {
			return
		}

		_, _ = db.Exec(`
CREATE TABLE IF NOT EXISTS coder_project (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	project_no VARCHAR(32) NOT NULL UNIQUE,
	project_name VARCHAR(96) NOT NULL,
	project_remark TEXT NOT NULL DEFAULT '',
	project_avatar VARCHAR(255) NOT NULL DEFAULT '',
	git_repository_url VARCHAR(512) NOT NULL DEFAULT '',
	ssh_public_key TEXT NOT NULL DEFAULT '',
	ssh_private_key TEXT NOT NULL DEFAULT '',
	project_start_date VARCHAR(32) NOT NULL DEFAULT '',
	project_end_date VARCHAR(32) NOT NULL DEFAULT '',
	leader_user_id INTEGER NOT NULL DEFAULT 0,
	leader_username VARCHAR(64) NOT NULL DEFAULT '',
	leader_avatar VARCHAR(255) NOT NULL DEFAULT '',
	dept_name VARCHAR(64) NOT NULL DEFAULT '',
	is_common INTEGER NOT NULL DEFAULT 0,
	is_del INTEGER NOT NULL DEFAULT 0,
	status VARCHAR(32) NOT NULL DEFAULT 'Active',
	status_class VARCHAR(32) NOT NULL DEFAULT 'success',
	task_count INTEGER NOT NULL DEFAULT 0,
	task_complete_count INTEGER NOT NULL DEFAULT 0,
	task_overdue_count INTEGER NOT NULL DEFAULT 0,
	_create_by VARCHAR(64) NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
)`)

		ensureTableColumn(db, projectTable, "project_avatar", `ALTER TABLE coder_project ADD COLUMN project_avatar VARCHAR(255) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, projectTable, "git_repository_url", `ALTER TABLE coder_project ADD COLUMN git_repository_url VARCHAR(512) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, projectTable, "ssh_public_key", `ALTER TABLE coder_project ADD COLUMN ssh_public_key TEXT NOT NULL DEFAULT ''`)
		ensureTableColumn(db, projectTable, "ssh_private_key", `ALTER TABLE coder_project ADD COLUMN ssh_private_key TEXT NOT NULL DEFAULT ''`)
		ensureTableColumn(db, projectTable, "status", `ALTER TABLE coder_project ADD COLUMN status VARCHAR(32) NOT NULL DEFAULT 'Active'`)
		ensureTableColumn(db, projectTable, "status_class", `ALTER TABLE coder_project ADD COLUMN status_class VARCHAR(32) NOT NULL DEFAULT 'success'`)
		ensureTableColumn(db, projectTable, "task_count", `ALTER TABLE coder_project ADD COLUMN task_count INTEGER NOT NULL DEFAULT 0`)
		ensureTableColumn(db, projectTable, "task_complete_count", `ALTER TABLE coder_project ADD COLUMN task_complete_count INTEGER NOT NULL DEFAULT 0`)
		ensureTableColumn(db, projectTable, "task_overdue_count", `ALTER TABLE coder_project ADD COLUMN task_overdue_count INTEGER NOT NULL DEFAULT 0`)
		backfillProjectSSHKeys(db)

		_, _ = db.Exec(`INSERT OR IGNORE INTO sys_menu
(menu_id, menu_name, parent_id, order_num, url, target, menu_type, visible, perms, icon, create_by, create_time, update_by, update_time, remark)
VALUES
(1157, '项目', 4, 5, '/coder/projects', '', 'C', '0', '', 'fa fa-folder-open', 'admin', '2026-05-16 00:00:00', 'admin', '2026-05-16 00:00:00', '项目管理菜单')`)
		_, _ = db.Exec(`INSERT OR IGNORE INTO sys_role_menu (role_id, menu_id) VALUES (1, 1157)`)
		_, _ = db.Exec(`INSERT OR IGNORE INTO sys_role_menu (role_id, menu_id) VALUES (2, 1157)`)
		gcache.Remove(model.MENU_CACHE)
	})
}

func projectRecordToMap(item gdb.Record) g.Map {
	taskCount := item["task_count"].Int()
	taskCompleteCount := item["task_complete_count"].Int()
	percentage := 100
	if taskCount > 0 {
		percentage = taskCompleteCount * 100 / taskCount
	}

	return g.Map{
		"id":                item["id"].Int64(),
		"projectNo":         item["project_no"].String(),
		"projectName":       item["project_name"].String(),
		"projectRemark":     item["project_remark"].String(),
		"projectAvatar":     item["project_avatar"].String(),
		"gitRepositoryUrl":  item["git_repository_url"].String(),
		"sshPublicKey":      item["ssh_public_key"].String(),
		"projectStartDate":  item["project_start_date"].String(),
		"projectEndDate":    item["project_end_date"].String(),
		"leaderUserId":      item["leader_user_id"].Int64(),
		"leaderUsername":    item["leader_username"].String(),
		"leaderAvatar":      item["leader_avatar"].String(),
		"deptName":          item["dept_name"].String(),
		"isCommon":          item["is_common"].Int(),
		"status":            item["status"].String(),
		"statusClass":       item["status_class"].String(),
		"taskCount":         taskCount,
		"taskCompleteCount": taskCompleteCount,
		"taskOverdueCount":  item["task_overdue_count"].Int(),
		"percentage":        percentage,
		"createdBy":         item["_create_by"].String(),
		"createdAt":         item["created_at"].String(),
		"updatedAt":         item["updated_at"].String(),
	}
}

func validateProjectInput(projectNo string, projectName string, gitRepositoryURL string, startDate string, endDate string) error {
	projectNo = strings.TrimSpace(projectNo)
	projectName = strings.TrimSpace(projectName)
	gitRepositoryURL = strings.TrimSpace(gitRepositoryURL)
	if projectNo == "" {
		return gerror.New("project code is required")
	}
	if projectName == "" {
		return gerror.New("project name is required")
	}
	if gitRepositoryURL == "" {
		return gerror.New("git repository URL is required")
	}
	if len(projectNo) > 32 {
		return gerror.New("project code must be 32 characters or fewer")
	}
	if len(projectName) > 96 {
		return gerror.New("project name must be 96 characters or fewer")
	}
	if len(gitRepositoryURL) > 512 {
		return gerror.New("git repository URL must be 512 characters or fewer")
	}
	if startDate != "" && endDate != "" && startDate > endDate {
		return gerror.New("project start date cannot be after end date")
	}
	return nil
}

func generateProjectSSHKeyPair(projectNo string) (string, string, error) {
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", "", err
	}
	privatePEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(private),
	})
	if privatePEM == nil {
		return "", "", gerror.New("failed to encode project SSH private key")
	}
	publicKey := marshalRSAPublicKey(&private.PublicKey)
	comment := "coder-project-" + strings.TrimSpace(projectNo)
	if comment == "coder-project-" {
		comment = "coder-project"
	}
	return "ssh-rsa " + base64.StdEncoding.EncodeToString(publicKey) + " " + comment, string(privatePEM), nil
}

func backfillProjectSSHKeys(db gdb.DB) {
	projects, err := db.Table(projectTable).
		Fields("id, project_no, ssh_public_key, ssh_private_key").
		Where("is_del=?", 0).
		All()
	if err != nil {
		return
	}
	for _, project := range projects {
		if strings.TrimSpace(project["ssh_public_key"].String()) != "" && strings.TrimSpace(project["ssh_private_key"].String()) != "" {
			continue
		}
		publicKey, privateKey, err := generateProjectSSHKeyPair(project["project_no"].String())
		if err != nil {
			continue
		}
		_, _ = db.Table(projectTable).Data(g.Map{
			"ssh_public_key":  publicKey,
			"ssh_private_key": privateKey,
			"updated_at":      gtime.Now(),
		}).Where("id=?", project["id"].Int64()).Update()
	}
}

func marshalRSAPublicKey(public *rsa.PublicKey) []byte {
	var buf bytes.Buffer
	writeSSHString(&buf, []byte("ssh-rsa"))
	writeSSHMPInt(&buf, bigIntBytes(65537))
	writeSSHMPInt(&buf, public.N.Bytes())
	return buf.Bytes()
}

func writeSSHString(buf *bytes.Buffer, value []byte) {
	_ = binary.Write(buf, binary.BigEndian, uint32(len(value)))
	_, _ = buf.Write(value)
}

func writeSSHMPInt(buf *bytes.Buffer, value []byte) {
	if len(value) == 0 {
		writeSSHString(buf, []byte{})
		return
	}
	if value[0]&0x80 != 0 {
		value = append([]byte{0}, value...)
	}
	writeSSHString(buf, value)
}

func bigIntBytes(value int64) []byte {
	result := make([]byte, 0, 8)
	for value > 0 {
		result = append([]byte{byte(value)}, result...)
		value >>= 8
	}
	return result
}

func normalizeProjectScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case "managed", "public", "active", "visible":
		return strings.ToLower(strings.TrimSpace(scope))
	default:
		return "all"
	}
}

func normalizeProjectCommon(value int) int {
	if value == 1 {
		return 1
	}
	return 0
}

func normalizeProjectStatus(value string) string {
	switch strings.TrimSpace(value) {
	case "Paused":
		return "Paused"
	case "Closed":
		return "Closed"
	default:
		return "Active"
	}
}

func projectStatusClass(status string) string {
	switch normalizeProjectStatus(status) {
	case "Paused":
		return "warning"
	case "Closed":
		return "default"
	default:
		return "success"
	}
}

func normalizeProjectCount(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

func userID(user *userModel.Entity) int64 {
	if user != nil {
		return user.UserId
	}
	return 0
}

func userDisplayName(user *userModel.Entity) string {
	if user == nil {
		return "system"
	}
	value := user.UserName
	if strings.TrimSpace(value) == "" {
		value = user.LoginName
	}
	if strings.TrimSpace(value) == "" {
		return "system"
	}
	return strings.TrimSpace(value)
}

func userAvatar(user *userModel.Entity) string {
	if user == nil {
		return ""
	}
	return strings.TrimSpace(user.Avatar)
}

func userDeptName(user *userModel.Entity) string {
	if user == nil {
		return ""
	}
	deptId := user.DeptId
	if deptId <= 0 {
		return ""
	}
	db, err := gdb.Instance()
	if err != nil {
		return ""
	}
	value, err := db.Table("sys_dept").Where("dept_id=?", deptId).Value("dept_name")
	if err != nil || value == nil {
		return ""
	}
	return value.String()
}
