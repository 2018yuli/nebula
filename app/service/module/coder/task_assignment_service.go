package coder

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	coderModel "nebula/app/model/module/coder"

	"github.com/gogf/gf/database/gdb"
	"github.com/gogf/gf/errors/gerror"
	"github.com/gogf/gf/frame/g"
	"github.com/gogf/gf/net/ghttp"
	"github.com/gogf/gf/os/gtime"
	"github.com/gogf/gf/util/gconv"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/remotecommand"
)

var nonBranchChar = regexp.MustCompile(`[^a-zA-Z0-9._/-]+`)

type githubRepoRef struct {
	Owner string
	Repo  string
}

// AssignTask delegates a task to the code-server/Codex workspace.
func AssignTask(req *coderModel.TaskAssignReq, session *ghttp.Session) (g.Map, error) {
	ensureTaskStorage()
	if req == nil || req.Id <= 0 {
		return nil, gerror.New("task ID is required")
	}
	task := GetTaskForSession(req.Id, session)
	if task == nil {
		return nil, gerror.New("task does not exist")
	}
	project, err := projectAssignmentRecord(gconv.Int64(task["projectId"]))
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(gconv.String(project["gitRepositoryUrl"])) == "" {
		return nil, gerror.New("project git repository URL is required")
	}
	if strings.TrimSpace(gconv.String(project["sshPrivateKey"])) == "" {
		return nil, gerror.New("project SSH private key is missing")
	}
	templateName, template := resolveTaskAssignmentTemplate(strings.TrimSpace(req.Template), session)
	if template == nil {
		return nil, gerror.New("no nebula-code-server template is available")
	}
	if !templateUsesNebulaCodeServerImage(template) {
		return nil, gerror.New("template image must use nebula-code-server")
	}

	workspaceName := taskWorkspaceName(req.Id)
	branch := workspaceName
	taskFile := "CODEX_TASK_" + gconv.String(req.Id) + ".md"
	taskBody := codexTaskBody(project, task, branch)

	if err := ensureTaskWorkspace(workspaceName, templateName, session); err != nil {
		return nil, err
	}

	stdout, stderr, err := runTaskAssignmentInWorkspace(project, task, workspaceName, branch, taskFile, taskBody)
	if err != nil {
		message := strings.TrimSpace(stderr)
		if message == "" {
			message = strings.TrimSpace(stdout)
		}
		if message == "" {
			message = err.Error()
		}
		return nil, gerror.New("failed to delegate task: " + message)
	}

	taskPath := parseAssignmentValue(stdout, "TASK_FILE")
	if taskPath == "" {
		taskPath = taskFile
	}
	codexStatus := firstNonEmpty(parseAssignmentValue(stdout, "CODEX_STATUS"), "Codex Starting")
	codexLog := parseAssignmentValue(stdout, "CODEX_LOG")

	db, err := gdb.Instance()
	if err != nil {
		return nil, err
	}
	_, err = db.Table(taskTable).Data(g.Map{
		"owner_name":        "code-server + Codex",
		"status":            "In Progress",
		"status_class":      taskStatusClass("In Progress"),
		"assignment_status": "Delegated",
		"assignment_branch": branch,
		"assignment_pr_url": "",
		"codex_task_file":   taskPath,
		"codex_status":      codexStatus,
		"codex_log_file":    codexLog,
		"assigned_at":       gtime.Now(),
		"updated_at":        gtime.Now(),
	}).Where("id=?", req.Id).Update()
	if err != nil {
		return nil, err
	}
	refreshProjectTaskStats(gconv.Int64(task["projectId"]))

	return g.Map{
		"taskId":        req.Id,
		"workspace":     workspaceName,
		"branch":        branch,
		"prUrl":         "",
		"codexTaskFile": taskPath,
		"codexStatus":   codexStatus,
		"codexLogFile":  codexLog,
		"stdout":        strings.TrimSpace(stdout),
	}, nil
}

