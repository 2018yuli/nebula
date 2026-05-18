package module

import (
	"nebula/app/controller/module/coder"
	"nebula/app/service/middleware/auth"
	"nebula/app/service/middleware/router"
	coderService "nebula/app/service/module/coder"
)

func init() {
	coderService.EnsureProjectManagementStorage()
	coderService.EnsureTaskManagementStorage()

	g1 := router.New("admin", "/coder", auth.Auth)
	g1.GET("/", "", coder.WorkspaceList)
	g1.GET("/workspaces", "", coder.WorkspaceList)
	g1.GET("/workspace", "", coder.WorkspaceDetail)
	g1.GET("/templates", "", coder.TemplateList)
	g1.GET("/projects", "", coder.ProjectList)
	g1.GET("/tasks", "", coder.TaskList)
	g1.GET("/users", "", coder.UserList)
	g1.GET("/deployment", "", coder.Deployment)

	g2 := router.New("admin", "/coder/api", auth.Auth)
	g2.GET("/dashboard", "", coder.DashboardDataApi)
	g2.GET("/workspaces", "", coder.WorkspaceListApi)
	g2.GET("/workspace", "", coder.WorkspaceDetailApi)
	g2.POST("/workspace/add", "", coder.WorkspaceAddApi)
	g2.POST("/workspace/edit", "", coder.WorkspaceEditApi)
	g2.POST("/workspace/remove", "", coder.WorkspaceDeleteApi)
	g2.GET("/templates", "", coder.TemplateListApi)
	g2.POST("/template/add", "", coder.TemplateAddApi)
	g2.POST("/template/edit", "", coder.TemplateEditApi)
	g2.POST("/template/remove", "", coder.TemplateDeleteApi)
	g2.GET("/projects", "", coder.ProjectListApi)
	g2.POST("/project/add", "", coder.ProjectAddApi)
	g2.POST("/project/edit", "", coder.ProjectEditApi)
	g2.POST("/project/remove", "", coder.ProjectDeleteApi)
	g2.GET("/project/no-exist", "", coder.ProjectNoExistApi)
	g2.GET("/project/name-exist", "", coder.ProjectNameExistApi)
	g2.GET("/tasks", "", coder.TaskListApi)
	g2.POST("/task/add", "", coder.TaskAddApi)
	g2.POST("/task/edit", "", coder.TaskEditApi)
	g2.POST("/task/remove", "", coder.TaskDeleteApi)
	g2.POST("/task/reorder", "", coder.TaskReorderApi)
	g2.POST("/task/assign", "", coder.TaskAssignApi)
	g2.POST("/task/complete", "", coder.TaskCompleteApi)
	g2.POST("/task/close", "", coder.TaskCloseApi)
	g2.GET("/task/codex-log", "", coder.TaskCodexLogApi)
	g2.GET("/users", "", coder.UserListApi)
	g2.GET("/deployment", "", coder.DeploymentDataApi)
}
