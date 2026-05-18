package coder

import (
	"github.com/gogf/gf/net/ghttp"
	"nebula/app/model"
	coderModel "nebula/app/model/module/coder"
	coderService "nebula/app/service/module/coder"
	"nebula/app/utils/response"
)

// WorkspaceListApi returns workspace list data as JSON.
func WorkspaceListApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.WorkspaceListData(r.Session)).WriteJsonExit()
}

// WorkspaceDetailApi returns a single workspace payload as JSON.
func WorkspaceDetailApi(r *ghttp.Request) {
	response.SucessResp(r).SetData(coderService.WorkspaceDetailData(r.GetQueryString("name"), r.Session)).WriteJsonExit()
}

// WorkspaceAddApi creates a workspace.
func WorkspaceAddApi(r *ghttp.Request) {
	var req *coderModel.WorkspaceAddReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	id, err := coderService.AddWorkspace(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Add).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Add).SetData(id).WriteJsonExit()
}

// WorkspaceEditApi updates a workspace.
func WorkspaceEditApi(r *ghttp.Request) {
	var req *coderModel.WorkspaceEditReq
	if err := r.Parse(&req); err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	affected, err := coderService.EditWorkspace(req, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Edit).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Edit).SetData(affected).WriteJsonExit()
}

// WorkspaceDeleteApi deletes a workspace.
func WorkspaceDeleteApi(r *ghttp.Request) {
	name := r.GetString("name")
	affected, err := coderService.DeleteWorkspace(name, r.Session)
	if err != nil {
		response.ErrorResp(r).SetBtype(model.Buniss_Del).SetMsg(err.Error()).WriteJsonExit()
		return
	}
	response.SucessResp(r).SetBtype(model.Buniss_Del).SetData(affected).WriteJsonExit()
}