// CompleteTask marks a delegated task complete and submits its branch for PR review.
func CompleteTask(req *coderModel.TaskCompleteReq, session *ghttp.Session) (g.Map, error) {
	ensureTaskStorage()
	if req == nil || req.Id <= 0 {
		return nil, gerror.New("task ID is required")
	}
	task := GetTaskForSession(req.Id, session)
	if task == nil {
		return nil, gerror.New("task does not exist")
	}
	project, err := projectAssignmentRecord(gconv.Int64(task["projectId"]))
	if err != nil {
		return nil, err
	}
	workspaceName := taskWorkspaceName(req.Id)
	workspace := GetWorkspaceForSession(workspaceName, session)
	if workspace == nil {
		return nil, gerror.New("task workspace does not exist; assign the task first")
	}

	branch := firstNonEmpty(gconv.String(task["assignmentBranch"]), workspaceName)
	taskFile := "CODEX_TASK_" + gconv.String(req.Id) + ".md"
	stdout, stderr, err := runTaskCompletionInWorkspace(project, task, workspaceName, branch, taskFile)
	if err != nil {
		message := strings.TrimSpace(stderr)
		if message == "" {
			message = strings.TrimSpace(stdout)
		}
		if message == "" {
			message = err.Error()
		}
		return nil, gerror.New("failed to complete task: " + message)
	}

	reviewURL := taskReviewURL(project, branch)

	db, err := gdb.Instance()
	if err != nil {
		return nil, err
	}
	_, err = db.Table(taskTable).Data(g.Map{
		"status":            "Completed",
		"status_class":      taskStatusClass("Completed"),
		"assignment_status": "Submitted",
		"assignment_branch": branch,
		"assignment_pr_url": reviewURL,
		"updated_at":        gtime.Now(),
	}).Where("id=?", req.Id).Update()
	if err != nil {
		return nil, err
	}
	refreshProjectTaskStats(gconv.Int64(task["projectId"]))

	return g.Map{
		"taskId":      req.Id,
		"workspace":   workspaceName,
		"branch":      branch,
		"prUrl":       reviewURL,
		"reviewPrUrl": taskPRReviewURL(reviewURL),
		"closePrUrl":  taskPRCloseURL(reviewURL),
		"stdout":      strings.TrimSpace(stdout),
	}, nil
}

// CloseTask deletes the delegated workspace after the task PR has been reviewed.
func CloseTask(req *coderModel.TaskCloseReq, session *ghttp.Session) (g.Map, error) {
	ensureTaskStorage()
	if req == nil || req.Id <= 0 {
		return nil, gerror.New("task ID is required")
	}
	task := GetTaskForSession(req.Id, session)
	if task == nil {
		return nil, gerror.New("task does not exist")
	}
	workspaceName := taskWorkspaceName(req.Id)
	_, err := DeleteWorkspace(workspaceName, session)
	if err != nil {
		return nil, err
	}
	db, err := gdb.Instance()
	if err != nil {
		return nil, err
	}
	_, err = db.Table(taskTable).Data(g.Map{
		"status":            "Closed",
		"status_class":      taskStatusClass("Closed"),
		"assignment_status": "Workspace Closed",
		"updated_at":        gtime.Now(),
	}).Where("id=?", req.Id).Update()
	if err != nil {
		return nil, err
	}
	refreshProjectTaskStats(gconv.Int64(task["projectId"]))
	return g.Map{
		"taskId":    req.Id,
		"workspace": workspaceName,
	}, nil
}

