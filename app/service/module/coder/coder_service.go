package coder

import (
	"os"
	"sort"
	"strings"
	"sync"

	coderModel "nebula/app/model/module/coder"
	configService "nebula/app/service/system/config"
	userService "nebula/app/service/system/user"

	"github.com/gogf/gf/database/gdb"
	"github.com/gogf/gf/errors/gerror"
	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/net/ghttp"
	"github.com/gogf/gf/os/gtime"
	"github.com/gogf/gf/util/gconv"
)

const (
	workspaceTable = "coder_workspace"
	templateTable  = "coder_template"
)

var storageInitOnce sync.Once

func DashboardData(session ...*ghttp.Session) g.Map {
	ensureStorage()

	workspaces := ListWorkspacesForSession(firstSession(session))
	templates := ListTemplatesForSession(firstSession(session))
	users := ListUsers()
	kube := kubeConfigSummary()

	runningCount := 0
	for _, workspace := range workspaces {
		if workspace["status"] == "Running" {
			runningCount++
		}
	}

	activeUsers := 0
	for _, user := range users {
		if user["status"] == "Active" {
			activeUsers++
		}
	}

	return g.Map{
		"title":             "Webtop Portal",
		"section":           "dashboard",
		"workspaceCount":    len(workspaces),
		"templateCount":     len(templates),
		"userCount":         len(users),
		"deploymentVersion": "webtop",
		"kubeContext":       kube.CurrentContext,
		"runningCount":      runningCount,
		"activeUsers":       activeUsers,
		"recentEvents": []g.Map{
			{"time": "5m ago", "title": "ubuntu-kasm-1-15 published", "detail": "Ingress and noVNC endpoint became available for the tenant workspace."},
			{"time": "18m ago", "title": "webtop-ubuntu-jammy queued", "detail": "The Kubernetes rollout started with the default bootstrap profile."},
			{"time": "1h ago", "title": "post-start profile refreshed", "detail": "Default package install and desktop bootstrap commands were updated."},
		},
	}
}

func WorkspaceListData(session ...*ghttp.Session) g.Map {
	ensureStorage()

	currentSession := firstSession(session)
	workspaces := ListWorkspacesForSession(currentSession)
	runningCount := 0
	startingCount := 0
	dormantCount := 0
	for _, workspace := range workspaces {
		workspace["url"] = "/coder/workspace?name=" + workspace["name"].(string)
		switch workspace["status"] {
		case "Running":
			runningCount++
		case "Starting":
			startingCount++
		default:
			dormantCount++
		}
	}

	return g.Map{
		"title":              "Webtop Workspace Portal",
		"section":            "workspaces",
		"workspaceCount":     len(workspaces),
		"runningCount":       runningCount,
		"startingCount":      startingCount,
		"dormantCount":       dormantCount,
		"activeUsers":        activeUserCount(),
		"latestDeployment":   "k8s-webtop",
		"workspaceTemplates": len(ListTemplatesForSession(currentSession)),
		"workspaces":         workspaces,
	}
}

func WorkspaceDetailData(name string, session ...*ghttp.Session) g.Map {
	ensureStorage()

	currentSession := firstSession(session)
	selected := GetWorkspaceForSession(name, currentSession)
	if selected == nil {
		workspaces := ListWorkspacesForSession(currentSession)
		if len(workspaces) > 0 {
			selected = workspaces[0]
		} else {
			selected = g.Map{}
		}
	}

	if selected["name"] != nil {
		selected["url"] = "/coder/workspace?name=" + selected["name"].(string)
	}

	return g.Map{
		"title":       "Webtop Workspace Detail",
		"section":     "workspace",
		"workspace":   selected,
		"launchLabel": launchLabel(gconv.String(selected["appType"])),
		"canLaunch":   canLaunchInBrowser(gconv.String(selected["appType"])),
		"runtimeFacts": []g.Map{
			{"name": "命名空间", "status": selected["namespace"], "statusClass": "success", "version": "Kubernetes", "latency": "每个工作区独立"},
			{"name": "接入地址", "status": selected["accessURL"], "statusClass": "default", "version": "Ingress", "latency": "浏览器直连"},
		},
		"startupConfigs": []g.Map{
			{"name": "默认软件", "icon": "fa fa-cubes", "description": "Webtop 启动后按模板安装浏览器、编辑器和常用工具。"},
			{"name": "桌面初始化", "icon": "fa fa-desktop", "description": "首次启动写入桌面配置、语言和快捷方式。"},
			{"name": "会话接入", "icon": "fa fa-external-link", "description": "通过统一入口暴露 noVNC 或 HTTP 访问地址。"},
		},
		"lifecycleTimeline": []g.Map{
			{"time": "09:12", "title": "实例创建", "detail": "根据模板写入 Deployment、Service 和 Ingress 所需参数。"},
			{"time": "09:13", "title": "Webtop 启动", "detail": "容器镜像版本 " + gconv.String(selected["version"]) + " 开始拉起并执行初始化。"},
			{"time": "09:15", "title": "启动后配置完成", "detail": "默认软件安装和桌面脚本执行完成，门户地址已可访问。"},
		},
	}
}

