(function ($) {
    function showMessage(msg) {
        if (window.layer && layer.msg) {
            layer.msg(msg);
            return;
        }
        alert(msg);
    }

    function reloadListPage() {
        window.location.reload();
    }

    function fieldValue(selector) {
        return $.trim($(selector).val());
    }

    function openCreateModal() {
        $("#project-modal-title").text("新建项目");
        $("#project-form")[0].reset();
        $("#project-id").val("");
        $("#project-status").val("Active");
        $("#project-is-common").val("0");
        $("#project-task-count").val("0");
        $("#project-task-complete-count").val("0");
        $("#project-task-overdue-count").val("0");
        $("#project-modal").modal("show");
    }

    function openEditModal(data) {
        $("#project-modal-title").text("编辑项目");
        $("#project-id").val(data.id || "");
        $("#project-no").val(data.projectNo || "");
        $("#project-name").val(data.projectName || "");
        $("#project-remark").val(data.projectRemark || "");
        $("#project-avatar").val(data.projectAvatar || "");
        $("#project-git-repository-url").val(data.gitRepositoryUrl || "");
        $("#project-start-date").val(data.projectStartDate || "");
        $("#project-end-date").val(data.projectEndDate || "");
        $("#project-status").val(data.status || "Active");
        $("#project-is-common").val(String(data.isCommon || 0));
        $("#project-task-count").val(data.taskCount || 0);
        $("#project-task-complete-count").val(data.taskCompleteCount || 0);
        $("#project-task-overdue-count").val(data.taskOverdueCount || 0);
        $("#project-modal").modal("show");
    }

    function validateProject(payload) {
        var codePattern = /^[a-zA-Z0-9-]+$/;

        if (!payload.projectNo) {
            showMessage("项目编号不能为空");
            return false;
        }
        if (!codePattern.test(payload.projectNo)) {
            showMessage("项目编号只允许数字、字母和中划线");
            return false;
        }
        if (!payload.projectName) {
            showMessage("项目名称不能为空");
            return false;
        }
        if (!payload.gitRepositoryUrl) {
            showMessage("Git 仓库 URL 不能为空");
            return false;
        }
        if (payload.projectStartDate && payload.projectEndDate && payload.projectStartDate > payload.projectEndDate) {
            showMessage("计划开始时间不能晚于结束时间");
            return false;
        }
        if (Number(payload.taskCompleteCount) > Number(payload.taskCount)) {
            showMessage("已完成任务不能大于任务总数");
            return false;
        }
        return true;
    }

    function formPayload() {
        return {
            id: fieldValue("#project-id"),
            projectNo: fieldValue("#project-no"),
            projectName: fieldValue("#project-name"),
            projectRemark: fieldValue("#project-remark"),
            projectAvatar: fieldValue("#project-avatar"),
            gitRepositoryUrl: fieldValue("#project-git-repository-url"),
            projectStartDate: fieldValue("#project-start-date"),
            projectEndDate: fieldValue("#project-end-date"),
            status: fieldValue("#project-status") || "Active",
            isCommon: fieldValue("#project-is-common") || "0",
            taskCount: fieldValue("#project-task-count") || "0",
            taskCompleteCount: fieldValue("#project-task-complete-count") || "0",
            taskOverdueCount: fieldValue("#project-task-overdue-count") || "0"
        };
    }

    function submitProject() {
        var payload = formPayload();
        var url = payload.id ? "/coder/api/project/edit" : "/coder/api/project/add";

        if (!validateProject(payload)) {
            return;
        }

        $.post(url, payload).done(function (res) {
            if (res.code === 0) {
                $("#project-modal").modal("hide");
                reloadListPage();
                return;
            }
            showMessage(res.msg || "保存失败");
        }).fail(function (xhr) {
            showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "保存失败");
        });
    }

    function applyProjectFilter() {
        var keyword = $.trim($("#project-filter").val()).toLowerCase();
        var visibleCount = 0;

        $("#project-list-body .project-card").each(function () {
            var haystack = ($(this).attr("data-search") || "").toLowerCase();
            var visible = !keyword || haystack.indexOf(keyword) >= 0;
            $(this).toggle(visible);
            if (visible) {
                visibleCount++;
            }
        });
        $("#project-empty").toggle(visibleCount === 0);
    }

    function bindProjectActions() {
        $(".btn-edit-project").off("click").on("click", function (e) {
            e.preventDefault();
            openEditModal($(this).data());
        });

        $(".btn-remove-project").off("click").on("click", function (e) {
            e.preventDefault();
            var id = $(this).data("id");
            var name = $(this).data("name");
            if (!window.confirm("确认删除项目 " + name + " 吗？")) {
                return;
            }
            $.post("/coder/api/project/remove", {id: id}).done(function (res) {
                if (res.code === 0) {
                    reloadListPage();
                    return;
                }
                showMessage(res.msg || "删除失败");
            }).fail(function (xhr) {
                showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "删除失败");
            });
        });
    }

    window.initCoderProjects = function () {
        $("#btn-new-project").off("click").on("click", function (e) {
            e.preventDefault();
            openCreateModal();
        });

        $("#project-filter").off("keyup").on("keyup", applyProjectFilter);

        $("#project-form").off("submit").on("submit", function (e) {
            e.preventDefault();
            submitProject();
        });

        bindProjectActions();
        applyProjectFilter();
    };
})(jQuery);