// TaskCodexLog reads the workspace-side Codex log and syncs the latest Codex status.
func TaskCodexLog(req *coderModel.TaskCodexLogReq, session *ghttp.Session) (g.Map, error) {
	ensureTaskStorage()
	if req == nil || req.Id <= 0 {
		return nil, gerror.New("task ID is required")
	}
	task := GetTaskForSession(req.Id, session)
	if task == nil {
		return nil, gerror.New("task does not exist")
	}
	workspaceName := taskWorkspaceName(req.Id)
	workspace := GetWorkspaceForSession(workspaceName, session)
	if workspace == nil {
		return nil, gerror.New("task workspace does not exist")
	}

	logFile := strings.TrimSpace(gconv.String(task["codexLogFile"]))
	if logFile == "" {
		project, err := projectAssignmentRecord(gconv.Int64(task["projectId"]))
		if err != nil {
			return nil, err
		}
		logFile = codexLogPath(project, req.Id)
	}
	statusFile := strings.TrimSuffix(logFile, ".log") + ".status"
	stdout, stderr, err := execTaskWorkspaceCommand(workspaceName, taskCodexLogCommand(logFile, statusFile))
	if err != nil {
		message := strings.TrimSpace(stderr)
		if message == "" {
			message = strings.TrimSpace(stdout)
		}
		if message == "" {
			message = err.Error()
		}
		return nil, gerror.New("failed to read Codex log: " + message)
	}
	status := firstNonEmpty(parseAssignmentValue(stdout, "CODEX_STATUS"), gconv.String(task["codexStatus"]))
	logText := parseBlockValue(stdout, "CODEX_LOG")
	if status != "" && status != gconv.String(task["codexStatus"]) {
		if db, err := gdb.Instance(); err == nil {
			_, _ = db.Table(taskTable).Data(g.Map{
				"codex_status": status,
				"updated_at":   gtime.Now(),
			}).Where("id=?", req.Id).Update()
		}
	}
	return g.Map{
		"taskId":       req.Id,
		"workspace":    workspaceName,
		"codexStatus":  status,
		"codexLogFile": logFile,
		"log":          logText,
	}, nil
}

func projectAssignmentRecord(projectId int64) (g.Map, error) {
	db, err := gdb.Instance()
	if err != nil {
		return nil, err
	}
	item, err := db.Table(projectTable).Where("id=? AND is_del=?", projectId, 0).One()
	if err != nil {
		return nil, err
	}
	if item == nil || item.IsEmpty() {
		return nil, gerror.New("project does not exist")
	}
	return g.Map{
		"id":               item["id"].Int64(),
		"projectNo":        item["project_no"].String(),
		"projectName":      item["project_name"].String(),
		"projectRemark":    item["project_remark"].String(),
		"gitRepositoryUrl": item["git_repository_url"].String(),
		"sshPrivateKey":    item["ssh_private_key"].String(),
	}, nil
}

func resolveTaskAssignmentTemplate(templateName string, session *ghttp.Session) (string, g.Map) {
	owner := sessionLoginName(session)
	if templateName != "" {
		template := getTemplateForOwner(templateName, owner)
		return templateName, template
	}

	for _, template := range ListTemplatesForSession(session) {
		if templateUsesNebulaCodeServerImage(template) {
			return gconv.String(template["name"]), template
		}
	}
	return "", nil
}

func templateUsesNebulaCodeServerImage(template g.Map) bool {
	imageRepo := strings.ToLower(strings.TrimSpace(gconv.String(template["imageRepo"])))
	return strings.Contains(imageRepo, "nebula-code-server")
}

func taskWorkspaceName(taskId int64) string {
	return "code" + gconv.String(taskId)
}

func codexLogPath(project g.Map, taskId int64) string {
	workspaceRoot := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.workspaceRoot")), "/config/workspace")
	projectDir := sanitizeProjectDir(gconv.String(project["projectNo"]))
	return workspaceRoot + "/" + projectDir + "/.codex/task-" + gconv.String(taskId) + ".log"
}

func codexTaskBody(project g.Map, task g.Map, branch string) string {
	var builder strings.Builder
	builder.WriteString("# Codex Task\n\n")
	builder.WriteString("- Project: " + gconv.String(project["projectName"]) + " (" + gconv.String(project["projectNo"]) + ")\n")
	builder.WriteString("- Task ID: " + gconv.String(task["id"]) + "\n")
	builder.WriteString("- Task: " + gconv.String(task["taskName"]) + "\n")
	builder.WriteString("- Branch: " + branch + "\n")
	builder.WriteString("- Delegated To: code-server + Codex\n\n")
	builder.WriteString("## Requirements\n\n")
	remark := strings.TrimSpace(gconv.String(task["taskRemark"]))
	if remark == "" {
		remark = "Complete the task described by the task title."
	}
	builder.WriteString(remark + "\n\n")
	return builder.String()
}

