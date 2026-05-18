package coder

// WorkspaceAddReq is the request payload for creating a workspace.
type WorkspaceAddReq struct {
	Name        string `p:"name" v:"required#Workspace name cannot be empty"`
	Owner       string `p:"owner"`
	Template    string `p:"template" v:"required#Template cannot be empty"`
	Status      string `p:"status"`
	StatusClass string `p:"statusClass"`
	LastUsed    string `p:"lastUsed"`
	Version     string `p:"version"`
	Resources   string `p:"resources"`
	Agent       string `p:"agent"`
	Description string `p:"description"`
	BuildStatus string `p:"buildStatus"`
	BuildClass  string `p:"buildClass"`
	Branch      string `p:"branch"`
	CPU         string `p:"cpu"`
	Memory      string `p:"memory"`
	Uptime      string `p:"uptime"`
}

// WorkspaceEditReq is the request payload for updating a workspace.
type WorkspaceEditReq struct {
	Name        string `p:"name" v:"required#Workspace name cannot be empty"`
	Owner       string `p:"owner"`
	Template    string `p:"template" v:"required#Template cannot be empty"`
	Status      string `p:"status"`
	StatusClass string `p:"statusClass"`
	LastUsed    string `p:"lastUsed"`
	Version     string `p:"version"`
	Resources   string `p:"resources"`
	Agent       string `p:"agent"`
	Description string `p:"description"`
	BuildStatus string `p:"buildStatus"`
	BuildClass  string `p:"buildClass"`
	Branch      string `p:"branch"`
	CPU         string `p:"cpu"`
	Memory      string `p:"memory"`
	Uptime      string `p:"uptime"`
}

// TemplateAddReq is the request payload for creating a template.
type TemplateAddReq struct {
	Name        string `p:"name" v:"required#Template key cannot be empty"`
	DisplayName string `p:"displayName" v:"required#Template display name cannot be empty"`
	AppType     string `p:"appType"`
	Description string `p:"description"`
	ImageRepo   string `p:"imageRepo" v:"required#Image repo cannot be empty"`
	InitScript  string `p:"initScript"`
	Version     string `p:"version"`
	CPU         string `p:"cpu" v:"required#CPU cannot be empty"`
	Memory      string `p:"memory" v:"required#Memory cannot be empty"`
	Disk        string `p:"disk" v:"required#Disk cannot be empty"`
}

// TemplateEditReq is the request payload for updating a template.
type TemplateEditReq struct {
	Name        string `p:"name" v:"required#Template key cannot be empty"`
	DisplayName string `p:"displayName" v:"required#Template display name cannot be empty"`
	AppType     string `p:"appType"`
	Description string `p:"description"`
	ImageRepo   string `p:"imageRepo" v:"required#Image repo cannot be empty"`
	InitScript  string `p:"initScript"`
	Version     string `p:"version"`
	CPU         string `p:"cpu" v:"required#CPU cannot be empty"`
	Memory      string `p:"memory" v:"required#Memory cannot be empty"`
	Disk        string `p:"disk" v:"required#Disk cannot be empty"`
}

// ProjectAddReq is the request payload for creating a project.
type ProjectAddReq struct {
	ProjectNo         string `p:"projectNo" v:"required#Project code cannot be empty"`
	ProjectName       string `p:"projectName" v:"required#Project name cannot be empty"`
	ProjectRemark     string `p:"projectRemark"`
	ProjectAvatar     string `p:"projectAvatar"`
	GitRepositoryUrl  string `p:"gitRepositoryUrl" v:"required#Git repository URL cannot be empty"`
	ProjectStartDate  string `p:"projectStartDate"`
	ProjectEndDate    string `p:"projectEndDate"`
	IsCommon          int    `p:"isCommon"`
	Status            string `p:"status"`
	TaskCount         int    `p:"taskCount"`
	TaskCompleteCount int    `p:"taskCompleteCount"`
	TaskOverdueCount  int    `p:"taskOverdueCount"`
}

// ProjectEditReq is the request payload for updating a project.
type ProjectEditReq struct {
	Id                int64  `p:"id" v:"required#Project ID cannot be empty"`
	ProjectNo         string `p:"projectNo" v:"required#Project code cannot be empty"`
	ProjectName       string `p:"projectName" v:"required#Project name cannot be empty"`
	ProjectRemark     string `p:"projectRemark"`
	ProjectAvatar     string `p:"projectAvatar"`
	GitRepositoryUrl  string `p:"gitRepositoryUrl" v:"required#Git repository URL cannot be empty"`
	ProjectStartDate  string `p:"projectStartDate"`
	ProjectEndDate    string `p:"projectEndDate"`
	IsCommon          int    `p:"isCommon"`
	Status            string `p:"status"`
	TaskCount         int    `p:"taskCount"`
	TaskCompleteCount int    `p:"taskCompleteCount"`
	TaskOverdueCount  int    `p:"taskOverdueCount"`
}

// TaskAddReq is the request payload for creating a task.
type TaskAddReq struct {
	ProjectId     int64  `p:"projectId" v:"required#Project cannot be empty"`
	TaskName      string `p:"taskName" v:"required#Task name cannot be empty"`
	TaskRemark    string `p:"taskRemark"`
	TaskStartDate string `p:"taskStartDate"`
	TaskEndDate   string `p:"taskEndDate"`
	PlanDays      int    `p:"planDays"`
	ActualDays    int    `p:"actualDays"`
	OwnerName     string `p:"ownerName"`
	Confirmers    string `p:"confirmers"`
	Status        string `p:"status"`
	Priority      string `p:"priority"`
	IsMilestone   int    `p:"isMilestone"`
	ParentId      int64  `p:"parentId"`
}

// TaskEditReq is the request payload for updating a task.
type TaskEditReq struct {
	Id            int64  `p:"id" v:"required#Task ID cannot be empty"`
	ProjectId     int64  `p:"projectId" v:"required#Project cannot be empty"`
	TaskName      string `p:"taskName" v:"required#Task name cannot be empty"`
	TaskRemark    string `p:"taskRemark"`
	TaskStartDate string `p:"taskStartDate"`
	TaskEndDate   string `p:"taskEndDate"`
	PlanDays      int    `p:"planDays"`
	ActualDays    int    `p:"actualDays"`
	OwnerName     string `p:"ownerName"`
	Confirmers    string `p:"confirmers"`
	Status        string `p:"status"`
	Priority      string `p:"priority"`
	IsMilestone   int    `p:"isMilestone"`
	ParentId      int64  `p:"parentId"`
}

// TaskReorderReq is one row in a project task tree reorder request.
type TaskReorderReq struct {
	Id         int64 `json:"id"`
	ParentId   int64 `json:"parentId"`
	TableIndex int   `json:"tableIndex"`
}

// TaskAssignReq is the request payload for delegating a task to Codex.
type TaskAssignReq struct {
	Id       int64  `p:"id" v:"required#Task ID cannot be empty"`
	Template string `p:"template"`
}

// TaskCompleteReq is the request payload for completing a delegated task.
type TaskCompleteReq struct {
	Id int64 `p:"id" v:"required#Task ID cannot be empty"`
}

// TaskCloseReq is the request payload for closing a delegated task workspace.
type TaskCloseReq struct {
	Id int64 `p:"id" v:"required#Task ID cannot be empty"`
}

// TaskCodexLogReq is the request payload for reading a delegated task Codex log.
type TaskCodexLogReq struct {
	Id int64 `p:"id" v:"required#Task ID cannot be empty"`
}
