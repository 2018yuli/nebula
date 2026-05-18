package coder

import (
	"encoding/json"

	"github.com/gogf/gf/net/ghttp"
	"nebula/app/model"
	coderModel "nebula/app/model/module/coder"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// TaskListApi returns task management data as JSON.
func TaskListApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.TaskListData(r.Session, r.GetQueryString("scope"), r.GetInt64("projectId"))).WriteJsonExit()
}

// TaskAddApi creates a task.
func TaskAddApi(r *ghttp.Request) {
	var req *coderModel.TaskAddReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	id, err := coderService.AddTask(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Add).SetData(id).WriteJsonExit()
}

// TaskEditApi updates a task.
func TaskEditApi(r *ghttp.Request) {
	var req *coderModel.TaskEditReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	affected, err := coderService.EditTask(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(affected).WriteJsonExit()
}

// TaskDeleteApi soft-deletes a task.
func TaskDeleteApi(r *ghttp.Request) {
	affected, err := coderService.DeleteTask(r.GetInt64("id"), r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Del).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Del).SetData(affected).WriteJsonExit()
}

// TaskReorderApi updates parent and sibling order for project task tree rows.
func TaskReorderApi(r *ghttp.Request) {
	var updates []coderModel.TaskReorderReq
	if err := json.Unmarshal([]byte(r.GetString("updates")), &updates); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg("invalid task order").WriteJsonExit()
		return
	}
	affected, err := coderService.ReorderTasks(updates, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(affected).WriteJsonExit()
}

// TaskAssignApi delegates a task to code-server and Codex.
func TaskAssignApi(r *ghttp.Request) {
	var req *coderModel.TaskAssignReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	result, err := coderService.AssignTask(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(result).WriteJsonExit()
}

// TaskCompleteApi marks a delegated task complete and submits its branch for PR review.
func TaskCompleteApi(r *ghttp.Request) {
	var req *coderModel.TaskCompleteReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	result, err := coderService.CompleteTask(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(result).WriteJsonExit()
}

// TaskCloseApi closes a delegated task and deletes its workspace.
func TaskCloseApi(r *ghttp.Request) {
	var req *coderModel.TaskCloseReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	result, err := coderService.CloseTask(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(result).WriteJsonExit()
}

// TaskCodexLogApi returns the latest workspace-side Codex execution log.
func TaskCodexLogApi(r *ghttp.Request) {
	var req *coderModel.TaskCodexLogReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	result, err := coderService.TaskCodexLog(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(result).WriteJsonExit()
}