func ensureTaskWorkspace(name string, templateName string, session *ghttp.Session) error {
	if GetWorkspaceForSession(name, session) != nil {
		return nil
	}
	_, err := AddWorkspace(&coderModel.WorkspaceAddReq{
		Name:        name,
		Template:    templateName,
		Status:      "Starting",
		StatusClass: "warning",
		Description: "Codex task workspace " + name,
		Branch:      firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.namespace")), kubeConfigSummary().Namespace, "code"),
	}, session)
	return err
}

func runTaskAssignmentInWorkspace(project g.Map, task g.Map, workspaceName string, branch string, taskFile string, taskBody string) (string, string, error) {
	workspaceRoot := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.workspaceRoot")), "/config/workspace")
	baseBranch := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.baseBranch")), "main")
	command := taskAssignmentCommand(project, task, branch, taskFile, taskBody, workspaceRoot, baseBranch)
	return execTaskWorkspaceCommand(workspaceName, command)
}

func runTaskCompletionInWorkspace(project g.Map, task g.Map, workspaceName string, branch string, taskFile string) (string, string, error) {
	workspaceRoot := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.workspaceRoot")), "/config/workspace")
	baseBranch := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.baseBranch")), "main")
	command := taskCompletionCommand(project, task, branch, taskFile, workspaceRoot, baseBranch)
	return execTaskWorkspaceCommand(workspaceName, command)
}

func execTaskWorkspaceCommand(workspaceName string, command string) (string, string, error) {
	clientset, err := kubeClientset()
	if err != nil {
		return "", "", err
	}
	cfg, err := kubeRESTConfig()
	if err != nil {
		return "", "", err
	}
	namespace := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.namespace")), kubeConfigSummary().Namespace, "code")
	container := strings.TrimSpace(g.Cfg().GetString("taskAssignment.container"))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	podName, containerName, err := codeServerPod(ctx, clientset, namespace, sanitizeKubeName(workspaceName), container)
	if err != nil {
		return "", "", err
	}

	req := clientset.CoreV1().RESTClient().
		Post().
		Resource("pods").
		Name(podName).
		Namespace(namespace).
		SubResource("exec").
		VersionedParams(&corev1.PodExecOptions{
			Container: containerName,
			Command:   []string{"/bin/sh", "-lc", command},
			Stdout:    true,
			Stderr:    true,
		}, scheme.ParameterCodec)

	var stdout, stderr bytes.Buffer
	executor, err := remotecommand.NewSPDYExecutor(cfg, "POST", req.URL())
	if err != nil {
		return "", "", err
	}
	err = executor.Stream(remotecommand.StreamOptions{
		Stdout: &stdout,
		Stderr: &stderr,
	})
	return stdout.String(), stderr.String(), err
}

