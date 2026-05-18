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

    function escapeHtml(value) {
        return String(value || "")
            .replace(/&/g, "&amp;")
            .replace(/</g, "&lt;")
            .replace(/>/g, "&gt;")
            .replace(/"/g, "&quot;")
            .replace(/'/g, "&#39;");
    }

    function workspaceRow(item) {
        return '' +
            '<tr data-search="' + [
                item.name,
                item.owner,
                item.template,
                item.status,
                item.description,
                item.namespace
            ].join(' ').toLowerCase() + '">' +
            '<td>' +
            '<div class="workspace-name">' + escapeHtml(item.name) + '</div>' +
            '<div class="workspace-meta">版本 ' + escapeHtml(item.version) + ' · 命名空间 ' + escapeHtml(item.namespace) + '</div>' +
            '<div class="workspace-desc">' + escapeHtml(item.description) + '</div>' +
            '</td>' +
            '<td class="workspace-badges">' +
            '<span class="status-pill status-' + escapeHtml(item.statusClass) + '">' + escapeHtml(item.status) + '</span>' +
            '<div style="margin-top:8px;"><span class="label label-' + escapeHtml(item.startupClass) + '">' + escapeHtml(item.startupStatus) + '</span></div>' +
            '</td>' +
            '<td>' + escapeHtml(item.owner) + '</td>' +
            '<td>' + escapeHtml(item.template) + '</td>' +
            '<td>' + escapeHtml(item.resources) + '</td>' +
            '<td>' + escapeHtml(item.lastUsed) + '</td>' +
            '<td class="text-right">' +
            '<a href="' + escapeHtml(item.url) + '" class="btn btn-primary btn-xs">详情</a> ' +
            '<a href="#" class="btn btn-default btn-xs btn-edit-workspace" ' +
            'data-name="' + escapeHtml(item.name) + '" ' +
            'data-owner="' + escapeHtml(item.owner) + '" ' +
            'data-template="' + escapeHtml(item.template) + '" ' +
            'data-version="' + escapeHtml(item.version) + '" ' +
            'data-resources="' + escapeHtml(item.resources) + '" ' +
            'data-agent="' + escapeHtml(item.accessURL) + '" ' +
            'data-description="' + escapeHtml(item.description) + '" ' +
            'data-branch="' + escapeHtml(item.namespace) + '" ' +
            'data-cpu="' + escapeHtml(item.cpu) + '" ' +
            'data-memory="' + escapeHtml(item.memory) + '">编辑</a> ' +
            '<a href="#" class="btn btn-danger btn-xs btn-remove-workspace" data-name="' + escapeHtml(item.name) + '">删除</a>' +
            '</td>' +
            '</tr>';
    }

    window.initCoderWorkspaces = function () {
        var mode = "add";
        var templateMap = {};

        function applyWorkspaceFilter() {
            var keyword = $.trim($("#workspace-filter").val()).toLowerCase();
            $("#workspace-table-body tr").each(function () {
                var haystack = ($(this).attr("data-search") || "").toLowerCase();
                $(this).toggle(!keyword || haystack.indexOf(keyword) >= 0);
            });
        }

        function renderTemplateOptions(selected) {
            var html = "";

            $.each(templateMap, function (name, item) {
                html += '<option value="' + escapeHtml(name) + '">' + escapeHtml(item.displayName || name) + '</option>';
            });

            $("#workspace-template").html(html);
            if (selected && templateMap[selected]) {
                $("#workspace-template").val(selected);
            } else if ($("#workspace-template option").length) {
                $("#workspace-template").prop("selectedIndex", 0);
            }
        }

        function applyTemplatePreview(name, keepDescription) {
            var template = templateMap[name];
            var description;
            var resources;

            if (!template) {
                return;
            }

            resources = "cpu " + (template.cpu || "2") + " / memory " + (template.memory || "4Gi") + " / disk " + (template.disk || "20Gi");
            description = $("#workspace-description").val();
            if (!keepDescription || !$.trim(description)) {
                $("#workspace-description").val(template.description || "");
            }

            $("#workspace-version").val(template.version || "");
            $("#workspace-resources").val(resources);
            $("#workspace-cpu").val(template.cpu || "2");
            $("#workspace-memory").val(template.memory || "4Gi");
            $("#workspace-agent").val("");

            $("#workspace-version-preview").text(template.version || "-");
            $("#workspace-image-preview").text((template.imageRepo || "lscr.io/linuxserver/webtop") + ":" + (template.version || ""));
            $("#workspace-resources-preview").text(resources);
        }

        function loadTemplates(done) {
            $.get("/coder/api/templates", {_t: Date.now()}).done(function (res) {
                var map = {};

                if (res.code !== 0 || !res.data || !res.data.templates) {
                    showMessage(res.msg || "模板加载失败");
                    return;
                }

                $.each(res.data.templates, function (_, item) {
                    map[item.name] = item;
                });
                templateMap = map;
                if (done) {
                    done();
                }
            }).fail(function () {
                showMessage("模板加载失败");
            });
        }

        function openCreateModal() {
            mode = "add";
            $("#workspace-modal-title").text("新建实例");
            $("#workspace-form")[0].reset();
            $("#workspace-name").prop("readonly", false);
            $("#workspace-owner").val("");
            renderTemplateOptions();
            applyTemplatePreview($("#workspace-template").val(), false);
            $("#workspace-namespace-preview").text("跟随当前部署配置");
            $("#workspace-modal").modal("show");
        }

        function openEditModal(data) {
            mode = "edit";
            $("#workspace-modal-title").text("编辑实例");
            $("#workspace-name").val(data.name).prop("readonly", true);
            $("#workspace-owner").val(data.owner);
            renderTemplateOptions(data.template);
            $("#workspace-description").val(data.description);
            $("#workspace-branch").val(data.branch);
            $("#workspace-agent").val(data.agent);
            $("#workspace-cpu").val(data.cpu || "");
            $("#workspace-memory").val(data.memory || "");
            applyTemplatePreview(data.template, true);
            $("#workspace-version").val(data.version);
            $("#workspace-resources").val(data.resources);
            $("#workspace-version-preview").text(data.version || "-");
            $("#workspace-resources-preview").text(data.resources || "-");
            $("#workspace-namespace-preview").text(data.branch || "跟随当前部署配置");
            $("#workspace-modal").modal("show");
        }

        function bindWorkspaceActions() {
            $(".btn-edit-workspace").off("click").on("click", function (e) {
                e.preventDefault();
                openEditModal($(this).data());
            });

            $(".btn-remove-workspace").off("click").on("click", function (e) {
                e.preventDefault();
                var name = $(this).data("name");
                if (!window.confirm("确认删除实例 " + name + " 吗？")) {
                    return;
                }
                $.post("/coder/api/workspace/remove", {name: name}).done(function (res) {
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

        function submitForm() {
            var url = mode === "add" ? "/coder/api/workspace/add" : "/coder/api/workspace/edit";
            var payload = {
                name: $("#workspace-name").val(),
                template: $("#workspace-template").val(),
                description: $("#workspace-description").val(),
                version: $("#workspace-version").val(),
                resources: $("#workspace-resources").val(),
                branch: $("#workspace-branch").val(),
                agent: $("#workspace-agent").val(),
                cpu: $("#workspace-cpu").val(),
                memory: $("#workspace-memory").val()
            };

            if ($("#workspace-owner").val()) {
                payload.owner = $("#workspace-owner").val();
            }

            $.post(url, payload).done(function (res) {
                if (res.code === 0) {
                    $("#workspace-modal").modal("hide");
                    reloadListPage();
                    return;
                }
                showMessage(res.msg || "请求失败");
            }).fail(function (xhr) {
                showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "请求失败");
            });
        }

        $("#btn-new-workspace").off("click").on("click", function (e) {
            e.preventDefault();
            loadTemplates(openCreateModal);
        });

        $("#workspace-template").off("change").on("change", function () {
            applyTemplatePreview($(this).val(), false);
        });

        $("#workspace-filter").off("keyup").on("keyup", applyWorkspaceFilter);

        $("#workspace-form").off("submit").on("submit", function (e) {
            e.preventDefault();
            submitForm();
        });

        loadTemplates(bindWorkspaceActions);
    };
})(jQuery);
