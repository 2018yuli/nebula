(function ($) {
    var pageOptions = {};
    var draggedRow = null;
    var dropRow = null;
    var dropPosition = "";

    function showMessage(msg) {
        if (window.layer && layer.msg) {
            layer.msg(msg);
            return;
        }
        alert(msg);
    }

    function escapeHtml(value) {
        return String(value || "")
            .replace(/&/g, "&amp;")
            .replace(/</g, "&lt;")
            .replace(/>/g, "&gt;")
            .replace(/"/g, "&quot;")
            .replace(/'/g, "&#39;");
    }

    function reloadListPage() {
        window.location.reload();
    }

    function taskUrl(projectId) {
        var scope = pageOptions.scope || "";
        var url = "/coder/tasks?projectId=" + encodeURIComponent(projectId);
        if (scope) {
            url += "&scope=" + encodeURIComponent(scope);
        }
        return url;
    }

    function bindProjectSwitcher() {
        $("#project-switcher").off("change").on("change", function () {
            var projectId = $.trim($(this).val());
            if (projectId) {
                window.location.href = taskUrl(projectId);
            }
        });
    }

    function fieldValue(selector) {
        return $.trim($(selector).val());
    }

    function rowId($row) {
        return String($row.attr("data-id") || "");
    }

    function rowParentId($row) {
        return String($row.attr("data-parent-id") || "0");
    }

    function rowDepth($row) {
        return Number($row.attr("data-depth") || 0);
    }

    function rowTitle($row) {
        return $.trim($row.find(".task-name").first().text());
    }

    function subtreeRows($row) {
        var depth = rowDepth($row);
        var rows = [$row[0]];
        $row.nextAll(".task-tree-row").each(function () {
            var $next = $(this);
            if (rowDepth($next) <= depth) {
                return false;
            }
            rows.push(this);
        });
        return $(rows);
    }

    function isInsideDraggedSubtree($target) {
        if (!draggedRow || !$target.length) {
            return false;
        }
        return subtreeRows($(draggedRow)).filter(function () {
            return this === $target[0];
        }).length > 0;
    }

    function resetTaskForm() {
        $("#task-form")[0].reset();
        $("#task-id").val("");
        $("#task-project-id").val(pageOptions.projectId || $("#task-project-id").val());
        $("#task-parent-id").val("0");
        $("#task-parent-display").val("");
        $("#task-parent-display-wrap").hide();
        $("#task-status").val("To Assign");
        $("#task-priority").val("Normal");
        $("#task-is-milestone").val("0");
        $("#task-plan-days").val("0");
        $("#task-actual-days").val("0");
    }

    function openCreateModal(parentData) {
        $("#task-modal-title").text(parentData && parentData.parentId ? "新建子任务" : "新建任务");
        resetTaskForm();
        if (parentData && parentData.parentId) {
            $("#task-parent-id").val(parentData.parentId);
            $("#task-parent-display").val(parentData.parentName || "");
            $("#task-parent-display-wrap").show();
        }
        $("#task-modal").modal("show");
    }

    function openEditModal(data) {
        $("#task-modal-title").text("编辑任务");
        resetTaskForm();
        $("#task-id").val(data.id || "");
        $("#task-project-id").val(data.projectId || pageOptions.projectId || "");
        $("#task-name").val(data.taskName || "");
        $("#task-remark").val(data.taskRemark || "");
        $("#task-start-date").val(data.taskStartDate || "");
        $("#task-end-date").val(data.taskEndDate || "");
        $("#task-plan-days").val(data.planDays || 0);
        $("#task-actual-days").val(data.actualDays || 0);
        $("#task-owner-name").val(data.ownerName || "");
        $("#task-confirmers").val(data.confirmers || "");
        $("#task-status").val(data.status || "To Assign");
        $("#task-priority").val(data.priority || "Normal");
        $("#task-is-milestone").val(String(data.isMilestone || 0));
        $("#task-parent-id").val(data.parentId || 0);
        if (Number(data.parentId || 0) > 0) {
            var $parent = $('.task-tree-row[data-id="' + data.parentId + '"]');
            $("#task-parent-display").val(rowTitle($parent));
            $("#task-parent-display-wrap").show();
        }
        $("#task-modal").modal("show");
    }

    function openCodexLog(id, name) {
        $("#codex-log-title").text("Codex Log - " + (name || ("Task " + id)));
        $("#codex-log-status").val("Loading");
        $("#codex-log-content").text("Loading Codex log...");
        $("#codex-log-modal").modal("show");
        $.get("/coder/api/task/codex-log", {id: id}).done(function (res) {
            if (res.code === 0) {
                var data = res.data || {};
                $("#codex-log-status").val(data.codexStatus || "");
                $("#codex-log-content").text(data.log || "No Codex log output yet.");
                return;
            }
            $("#codex-log-status").val("Error");
            $("#codex-log-content").text(res.msg || "读取 Codex 日志失败");
        }).fail(function (xhr) {
            $("#codex-log-status").val("Error");
            $("#codex-log-content").text((xhr.responseJSON && xhr.responseJSON.msg) || "读取 Codex 日志失败");
        });
    }

    function validateTask(payload) {
        if (!payload.projectId) {
            showMessage("请先从项目进入任务管理");
            return false;
        }
        if (!payload.taskName) {
            showMessage("任务名称不能为空");
            return false;
        }
        if (payload.taskStartDate && payload.taskEndDate && payload.taskStartDate > payload.taskEndDate) {
            showMessage("计划开始时间不能晚于结束时间");
            return false;
        }
        if (Number(payload.planDays) < 0 || Number(payload.actualDays) < 0) {
            showMessage("任务天数不能小于 0");
            return false;
        }
        return true;
    }

    function formPayload() {
        return {
            id: fieldValue("#task-id"),
            projectId: fieldValue("#task-project-id"),
            taskName: fieldValue("#task-name"),
            taskRemark: fieldValue("#task-remark"),
            taskStartDate: fieldValue("#task-start-date"),
            taskEndDate: fieldValue("#task-end-date"),
            planDays: fieldValue("#task-plan-days") || "0",
            actualDays: fieldValue("#task-actual-days") || "0",
            ownerName: fieldValue("#task-owner-name"),
            confirmers: fieldValue("#task-confirmers"),
            status: fieldValue("#task-status") || "To Assign",
            priority: fieldValue("#task-priority") || "Normal",
            isMilestone: fieldValue("#task-is-milestone") || "0",
            parentId: fieldValue("#task-parent-id") || "0"
        };
    }

    function submitTask() {
        var payload = formPayload();
        var url = payload.id ? "/coder/api/task/edit" : "/coder/api/task/add";

        if (!validateTask(payload)) {
            return;
        }

        $.post(url, payload).done(function (res) {
            if (res.code === 0) {
                $("#task-modal").modal("hide");
                reloadListPage();
                return;
            }
            showMessage(res.msg || "保存失败");
        }).fail(function (xhr) {
            showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "保存失败");
        });
    }

    function clearDropState() {
        $(".task-tree-row").removeClass("drop-before drop-after drop-inside");
        dropRow = null;
        dropPosition = "";
    }

    function updateDropState($row, event) {
        if (!draggedRow || !$row.length || $row[0] === draggedRow || isInsideDraggedSubtree($row)) {
            clearDropState();
            return;
        }
        var rect = $row[0].getBoundingClientRect();
        var y = event.originalEvent.clientY - rect.top;
        var x = event.originalEvent.clientX - rect.left;
        var depth = rowDepth($row);
        var nextPosition = "inside";

        if (y < rect.height * 0.28) {
            nextPosition = "before";
        } else if (y > rect.height * 0.72) {
            nextPosition = "after";
        } else if (x < 72 + depth * 28) {
            nextPosition = "after";
        }

        $(".task-tree-row").removeClass("drop-before drop-after drop-inside");
        $row.addClass("drop-" + nextPosition);
        dropRow = $row[0];
        dropPosition = nextPosition;
    }

    function setRowDepth($row, depth) {
        $row.attr("data-depth", depth);
        $row.css("--depth", depth);
    }

    function moveDraggedRows() {
        if (!draggedRow || !dropRow || !dropPosition) {
            return false;
        }

        var $dragged = $(draggedRow);
        var $target = $(dropRow);
        var $moving = subtreeRows($dragged);
        var oldDepth = rowDepth($dragged);
        var newParentId = rowParentId($target);
        var newDepth = rowDepth($target);
        var $insertBefore = $target;

        if (dropPosition === "inside") {
            newParentId = rowId($target);
            newDepth = rowDepth($target) + 1;
            $insertBefore = $target.next();
        } else if (dropPosition === "after") {
            var $targetSubtree = subtreeRows($target);
            $insertBefore = $targetSubtree.last().next();
        }

        if ($insertBefore.length) {
            $moving.insertBefore($insertBefore);
        } else {
            $("#task-tree-list").append($moving);
        }

        $dragged.attr("data-parent-id", newParentId);
        var depthDelta = newDepth - oldDepth;
        $moving.each(function () {
            var $row = $(this);
            setRowDepth($row, rowDepth($row) + depthDelta);
        });
        autoNumberRows();
        return true;
    }

    function serializeOrder() {
        var siblingIndex = {};
        var updates = [];
        $(".task-tree-row").each(function () {
            var $row = $(this);
            var parentId = rowParentId($row);
            siblingIndex[parentId] = (siblingIndex[parentId] || 0) + 1;
            updates.push({
                id: Number(rowId($row)),
                parentId: Number(parentId),
                tableIndex: siblingIndex[parentId] * 1000
            });
        });
        return updates;
    }

    function submitReorder() {
        $.post("/coder/api/task/reorder", {
            updates: JSON.stringify(serializeOrder())
        }).done(function (res) {
            if (res.code === 0) {
                reloadListPage();
                return;
            }
            showMessage(res.msg || "移动任务失败");
            reloadListPage();
        }).fail(function (xhr) {
            showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "移动任务失败");
            reloadListPage();
        });
    }

    function autoNumberRows() {
        var children = {};
        $(".task-tree-row").each(function () {
            var $row = $(this);
            var parentId = rowParentId($row);
            if (!children[parentId]) {
                children[parentId] = [];
            }
            children[parentId].push($row);
        });

        function numberChildren(parentId, prefix) {
            var rows = children[parentId] || [];
            $.each(rows, function (index, row) {
                var $row = $(row);
                var num = (prefix ? prefix + "-" : "") + (index + 1);
                $row.find(".task-number").first().text(num);
                $row.attr("data-search", ($row.attr("data-search") || "").replace(/^\S+\s*/, "")).attr("data-search", num + " " + ($row.attr("data-search") || ""));
                numberChildren(rowId($row), num);
            });
        }

        numberChildren("0", "");
    }

    function buildKanban() {
        var counts = {};
        $(".kanban-list").empty();
        $(".task-tree-row").each(function () {
            var $row = $(this);
            var status = $row.attr("data-status") || "To Assign";
            var $column = $('.kanban-column[data-status="' + status + '"] .kanban-list');
            if (!$column.length) {
                $column = $('.kanban-column[data-status="To Assign"] .kanban-list');
                status = "To Assign";
            }
            counts[status] = (counts[status] || 0) + 1;
            $('<div class="kanban-card"></div>')
                .attr("data-source-id", rowId($row))
                .append('<div class="kanban-card-title"><span class="task-number">' + $row.find(".task-number").first().text() + '</span> ' + rowTitle($row) + '</div>')
                .append('<div class="kanban-card-meta">' + $row.find(".task-inline-meta").first().text() + '</div>')
                .appendTo($column);
        });
        $(".kanban-column").each(function () {
            var status = $(this).attr("data-status");
            $(this).find(".kanban-count").text(counts[status] || 0);
        });
    }

    function applyTaskFilter() {
        var keyword = $.trim($("#task-filter").val()).toLowerCase();
        var visibleCount = 0;

        $("#task-tree-list .task-tree-row").each(function () {
            var haystack = ($(this).attr("data-search") || "").toLowerCase();
            var visible = !keyword || haystack.indexOf(keyword) >= 0;
            $(this).toggle(visible);
            if (visible) {
                visibleCount++;
            }
        });
        buildKanban();
        if (keyword) {
            $(".kanban-card").each(function () {
                var id = $(this).attr("data-source-id");
                $(this).toggle($('.task-tree-row[data-id="' + id + '"]').is(":visible"));
            });
            $(".kanban-column").each(function () {
                $(this).find(".kanban-count").text($(this).find(".kanban-card:visible").length);
            });
        }
        $("#task-empty").toggle(visibleCount === 0 && $("#task-tree-list .task-tree-row").length > 0);
    }

    function bindDragAndDrop() {
        $(".task-tree-row").off("dragstart dragend dragover dragleave drop");
        $(".task-tree-row").on("dragstart", function (event) {
            draggedRow = this;
            $(this).addClass("is-dragging");
            event.originalEvent.dataTransfer.effectAllowed = "move";
            event.originalEvent.dataTransfer.setData("text/plain", rowId($(this)));
        });
        $(".task-tree-row").on("dragend", function () {
            $(this).removeClass("is-dragging");
            draggedRow = null;
            clearDropState();
        });
        $(".task-tree-row").on("dragover", function (event) {
            event.preventDefault();
            updateDropState($(this), event);
        });
        $(".task-tree-row").on("dragleave", function () {
            if (dropRow === this) {
                clearDropState();
            }
        });
        $(".task-tree-row").on("drop", function (event) {
            event.preventDefault();
            updateDropState($(this), event);
            if (moveDraggedRows()) {
                submitReorder();
            }
            clearDropState();
        });
    }

    function bindTaskActions() {
        $("#btn-new-task").off("click").on("click", function (e) {
            e.preventDefault();
            openCreateModal();
        });

        $(".btn-add-child-task").off("click").on("click", function (e) {
            e.preventDefault();
            var $row = $(this).closest(".task-tree-row");
            openCreateModal({
                parentId: rowId($row),
                parentName: $row.find(".task-number").first().text() + " " + rowTitle($row)
            });
        });

        $(".btn-edit-task").off("click").on("click", function (e) {
            e.preventDefault();
            openEditModal($(this).data());
        });

        $(".btn-toggle-milestone").off("click").on("click", function (e) {
            e.preventDefault();
            var $edit = $(this).siblings(".btn-edit-task");
            var data = $edit.data();
            data.isMilestone = Number(data.isMilestone || 0) === 1 ? 0 : 1;
            $.post("/coder/api/task/edit", data).done(function (res) {
                if (res.code === 0) {
                    reloadListPage();
                    return;
                }
                showMessage(res.msg || "更新失败");
            }).fail(function () {
                showMessage("更新失败");
            });
        });

        $(".btn-assign-task").off("click").on("click", function (e) {
            e.preventDefault();
            var id = $(this).data("id");
            var name = $(this).data("name");
            openAssignModal(id, name);
        });

        $(".btn-complete-task").off("click").on("click", function (e) {
            e.preventDefault();
            var id = $(this).data("id");
            var name = $(this).data("name");
            if (!window.confirm("确认任务 " + name + " 已完成，并提交 PR 吗？")) {
                return;
            }
            showMessage("正在提交 PR，请稍候");
            $.post("/coder/api/task/complete", {id: id}).done(function (res) {
                if (res.code === 0) {
                    showMessage("PR 已提交");
                    reloadListPage();
                    return;
                }
                showMessage(res.msg || "完成任务失败");
            }).fail(function (xhr) {
                showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "完成任务失败");
            });
        });

        $(".btn-codex-log").off("click").on("click", function (e) {
            e.preventDefault();
            openCodexLog($(this).data("id"), $(this).data("name"));
        });

        $(".btn-close-task").off("click").on("click", function (e) {
            e.preventDefault();
            var id = $(this).data("id");
            var name = $(this).data("name");
            if (!window.confirm("确认关闭任务 " + name + " 并删除工作区吗？")) {
                return;
            }
            showMessage("正在删除工作区，请稍候");
            $.post("/coder/api/task/close", {id: id}).done(function (res) {
                if (res.code === 0) {
                    showMessage("任务已关闭");
                    reloadListPage();
                    return;
                }
                showMessage(res.msg || "关闭任务失败");
            }).fail(function (xhr) {
                showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "关闭任务失败");
            });
        });

        $(".btn-remove-task").off("click").on("click", function (e) {
            e.preventDefault();
            var id = $(this).data("id");
            var name = $(this).data("name");
            if (!window.confirm("确认删除任务 " + name + " 吗？")) {
                return;
            }
            $.post("/coder/api/task/remove", {id: id}).done(function (res) {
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

    function openAssignModal(id, name) {
        $("#assign-task-id").val(id || "");
        $("#assign-task-name").val(name || "");
        $("#assign-template").html('<option value="">Loading...</option>').prop("disabled", true);
        $("#assign-submit").prop("disabled", true);
        $("#assign-template-empty").hide();
        $("#task-assign-modal").modal("show");

        $.get("/coder/api/templates").done(function (res) {
            var templates = ((res.data && res.data.templates) || []).filter(function (item) {
                return String(item.imageRepo || "").toLowerCase().indexOf("nebula-code-server") >= 0;
            });
            if (!templates.length) {
                $("#assign-template").html("").prop("disabled", true);
                $("#assign-submit").prop("disabled", true);
                $("#assign-template-empty").show();
                return;
            }
            var html = templates.map(function (item) {
                var label = (item.displayName || item.name) + " · " + (item.version || "latest");
                return '<option value="' + escapeHtml(item.name) + '">' + escapeHtml(label) + '</option>';
            }).join("");
            $("#assign-template").html(html).prop("disabled", false);
            $("#assign-submit").prop("disabled", false);
        }).fail(function () {
            $("#assign-template").html("").prop("disabled", true);
            $("#assign-submit").prop("disabled", true);
            $("#assign-template-empty").text("Failed to load templates.").show();
        });
    }

    function submitAssign() {
        var payload = {
            id: fieldValue("#assign-task-id"),
            template: fieldValue("#assign-template")
        };
        if (!payload.id || !payload.template) {
            showMessage("请选择 nebula-code-server 模板");
            return;
        }
        $("#assign-submit").prop("disabled", true);
        showMessage("正在创建工作区并指派任务，请稍候");
        $.post("/coder/api/task/assign", payload).done(function (res) {
            if (res.code === 0) {
                var workspace = res.data && res.data.workspace ? ("\nWorkspace: " + res.data.workspace) : "";
                showMessage("任务已指派到分支 " + (res.data && res.data.branch ? res.data.branch : "") + workspace);
                $("#task-assign-modal").modal("hide");
                reloadListPage();
                return;
            }
            $("#assign-submit").prop("disabled", false);
            showMessage(res.msg || "指派失败");
        }).fail(function (xhr) {
            $("#assign-submit").prop("disabled", false);
            showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "指派失败");
        });
    }

    function bindViewSwitch() {
        $('.view-switch [data-view]').off("click").on("click", function () {
            var view = $(this).attr("data-view");
            $('.view-switch [data-view]').removeClass("btn-primary").addClass("btn-default");
            $(this).removeClass("btn-default").addClass("btn-primary");
            $("body").toggleClass("view-kanban", view === "kanban");
            buildKanban();
        });
    }

    window.initCoderTasks = function (options) {
        pageOptions = options || {};
        bindProjectSwitcher();
        if (!pageOptions.projectId || pageOptions.projectId === "0") {
            return;
        }

        autoNumberRows();
        buildKanban();
        bindDragAndDrop();
        bindTaskActions();
        bindViewSwitch();

        $("#task-filter").off("keyup").on("keyup", applyTaskFilter);
        $("#task-form").off("submit").on("submit", function (e) {
            e.preventDefault();
            submitTask();
        });
        $("#task-assign-form").off("submit").on("submit", function (e) {
            e.preventDefault();
            submitAssign();
        });

        applyTaskFilter();
    };
})(jQuery);