func codeServerPod(ctx context.Context, clientset kubernetes.Interface, namespace string, deploymentName string, container string) (string, string, error) {
	var lastErr error
	deadline := time.Now().Add(4 * time.Minute)
	for {
		podName, containerName, err := findCodeServerPod(ctx, clientset, namespace, deploymentName, container)
		if err == nil {
			return podName, containerName, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return "", "", ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	return "", "", lastErr
}

func findCodeServerPod(ctx context.Context, clientset kubernetes.Interface, namespace string, deploymentName string, container string) (string, string, error) {
	deployment, err := clientset.AppsV1().Deployments(namespace).Get(ctx, deploymentName, metav1.GetOptions{})
	if err != nil {
		if apierrors.IsNotFound(err) {
			return "", "", fmt.Errorf("deployment %s/%s not found", namespace, deploymentName)
		}
		return "", "", err
	}
	selector := metav1.FormatLabelSelector(deployment.Spec.Selector)
	pods, err := clientset.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return "", "", err
	}
	if len(pods.Items) == 0 {
		return "", "", fmt.Errorf("deployment %s/%s has no pods", namespace, deploymentName)
	}
	selected := pods.Items[0]
	running := false
	for _, pod := range pods.Items {
		if pod.Status.Phase == corev1.PodRunning {
			selected = pod
			running = true
			break
		}
	}
	if !running {
		return "", "", fmt.Errorf("deployment %s/%s pod is not running yet", namespace, deploymentName)
	}
	containerName := container
	if containerName == "" && len(selected.Spec.Containers) > 0 {
		containerName = selected.Spec.Containers[0].Name
	}
	if containerName == "" {
		return "", "", fmt.Errorf("pod %s has no container", selected.Name)
	}
	return selected.Name, containerName, nil
}

func taskAssignmentCommand(project g.Map, task g.Map, branch string, taskFile string, taskBody string, workspaceRoot string, baseBranch string) string {
	repoB64 := base64.StdEncoding.EncodeToString([]byte(gconv.String(project["gitRepositoryUrl"])))
	keyB64 := base64.StdEncoding.EncodeToString([]byte(gconv.String(project["sshPrivateKey"])))
	taskB64 := base64.StdEncoding.EncodeToString([]byte(taskBody))
	projectDir := sanitizeProjectDir(gconv.String(project["projectNo"]))
	taskNameB64 := base64.StdEncoding.EncodeToString([]byte(gconv.String(task["taskName"])))

	return fmt.Sprintf(`
set -eu
REPO_URL="$(printf '%%s' '%s' | base64 -d)"
SSH_PRIVATE_KEY="$(printf '%%s' '%s' | base64 -d)"
TASK_BODY_B64='%s'
TASK_NAME="$(printf '%%s' '%s' | base64 -d)"
WORKSPACE_ROOT='%s'
PROJECT_DIR='%s'
BRANCH='%s'
BASE_BRANCH='%s'
TASK_FILE='%s'
TASK_ID='%s'

fix_repo_permissions() {
  if [ "$(id -u)" = "0" ] && [ -n "${REPO_DIR:-}" ] && [ -d "$REPO_DIR" ]; then
    OWNER_UID="${PUID:-1000}"
    OWNER_GID="${PGID:-1000}"
    chown -R "$OWNER_UID:$OWNER_GID" "$REPO_DIR" 2>/dev/null || true
    chmod -R u+rwX,g+rwX "$REPO_DIR" 2>/dev/null || true
  fi
}

mkdir -p "$WORKSPACE_ROOT" "$HOME/.ssh"
printf '%%s\n' "$SSH_PRIVATE_KEY" > "$HOME/.ssh/coder_project_key"
chmod 600 "$HOME/.ssh/coder_project_key"
touch "$HOME/.ssh/known_hosts"
export GIT_SSH_COMMAND="ssh -i $HOME/.ssh/coder_project_key -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"

REPO_DIR="$WORKSPACE_ROOT/$PROJECT_DIR"
if [ ! -d "$REPO_DIR/.git" ]; then
  rm -rf "$REPO_DIR"
  git clone "$REPO_URL" "$REPO_DIR"
fi
git config --global --add safe.directory "$REPO_DIR" >/dev/null 2>&1 || true

cd "$REPO_DIR"
git remote set-url origin "$REPO_URL"
git fetch origin --prune || true
if git show-ref --verify --quiet "refs/heads/$BRANCH"; then
  git checkout "$BRANCH"
else
  git checkout -B "$BRANCH" "origin/$BASE_BRANCH" 2>/dev/null || git checkout -B "$BRANCH"
fi

touch .gitignore
grep -qxF 'CODEX_TASK_*.md' .gitignore || printf '\nCODEX_TASK_*.md\n' >> .gitignore
grep -qxF '.codex/start-task.sh' .gitignore || printf '.codex/start-task.sh\n' >> .gitignore
grep -qxF '.codex/task-*.log' .gitignore || printf '.codex/task-*.log\n' >> .gitignore
grep -qxF '.codex/task-*.status' .gitignore || printf '.codex/task-*.status\n' >> .gitignore
mkdir -p "$(dirname "$TASK_FILE")"
printf '%%s' "$TASK_BODY_B64" | base64 -d > "$TASK_FILE"

CODEX_DIR="$REPO_DIR/.codex"
CODEX_SCRIPT="$CODEX_DIR/start-task.sh"
CODEX_LOG="$CODEX_DIR/task-$TASK_ID.log"
CODEX_STATUS_FILE="$CODEX_DIR/task-$TASK_ID.status"
mkdir -p "$CODEX_DIR"
cat > "$CODEX_SCRIPT" <<'CODEX_RUNNER'
#!/bin/sh
set -eu

if [ "${NEBULA_CODEX_API_KEY:-}" = "__REPLACE_WITH_YOUR_LLM_API_KEY__" ]; then
  unset NEBULA_CODEX_API_KEY
fi
if [ -n "${NEBULA_CODEX_API_KEY:-}" ] && [ -z "${OPENAI_API_KEY:-}" ]; then
  export OPENAI_API_KEY="$NEBULA_CODEX_API_KEY"
fi
if [ -d /config ]; then
  export HOME=/config
fi
mkdir -p "$HOME/.codex"
export CODEX_HOME="${CODEX_HOME:-$HOME/.codex}"
python3 - "$CODEX_HOME/auth.json" "${OPENAI_API_KEY:-}" <<'PY'
import json
import sys

path, api_key = sys.argv[1], sys.argv[2]
with open(path, "w", encoding="utf-8") as auth_file:
    json.dump({
        "auth_mode": "apikey",
        "OPENAI_API_KEY": api_key,
    }, auth_file, indent=2)
    auth_file.write("\n")
PY
chmod 600 "$CODEX_HOME/auth.json" 2>/dev/null || true

{
  echo "Codex task $TASK_ID started at $(date -Iseconds)"
  echo "Repository: $REPO_DIR"
  echo "Task file: $TASK_FILE"
  if ! command -v codex >/dev/null 2>&1; then
    echo "Codex CLI is not installed"
    echo "Codex Failed" > "$CODEX_STATUS_FILE"
    exit 127
  fi
  echo "Codex Running" > "$CODEX_STATUS_FILE"
  codex --version || true
  if codex exec --cd "$REPO_DIR" --dangerously-bypass-approvals-and-sandbox < "$REPO_DIR/$TASK_FILE"; then
    echo "Codex Ready For Review" > "$CODEX_STATUS_FILE"
    echo "Codex task $TASK_ID completed at $(date -Iseconds)"
  else
    code="$?"
    echo "Codex Failed" > "$CODEX_STATUS_FILE"
    echo "Codex task $TASK_ID failed with exit code $code at $(date -Iseconds)"
    exit "$code"
  fi
} >> "$CODEX_LOG" 2>&1
CODEX_RUNNER
chmod +x "$CODEX_SCRIPT"
echo "Codex Starting" > "$CODEX_STATUS_FILE"
fix_repo_permissions
chown -R abc:abc "$CODEX_DIR" 2>/dev/null || true
if command -v s6-setuidgid >/dev/null 2>&1; then
  if command -v nohup >/dev/null 2>&1; then
    nohup env REPO_DIR="$REPO_DIR" TASK_FILE="$TASK_FILE" TASK_ID="$TASK_ID" CODEX_LOG="$CODEX_LOG" CODEX_STATUS_FILE="$CODEX_STATUS_FILE" s6-setuidgid abc "$CODEX_SCRIPT" >/dev/null 2>&1 &
  else
    env REPO_DIR="$REPO_DIR" TASK_FILE="$TASK_FILE" TASK_ID="$TASK_ID" CODEX_LOG="$CODEX_LOG" CODEX_STATUS_FILE="$CODEX_STATUS_FILE" s6-setuidgid abc "$CODEX_SCRIPT" >/dev/null 2>&1 &
  fi
else
  if command -v nohup >/dev/null 2>&1; then
    nohup env REPO_DIR="$REPO_DIR" TASK_FILE="$TASK_FILE" TASK_ID="$TASK_ID" CODEX_LOG="$CODEX_LOG" CODEX_STATUS_FILE="$CODEX_STATUS_FILE" "$CODEX_SCRIPT" >/dev/null 2>&1 &
  else
    env REPO_DIR="$REPO_DIR" TASK_FILE="$TASK_FILE" TASK_ID="$TASK_ID" CODEX_LOG="$CODEX_LOG" CODEX_STATUS_FILE="$CODEX_STATUS_FILE" "$CODEX_SCRIPT" >/dev/null 2>&1 &
  fi
fi

git checkout "$BRANCH" >/dev/null 2>&1 || true
printf 'BRANCH=%%s\n' "$BRANCH"
printf 'TASK_FILE=%%s\n' "$REPO_DIR/$TASK_FILE"
printf 'CODEX_STATUS=%%s\n' "Codex Starting"
printf 'CODEX_LOG=%%s\n' "$CODEX_LOG"
`, repoB64, keyB64, taskB64, taskNameB64, shellQuote(workspaceRoot), shellQuote(projectDir), shellQuote(branch), shellQuote(baseBranch), shellQuote(taskFile), shellQuote(gconv.String(task["id"])))
}

func taskCompletionCommand(project g.Map, task g.Map, branch string, taskFile string, workspaceRoot string, baseBranch string) string {
	repoB64 := base64.StdEncoding.EncodeToString([]byte(gconv.String(project["gitRepositoryUrl"])))
	keyB64 := base64.StdEncoding.EncodeToString([]byte(gconv.String(project["sshPrivateKey"])))
	projectDir := sanitizeProjectDir(gconv.String(project["projectNo"]))
	taskNameB64 := base64.StdEncoding.EncodeToString([]byte(gconv.String(task["taskName"])))

	return fmt.Sprintf(`
set -eu
REPO_URL="$(printf '%%s' '%s' | base64 -d)"
SSH_PRIVATE_KEY="$(printf '%%s' '%s' | base64 -d)"
TASK_NAME="$(printf '%%s' '%s' | base64 -d)"
WORKSPACE_ROOT='%s'
PROJECT_DIR='%s'
BRANCH='%s'
BASE_BRANCH='%s'
TASK_FILE='%s'
TASK_ID='%s'

fix_repo_permissions() {
  if [ "$(id -u)" = "0" ] && [ -n "${REPO_DIR:-}" ] && [ -d "$REPO_DIR" ]; then
    OWNER_UID="${PUID:-1000}"
    OWNER_GID="${PGID:-1000}"
    chown -R "$OWNER_UID:$OWNER_GID" "$REPO_DIR" 2>/dev/null || true
    chmod -R u+rwX,g+rwX "$REPO_DIR" 2>/dev/null || true
  fi
}

mkdir -p "$WORKSPACE_ROOT" "$HOME/.ssh"
printf '%%s\n' "$SSH_PRIVATE_KEY" > "$HOME/.ssh/coder_project_key"
chmod 600 "$HOME/.ssh/coder_project_key"
touch "$HOME/.ssh/known_hosts"
export GIT_SSH_COMMAND="ssh -i $HOME/.ssh/coder_project_key -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new"

REPO_DIR="$WORKSPACE_ROOT/$PROJECT_DIR"
if [ ! -d "$REPO_DIR/.git" ]; then
  rm -rf "$REPO_DIR"
  git clone "$REPO_URL" "$REPO_DIR"
fi
git config --global --add safe.directory "$REPO_DIR" >/dev/null 2>&1 || true

cd "$REPO_DIR"
git remote set-url origin "$REPO_URL"
git fetch origin --prune || true
if git show-ref --verify --quiet "refs/heads/$BRANCH"; then
  git checkout "$BRANCH"
else
  git checkout -B "$BRANCH" "origin/$BASE_BRANCH" 2>/dev/null || git checkout -B "$BRANCH"
fi

touch .gitignore
grep -qxF 'CODEX_TASK_*.md' .gitignore || printf '\nCODEX_TASK_*.md\n' >> .gitignore
grep -qxF '.codex/start-task.sh' .gitignore || printf '.codex/start-task.sh\n' >> .gitignore
grep -qxF '.codex/task-*.log' .gitignore || printf '.codex/task-*.log\n' >> .gitignore
grep -qxF '.codex/task-*.status' .gitignore || printf '.codex/task-*.status\n' >> .gitignore
if git ls-files --error-unmatch "$TASK_FILE" >/dev/null 2>&1; then
  git rm --cached "$TASK_FILE" >/dev/null 2>&1 || true
fi

git add -A
git reset -- "$TASK_FILE" >/dev/null 2>&1 || true
if ! git diff --cached --quiet; then
  git commit -m "Complete task $TASK_ID" >/dev/null
fi
git push -u origin "$BRANCH"
fix_repo_permissions
printf 'BRANCH=%%s\n' "$BRANCH"
`, repoB64, keyB64, taskNameB64, shellQuote(workspaceRoot), shellQuote(projectDir), shellQuote(branch), shellQuote(baseBranch), shellQuote(taskFile), shellQuote(gconv.String(task["id"])))
}

func taskCodexLogCommand(logFile string, statusFile string) string {
	return fmt.Sprintf(`
set -eu
LOG_FILE='%s'
STATUS_FILE='%s'
if [ -f "$STATUS_FILE" ]; then
  STATUS="$(cat "$STATUS_FILE")"
else
  STATUS=""
fi
printf 'CODEX_STATUS=%%s\n' "$STATUS"
printf '__CODEX_LOG_BEGIN__\n'
if [ -f "$LOG_FILE" ]; then
  tail -n 500 "$LOG_FILE"
else
  printf 'Codex log has not been created yet: %%s\n' "$LOG_FILE"
fi
printf '\n__CODEX_LOG_END__\n'
`, shellQuote(logFile), shellQuote(statusFile))
}

func taskReviewURL(project g.Map, branch string) string {
	repo, err := parseGitHubRepo(gconv.String(project["gitRepositoryUrl"]))
	if err != nil {
		return strings.TrimSuffix(gconv.String(project["gitRepositoryUrl"]), ".git")
	}
	baseBranch := firstNonEmpty(strings.TrimSpace(g.Cfg().GetString("taskAssignment.baseBranch")), "main")
	return fmt.Sprintf("https://github.com/%s/%s/compare/%s...%s?expand=1", repo.Owner, repo.Repo, url.PathEscape(baseBranch), url.PathEscape(branch))
}

func parseGitHubRepo(raw string) (githubRepoRef, error) {
	raw = strings.TrimSpace(strings.TrimSuffix(raw, ".git"))
	if raw == "" {
		return githubRepoRef{}, gerror.New("git repository URL is required")
	}
	if strings.HasPrefix(raw, "git@github.com:") {
		path := strings.TrimPrefix(raw, "git@github.com:")
		return githubRepoFromPath(path)
	}
	if strings.HasPrefix(raw, "ssh://git@github.com/") {
		path := strings.TrimPrefix(raw, "ssh://git@github.com/")
		return githubRepoFromPath(path)
	}
	parsed, err := url.Parse(raw)
	if err == nil && strings.EqualFold(parsed.Hostname(), "github.com") {
		return githubRepoFromPath(strings.TrimPrefix(parsed.Path, "/"))
	}
	return githubRepoRef{}, gerror.New("only GitHub repository URLs are supported for automatic PR links")
}

func githubRepoFromPath(path string) (githubRepoRef, error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		return githubRepoRef{}, gerror.New("invalid GitHub repository URL")
	}
	return githubRepoRef{Owner: parts[0], Repo: strings.TrimSuffix(parts[1], ".git")}, nil
}

func sanitizeProjectDir(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = nonBranchChar.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-")
	if value == "" {
		return "project"
	}
	return value
}

func shellQuote(value string) string {
	return strings.ReplaceAll(value, "'", "'\"'\"'")
}

func parseAssignmentValue(output string, key string) string {
	prefix := key + "="
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func parseBlockValue(output string, key string) string {
	start := "__" + key + "_BEGIN__"
	end := "__" + key + "_END__"
	startIndex := strings.Index(output, start)
	if startIndex < 0 {
		return strings.TrimSpace(output)
	}
	startIndex += len(start)
	endIndex := strings.Index(output[startIndex:], end)
	if endIndex < 0 {
		return strings.TrimSpace(output[startIndex:])
	}
	return strings.TrimSpace(output[startIndex : startIndex+endIndex])
}