func TemplateListData(session ...*ghttp.Session) g.Map {
	ensureStorage()

	templates := ListTemplatesForSession(firstSession(session))
	activeCount := 0
	primaryImageRepo := ""
	for _, item := range templates {
		if gconv.String(item["status"]) == "Active" {
			activeCount++
		}
		if primaryImageRepo == "" {
			primaryImageRepo = gconv.String(item["imageRepo"])
		}
	}

	return g.Map{
		"title":            "Webtop Templates",
		"section":          "templates",
		"templateCount":    len(templates),
		"activeCount":      activeCount,
		"primaryImageRepo": defaultString(primaryImageRepo, "lscr.io/linuxserver/webtop"),
		"templates":        templates,
	}
}

func UserListData() g.Map {
	users := ListUsers()
	ownerCount := 0
	for _, user := range users {
		if user["role"] == "Owner" {
			ownerCount++
		}
	}

	return g.Map{
		"title":      "Users",
		"section":    "users",
		"userCount":  len(users),
		"ownerCount": ownerCount,
		"users":      users,
	}
}

func DeploymentData() g.Map {
	kube := kubeConfigSummary()
	health := "待核对"
	healthClass := "warning"
	if kube.Exists {
		health = "已连接"
		healthClass = "success"
	}

	return g.Map{
		"title":          "Kubernetes Access",
		"section":        "deployment",
		"settings":       DeploymentSettings(),
		"version":        "webtop-k8s",
		"health":         health,
		"healthClass":    healthClass,
		"userAuthMode":   "Portal Login",
		"templateFamily": "webtop",
	}
}

func firstSession(sessions []*ghttp.Session) *ghttp.Session {
	if len(sessions) == 0 {
		return nil
	}
	return sessions[0]
}

func sessionLoginName(session *ghttp.Session) string {
	if session == nil {
		return ""
	}
	if user := userService.GetProfile(session); user != nil {
		return strings.TrimSpace(user.LoginName)
	}
	return ""
}

func ListWorkspaces() []g.Map {
	return listWorkspaces("")
}

func ListWorkspacesForSession(session *ghttp.Session) []g.Map {
	return listWorkspaces(sessionLoginName(session))
}

func listWorkspaces(owner string) []g.Map {
	db, err := gdb.Instance()
	if err != nil {
		return []g.Map{}
	}

	model := db.Table(workspaceTable).Order("id asc")
	if owner != "" {
		model.Where("owner=?", owner)
	}
	result, err := model.All()
	if err != nil {
		return []g.Map{}
	}

	workspaces := make([]g.Map, 0, len(result))
	for _, item := range result {
		template := getTemplate(item["template_name"].String())
		workspaces = append(workspaces, syncWorkspaceRuntimeState(g.Map{
			"name":          item["name"].String(),
			"owner":         item["owner"].String(),
			"template":      item["template_name"].String(),
			"appType":       normalizeTemplateAppType(templateString(template, "appType")),
			"status":        item["status"].String(),
			"statusClass":   item["status_class"].String(),
			"lastUsed":      item["last_used"].String(),
			"version":       item["version"].String(),
			"resources":     item["resources"].String(),
			"accessURL":     resolveWorkspaceAccessURL(item["name"].String(), item["branch"].String(), item["agent"].String(), normalizeTemplateAppType(templateString(template, "appType"))),
			"description":   item["description"].String(),
			"startupStatus": item["build_status"].String(),
			"startupClass":  item["build_class"].String(),
			"namespace":     item["branch"].String(),
			"cpu":           item["cpu"].String(),
			"memory":        item["memory"].String(),
			"uptime":        item["uptime"].String(),
		}))
	}
	return workspaces
}

func GetWorkspace(name string) g.Map {
	return getWorkspace(name, "")
}

func GetWorkspaceForSession(name string, session *ghttp.Session) g.Map {
	return getWorkspace(name, sessionLoginName(session))
}

func UserCanAccessWorkspace(name string, session *ghttp.Session) bool {
	owner := sessionLoginName(session)
	if owner == "" {
		return false
	}
	return getWorkspace(name, owner) != nil
}

func getWorkspace(name string, owner string) g.Map {
	workspaces := listWorkspaces(owner)
	for _, workspace := range workspaces {
		if workspace["name"] == name {
			return workspace
		}
	}
	return nil
}

func ListTemplates() []g.Map {
	return listTemplates("")
}

func ListTemplatesForSession(session *ghttp.Session) []g.Map {
	return listTemplates(sessionLoginName(session))
}

func listTemplates(owner string) []g.Map {
	db, err := gdb.Instance()
	if err != nil {
		return []g.Map{}
	}

	model := db.Table(templateTable).Order("id asc")
	if owner != "" {
		model.Where("owner=?", owner)
	}
	result, err := model.All()
	if err != nil {
		return []g.Map{}
	}

	templateWorkspaceCount := map[string]int{}
	for _, workspace := range listWorkspaces(owner) {
		templateWorkspaceCount[gconv.String(workspace["template"])]++
	}

	templates := make([]g.Map, 0, len(result))
	for _, item := range result {
		templateName := item["name"].String()
		templates = append(templates, g.Map{
			"name":        templateName,
			"displayName": item["display_name"].String(),
			"appType":     normalizeTemplateAppType(item["app_type"].String()),
			"description": item["description"].String(),
			"imageRepo":   item["image_repo"].String(),
			"initScript":  item["init_script"].String(),
			"version":     item["version"].String(),
			"cpu":         item["cpu"].String(),
			"memory":      item["memory"].String(),
			"disk":        item["disk"].String(),
			"workspaces":  templateWorkspaceCount[templateName],
			"updatedAt":   item["updated_at"].String(),
			"owner":       item["owner"].String(),
			"status":      item["status"].String(),
			"statusClass": item["status_class"].String(),
		})
	}
	return templates
}

func ListUsers() []g.Map {
	db, err := gdb.Instance()
	if err != nil {
		return []g.Map{}
	}

	result, err := db.Table("sys_user").Fields("login_name,user_name,email,status,login_date").Where("del_flag=?", "0").Order("user_id asc").All()
	if err != nil {
		return []g.Map{}
	}

	workspaceOwnerMap := map[string]int{}
	for _, workspace := range ListWorkspaces() {
		workspaceOwnerMap[workspace["owner"].(string)]++
	}

	users := make([]g.Map, 0, len(result))
	for _, item := range result {
		username := item["login_name"].String()
		status := "Active"
		statusClass := "success"
		if item["status"].String() != "0" {
			status = "Suspended"
			statusClass = "warning"
		}

		role := "Member"
		if username == "admin" {
			role = "Owner"
		}

		lastSeen := "Never"
		if !item["login_date"].IsEmpty() {
			lastSeen = item["login_date"].String()
		}

		users = append(users, g.Map{
			"username":    username,
			"name":        firstNonEmpty(item["user_name"].String(), username),
			"email":       firstNonEmpty(item["email"].String(), username+"@local"),
			"role":        role,
			"status":      status,
			"statusClass": statusClass,
			"lastSeen":    lastSeen,
			"workspaces":  workspaceOwnerMap[username],
		})
	}

	return users
}

func DeploymentSettings() []g.Map {
	accessURL := configService.GetOssUrl()
	if accessURL == "" {
		accessURL = "Not configured"
	}
	kube := kubeConfigSummary()

	return []g.Map{
		{
			"name":        "Portal URL",
			"value":       accessURL,
			"description": "统一入口域名，用于登录后跳转到 Webtop 门户实例。",
		},
		{
			"name":        "Cluster Access",
			"value":       kube.Mode,
			"description": "优先使用 Pod 内服务账号访问集群；仅在本地调试时回退到 kubeconfig。",
		},
		{
			"name":        "Namespace",
			"value":       kube.Namespace,
			"description": "门户和所有 Webtop 实例部署到同一个命名空间，不再为每个工作区创建独立命名空间。",
		},
		{
			"name":        "Template Family",
			"value":       "webtop",
			"description": "仅维护一个模板族，通过不同版本区分 Webtop 镜像、镜像仓库和默认软件组合。",
		},
		{
			"name":        "Startup Bootstrap",
			"value":       "post-start hooks enabled",
			"description": "实例启动后会执行默认软件安装、桌面初始化和门户接入配置。",
		},
		{
			"name":        "Login Captcha",
			"value":       boolLabel(g.Cfg().GetBool("login.captcha", true)),
			"description": "门户登录页当前的验证码开关状态。",
		},
	}
}

func AddWorkspace(req *coderModel.WorkspaceAddReq, session *ghttp.Session) (int64, error) {
	ensureStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	if GetWorkspace(req.Name) != nil {
		return 0, gerror.New("workspace already exists")
	}

	creator := "system"
	if user := userService.GetProfile(session); user != nil {
		creator = user.LoginName
	}
	if getTemplateForOwner(req.Template, creator) == nil {
		return 0, gerror.New("template does not exist")
	}

	resolved, err := resolveWorkspaceState(workspaceUpsertInput{
		Name:         req.Name,
		Owner:        creator,
		Template:     req.Template,
		Status:       req.Status,
		StatusClass:  req.StatusClass,
		LastUsed:     req.LastUsed,
		Version:      req.Version,
		Resources:    req.Resources,
		AccessURL:    req.Agent,
		Description:  req.Description,
		Startup:      req.BuildStatus,
		StartupClass: req.BuildClass,
		Namespace:    req.Branch,
		CPU:          req.CPU,
		Memory:       req.Memory,
		Uptime:       req.Uptime,
	}, nil)
	if err != nil {
		return 0, err
	}
	if err := applyWorkspaceResources(resolved); err != nil {
		return 0, err
	}

	tx, err := db.Begin()
	if err != nil {
		_ = deleteWorkspaceResources(resolved)
		return 0, err
	}

	result, err := tx.Table(workspaceTable).Insert(g.Map{
		"name":          resolved.Name,
		"owner":         resolved.Owner,
		"template_name": resolved.Template,
		"status":        resolved.Status,
		"status_class":  resolved.StatusClass,
		"last_used":     resolved.LastUsed,
		"version":       resolved.Version,
		"resources":     resolved.Resources,
		"agent":         resolved.AccessURL,
		"description":   resolved.Description,
		"build_status":  resolved.StartupStatus,
		"build_class":   resolved.StartupClass,
		"branch":        resolved.Namespace,
		"cpu":           resolved.CPU,
		"memory":        resolved.Memory,
		"uptime":        resolved.Uptime,
		"created_at":    gtime.Now(),
		"_create_by":    creator,
	})
	if err != nil {
		_ = tx.Rollback()
		_ = deleteWorkspaceResources(resolved)
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		_ = deleteWorkspaceResources(resolved)
		return 0, err
	}

	return result.LastInsertId()
}

func EditWorkspace(req *coderModel.WorkspaceEditReq, session ...*ghttp.Session) (int64, error) {
	ensureStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	owner := sessionLoginName(firstSession(session))
	current := getWorkspace(req.Name, owner)
	if current == nil {
		return 0, gerror.New("workspace does not exist")
	}
	if owner != "" && getTemplateForOwner(req.Template, owner) == nil {
		return 0, gerror.New("template does not exist")
	}
	previousRuntime, err := resolveWorkspaceState(workspaceUpsertInput{
		Name:         gconv.String(current["name"]),
		Owner:        gconv.String(current["owner"]),
		Template:     gconv.String(current["template"]),
		Status:       gconv.String(current["status"]),
		StatusClass:  gconv.String(current["statusClass"]),
		LastUsed:     gconv.String(current["lastUsed"]),
		Version:      gconv.String(current["version"]),
		Resources:    gconv.String(current["resources"]),
		AccessURL:    gconv.String(current["accessURL"]),
		Description:  gconv.String(current["description"]),
		Startup:      gconv.String(current["startupStatus"]),
		StartupClass: gconv.String(current["startupClass"]),
		Namespace:    gconv.String(current["namespace"]),
		CPU:          gconv.String(current["cpu"]),
		Memory:       gconv.String(current["memory"]),
		Uptime:       gconv.String(current["uptime"]),
	}, current)
	if err != nil {
		return 0, err
	}

	resolved, err := resolveWorkspaceState(workspaceUpsertInput{
		Name:         req.Name,
		Owner:        firstNonEmpty(owner, req.Owner),
		Template:     req.Template,
		Status:       req.Status,
		StatusClass:  req.StatusClass,
		LastUsed:     req.LastUsed,
		Version:      req.Version,
		Resources:    req.Resources,
		AccessURL:    req.Agent,
		Description:  req.Description,
		Startup:      req.BuildStatus,
		StartupClass: req.BuildClass,
		Namespace:    req.Branch,
		CPU:          req.CPU,
		Memory:       req.Memory,
		Uptime:       req.Uptime,
	}, current)
	if err != nil {
		return 0, err
	}
	if err := applyWorkspaceResources(resolved); err != nil {
		return 0, err
	}

	tx, err := db.Begin()
	if err != nil {
		if resolved.Namespace != previousRuntime.Namespace {
			_ = deleteWorkspaceResources(resolved)
		}
		_ = applyWorkspaceResources(previousRuntime)
		return 0, err
	}

	updateModel := tx.Table(workspaceTable).Data(g.Map{
		"owner":         resolved.Owner,
		"template_name": resolved.Template,
		"status":        resolved.Status,
		"status_class":  resolved.StatusClass,
		"last_used":     resolved.LastUsed,
		"version":       resolved.Version,
		"resources":     resolved.Resources,
		"agent":         resolved.AccessURL,
		"description":   resolved.Description,
		"build_status":  resolved.StartupStatus,
		"build_class":   resolved.StartupClass,
		"branch":        resolved.Namespace,
		"cpu":           resolved.CPU,
		"memory":        resolved.Memory,
		"uptime":        resolved.Uptime,
	}).Where("name=?", req.Name)
	if owner != "" {
		updateModel.Where("owner=?", owner)
	}
	result, err := updateModel.Update()
	if err != nil {
		_ = tx.Rollback()
		if resolved.Namespace != previousRuntime.Namespace {
			_ = deleteWorkspaceResources(resolved)
		}
		_ = applyWorkspaceResources(previousRuntime)
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		if resolved.Namespace != previousRuntime.Namespace {
			_ = deleteWorkspaceResources(resolved)
		}
		_ = applyWorkspaceResources(previousRuntime)
		return 0, err
	}

	if resolved.Namespace != previousRuntime.Namespace {
		if err := deleteWorkspaceResources(previousRuntime); err != nil {
			return 0, err
		}
	}

	return result.RowsAffected()
}

func DeleteWorkspace(name string, session ...*ghttp.Session) (int64, error) {
	ensureStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}
	owner := sessionLoginName(firstSession(session))
	current := getWorkspace(name, owner)
	if current != nil {
		if err := deleteWorkspaceResources(runtimeFromWorkspaceRecord(current)); err != nil {
			return 0, err
		}
	}

	model := db.Table(workspaceTable).Where("name=?", name)
	if owner != "" {
		model.Where("owner=?", owner)
	}
	result, err := model.Delete()
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

func runtimeFromWorkspaceRecord(current g.Map) workspaceRuntime {
	return workspaceRuntime{
		Name:      gconv.String(current["name"]),
		KubeName:  sanitizeKubeName(gconv.String(current["name"])),
		Namespace: gconv.String(current["namespace"]),
		AppType:   normalizeTemplateAppType(gconv.String(current["appType"])),
	}
}

func AddTemplate(req *coderModel.TemplateAddReq, session *ghttp.Session) (int64, error) {
	ensureStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	if getTemplate(req.Name) != nil {
		return 0, gerror.New("template already exists")
	}

	creator := "system"
	if user := userService.GetProfile(session); user != nil {
		creator = user.LoginName
	}

	result, err := db.Table(templateTable).Insert(g.Map{
		"name":            req.Name,
		"display_name":    req.DisplayName,
		"app_type":        normalizeTemplateAppType(req.AppType),
		"description":     req.Description,
		"image_repo":      req.ImageRepo,
		"init_script":     req.InitScript,
		"version":         normalizeTemplateVersion(req.AppType, req.Version),
		"cpu":             req.CPU,
		"memory":          req.Memory,
		"disk":            req.Disk,
		"workspace_count": 0,
		"updated_at":      "Just now",
		"owner":           creator,
		"status":          "Active",
		"status_class":    "success",
		"created_at":      gtime.Now(),
		"_create_by":      creator,
	})
	if err != nil {
		return 0, err
	}

	return result.LastInsertId()
}

func EditTemplate(req *coderModel.TemplateEditReq, session ...*ghttp.Session) (int64, error) {
	ensureStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	owner := sessionLoginName(firstSession(session))
	if getTemplateForOwner(req.Name, owner) == nil {
		return 0, gerror.New("template does not exist")
	}

	model := db.Table(templateTable).Data(g.Map{
		"display_name": req.DisplayName,
		"app_type":     normalizeTemplateAppType(req.AppType),
		"description":  req.Description,
		"image_repo":   req.ImageRepo,
		"init_script":  req.InitScript,
		"version":      normalizeTemplateVersion(req.AppType, req.Version),
		"cpu":          req.CPU,
		"memory":       req.Memory,
		"disk":         req.Disk,
		"updated_at":   "Just now",
	}).Where("name=?", req.Name)
	if owner != "" {
		model.Where("owner=?", owner)
	}
	result, err := model.Update()
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

func DeleteTemplate(name string, session ...*ghttp.Session) (int64, error) {
	ensureStorage()
	db, err := gdb.Instance()
	if err != nil {
		return 0, err
	}

	owner := sessionLoginName(firstSession(session))
	if getTemplateForOwner(name, owner) == nil {
		return 0, gerror.New("template does not exist")
	}

	model := db.Table(templateTable).Where("name=?", name)
	if owner != "" {
		model.Where("owner=?", owner)
	}
	result, err := model.Delete()
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

func ensureStorage() {
	storageInitOnce.Do(func() {
		db, err := gdb.Instance()
		if err != nil {
			return
		}

		_, _ = db.Exec(`
CREATE TABLE IF NOT EXISTS coder_workspace (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name VARCHAR(64) NOT NULL UNIQUE,
	owner VARCHAR(64) NOT NULL,
	template_name VARCHAR(64) NOT NULL,
	status VARCHAR(32) NOT NULL,
	status_class VARCHAR(32) NOT NULL,
	last_used VARCHAR(64) NOT NULL,
	version VARCHAR(32) NOT NULL,
	resources VARCHAR(64) NOT NULL,
	agent VARCHAR(64) NOT NULL,
	description VARCHAR(255) NOT NULL,
	build_status VARCHAR(32) NOT NULL,
	build_class VARCHAR(32) NOT NULL,
	branch VARCHAR(128) NOT NULL,
	cpu VARCHAR(32) NOT NULL,
	memory VARCHAR(64) NOT NULL,
	uptime VARCHAR(32) NOT NULL,
	_create_by VARCHAR(64) NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL
)`)

		_, _ = db.Exec(`
	CREATE TABLE IF NOT EXISTS coder_template (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name VARCHAR(64) NOT NULL UNIQUE,
		display_name VARCHAR(64) NOT NULL,
		app_type VARCHAR(32) NOT NULL DEFAULT 'webtop',
		description VARCHAR(255) NOT NULL,
		image_repo VARCHAR(255) NOT NULL DEFAULT '',
		init_script TEXT NOT NULL DEFAULT '',
		version VARCHAR(32) NOT NULL,
		cpu VARCHAR(32) NOT NULL DEFAULT '2',
		memory VARCHAR(32) NOT NULL DEFAULT '4Gi',
		disk VARCHAR(32) NOT NULL DEFAULT '20Gi',
	workspace_count INTEGER NOT NULL DEFAULT 0,
	updated_at VARCHAR(64) NOT NULL,
	owner VARCHAR(64) NOT NULL,
	status VARCHAR(32) NOT NULL,
	status_class VARCHAR(32) NOT NULL,
	_create_by VARCHAR(64) NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL
	)`)

		ensureTableColumn(db, workspaceTable, "_create_by", `ALTER TABLE coder_workspace ADD COLUMN _create_by VARCHAR(64) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, templateTable, "image_repo", `ALTER TABLE coder_template ADD COLUMN image_repo VARCHAR(255) NOT NULL DEFAULT ''`)
		ensureTableColumn(db, templateTable, "app_type", `ALTER TABLE coder_template ADD COLUMN app_type VARCHAR(32) NOT NULL DEFAULT 'webtop'`)
		ensureTableColumn(db, templateTable, "init_script", `ALTER TABLE coder_template ADD COLUMN init_script TEXT NOT NULL DEFAULT ''`)
		ensureTableColumn(db, templateTable, "cpu", `ALTER TABLE coder_template ADD COLUMN cpu VARCHAR(32) NOT NULL DEFAULT '2'`)
		ensureTableColumn(db, templateTable, "memory", `ALTER TABLE coder_template ADD COLUMN memory VARCHAR(32) NOT NULL DEFAULT '4Gi'`)
		ensureTableColumn(db, templateTable, "disk", `ALTER TABLE coder_template ADD COLUMN disk VARCHAR(32) NOT NULL DEFAULT '20Gi'`)
		ensureTableColumn(db, templateTable, "_create_by", `ALTER TABLE coder_template ADD COLUMN _create_by VARCHAR(64) NOT NULL DEFAULT ''`)
		seedBuiltinTemplates(db)
	})
}

func activeUserCount() int {
	count := 0
	for _, user := range ListUsers() {
		if user["status"] == "Active" {
			count++
		}
	}
	return count
}

func ensureTableColumn(db gdb.DB, tableName string, columnName string, alterSQL string) {
	result, err := db.GetAll("PRAGMA table_info(" + tableName + ")")
	if err != nil {
		return
	}

	for _, item := range result {
		if item["name"].String() == columnName {
			return
		}
	}

	_, _ = db.Exec(alterSQL)
}

func getTemplate(name string) g.Map {
	return getTemplateForOwner(name, "")
}

func getTemplateForOwner(name string, owner string) g.Map {
	db, err := gdb.Instance()
	if err != nil {
		return nil
	}
	model := db.Table(templateTable).Where("name=?", name)
	if owner != "" {
		model.Where("owner=?", owner)
	}
	item, err := model.One()
	if err != nil || item == nil || item.IsEmpty() {
		return nil
	}
	return g.Map{
		"name":        item["name"].String(),
		"displayName": item["display_name"].String(),
		"appType":     normalizeTemplateAppType(item["app_type"].String()),
		"description": item["description"].String(),
		"imageRepo":   item["image_repo"].String(),
		"initScript":  item["init_script"].String(),
		"version":     item["version"].String(),
		"cpu":         item["cpu"].String(),
		"memory":      item["memory"].String(),
		"disk":        item["disk"].String(),
		"workspaces":  item["workspace_count"].Int(),
		"updatedAt":   item["updated_at"].String(),
		"owner":       item["owner"].String(),
		"status":      item["status"].String(),
		"statusClass": item["status_class"].String(),
	}
}

func normalizeTemplateAppType(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	switch value {
	case "vscode", "coder-server", "code-server":
		return "code-server"
	case "nebula-code-server":
		return "nebula-code-server"
	case "":
		return "webtop"
	default:
		return value
	}
}

func runtimeFamily(appType string) string {
	return templateImageAdapterFor(appType).access.family
}

type appAccessSpec struct {
	family    string
	scheme    string
	port      int32
	label     string
	browserUI bool
}

type templateImageAdapter struct {
	access          appAccessSpec
	defaultVersion  string
	needsDevShm     bool
	startupProbe    string
	readinessProbe  string
	startupFailures int32
	publicURLMode   string
	publicURLPath   string
	directAccessURL bool
}

var defaultTemplateImageAdapter = templateImageAdapter{
	access:         appAccessSpec{family: "web", scheme: "http", port: 80, label: "打开应用", browserUI: true},
	defaultVersion: "ubuntu-kde-34303aca-ls95",
}

var templateImageAdapters = map[string]templateImageAdapter{
	"code-server": {
		access:         appAccessSpec{family: "code-server", scheme: "http", port: 8443, label: "打开 code-server", browserUI: true},
		defaultVersion: "4.115.0-ls332",
		needsDevShm:    true,
	},
	"nebula-code-server": {
		access:         appAccessSpec{family: "code-server", scheme: "http", port: 8443, label: "打开 Nebula code-server", browserUI: true},
		defaultVersion: "4.115.0-ls332",
		needsDevShm:    true,
	},
	"webtop": {
		access:         appAccessSpec{family: "desktop", scheme: "https", port: 3001, label: "打开 Webtop", browserUI: true},
		defaultVersion: "ubuntu-kde-34303aca-ls95",
	},
	"joplin": {
		access:         appAccessSpec{family: "desktop", scheme: "https", port: 3001, label: "打开 Joplin", browserUI: true},
		defaultVersion: "v3.5.13-ls43",
	},
	"libreoffice": {
		access:         appAccessSpec{family: "desktop", scheme: "https", port: 3001, label: "打开 LibreOffice", browserUI: true},
		defaultVersion: "25.8.1.1-r5-ls188",
	},
	"weixin": {
		access:         appAccessSpec{family: "desktop", scheme: "https", port: 3001, label: "打开 Weixin", browserUI: true},
		defaultVersion: "962ea5cb-ls21",
	},
	"papermerge": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 8000, label: "打开 Papermerge", browserUI: true},
		defaultVersion: "v2.0.1-ls60",
	},
	"radarr": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 7878, label: "打开 Radarr", browserUI: true},
		defaultVersion: "6.1.1.10360-ls299",
	},
	"changedetection.io": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 5000, label: "打开 changedetection.io", browserUI: true},
		defaultVersion: "0.54.9-ls283",
		publicURLMode:  "portal",
	},
	"calibre-web": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 8083, label: "打开 Calibre-Web", browserUI: true},
		defaultVersion: "0.6.26-ls378",
		publicURLMode:  "portal",
	},
	"mstream": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 3000, label: "打开 mStream", browserUI: true},
		defaultVersion: "v6.2.0-ls227",
		publicURLMode:  "portal",
	},
	"ubooquity": {
		access:          appAccessSpec{family: "web", scheme: "http", port: 2202, label: "打开 Ubooquity", browserUI: true},
		defaultVersion:  "3.1.0-ls84",
		publicURLMode:   "nodeport",
		publicURLPath:   "/ubooquity/",
		directAccessURL: true,
	},
	"nextcloud": {
		access:         appAccessSpec{family: "web", scheme: "https", port: 443, label: "打开 Nextcloud", browserUI: true},
		defaultVersion: "33.0.2-ls425",
	},
	"bookstack": {
		access:          appAccessSpec{family: "web", scheme: "http", port: 80, label: "打开 BookStack", browserUI: true},
		defaultVersion:  "v26.03.3-ls256",
		startupProbe:    "/login",
		readinessProbe:  "/login",
		startupFailures: 60,
		publicURLMode:   "portal-or-nodeport",
	},
	"grav": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 80, label: "打开 Grav", browserUI: true},
		defaultVersion: "1.7.49.5-ls243",
	},
	"pairdrop": {
		access:         appAccessSpec{family: "web", scheme: "http", port: 3000, label: "打开 PairDrop", browserUI: true},
		defaultVersion: "v1.11.2-ls135",
	},
	"piper": {
		access:         appAccessSpec{family: "service", scheme: "http", port: 10200, label: "连接 Piper 服务", browserUI: false},
		defaultVersion: "2.2.2-ls105",
	},
	"faster-whisper": {
		access:         appAccessSpec{family: "service", scheme: "http", port: 10300, label: "连接 faster-whisper 服务", browserUI: false},
		defaultVersion: "gpu-v3.1.0-ls36",
	},
}

func templateImageAdapterFor(appType string) templateImageAdapter {
	if adapter, ok := templateImageAdapters[normalizeTemplateAppType(appType)]; ok {
		return adapter
	}
	return defaultTemplateImageAdapter
}

func BuiltinTemplateAppTypes() []string {
	appTypes := make([]string, 0, len(templateImageAdapters))
	for appType := range templateImageAdapters {
		appTypes = append(appTypes, appType)
	}
	sort.Strings(appTypes)
	return appTypes
}

func accessSpec(appType string) appAccessSpec {
	return templateImageAdapterFor(appType).access
}

func launchLabel(appType string) string {
	return accessSpec(appType).label
}

func canLaunchInBrowser(appType string) bool {
	return accessSpec(appType).browserUI
}

func defaultTemplateVersion(appType string) string {
	return templateImageAdapterFor(appType).defaultVersion
}

func defaultTemplateImageRepo(appType string) string {
	switch normalizeTemplateAppType(appType) {
	case "nextcloud":
		if image := strings.TrimSpace(os.Getenv("NEBULA_WORKSPACE_NEXTCLOUD_IMAGE")); image != "" {
			return image
		}
		return "lscr.io/linuxserver/nextcloud"
	case "code-server":
		return "lscr.io/linuxserver/code-server"
	case "nebula-code-server":
		if image := strings.TrimSpace(os.Getenv("NEBULA_WORKSPACE_CODE_SERVER_IMAGE")); image != "" {
			return image
		}
		return "nebula-code-server"
	default:
		return ""
	}
}

func normalizeTemplateVersion(appType, version string) string {
	version = strings.TrimSpace(version)
	if version == "" {
		return defaultTemplateVersion(appType)
	}
	return version
}

func seedBuiltinTemplates(db gdb.DB) {
	_, _ = db.Exec(`INSERT OR IGNORE INTO coder_template
	(name, display_name, app_type, description, image_repo, init_script, version, cpu, memory, disk, workspace_count, updated_at, owner, status, status_class, _create_by, created_at)
	VALUES
	('coder-vscode', 'code-server', 'code-server', 'LinuxServer code-server template exposed through the portal reverse proxy.', ?, '#!/bin/sh
set -e
mkdir -p /config/workspace
echo coder-server-ready > /config/workspace/template.txt
	', '4.115.0-ls332', '2', '4Gi', '20Gi', 0, 'Built in', 'system', 'Active', 'success', 'system', CURRENT_TIMESTAMP)`, defaultTemplateImageRepo("code-server"))
	_, _ = db.Exec(`UPDATE coder_template
SET display_name='code-server',
    description='LinuxServer code-server template exposed through the portal reverse proxy.',
    image_repo=?,
    version='4.115.0-ls332',
    app_type='code-server',
    status='Active',
    status_class='success',
    updated_at='Built in'
WHERE name='coder-vscode'`, defaultTemplateImageRepo("code-server"))
	_, _ = db.Exec(`UPDATE coder_template
SET display_name='code-server',
    description='LinuxServer code-server template exposed through the portal reverse proxy.',
    image_repo=?,
    version='4.115.0-ls332',
    app_type='code-server',
    status='Active',
    status_class='success',
    updated_at='Built in'
WHERE name='coder-server'`, defaultTemplateImageRepo("code-server"))
	_, _ = db.Exec(`UPDATE coder_template
SET version='v2.0.1-ls60',
    updated_at='Built in'
WHERE app_type='papermerge'`)
	_, _ = db.Exec(`UPDATE coder_template
SET display_name='Nextcloud',
    description='Nextcloud template exposed through the portal reverse proxy.',
    image_repo=?,
    version='33.0.2-ls425',
    app_type='nextcloud',
    status='Active',
    status_class='success',
    updated_at='Built in'
WHERE app_type='nextcloud' OR name='nextcloud' OR display_name='nextcloud'`, defaultTemplateImageRepo("nextcloud"))
	_, _ = db.Exec(`DELETE FROM coder_template
WHERE app_type='radarr' OR name='radarr' OR display_name='radarr'`)
}

func boolLabel(v bool) string {
	if v {
		return "Enabled"
	}
	return "Disabled"
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
