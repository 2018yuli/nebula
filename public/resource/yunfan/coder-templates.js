(function ($) {
    function runtimeRepoOptions(repo) {
        return [
            "lscr.io/linuxserver/" + repo,
            "ghcr.io/linuxserver/" + repo
        ];
    }

    var runtimeTypeOrder = [
        "webtop",
        "code-server",
        "nebula-code-server",
        "papermerge",
        "joplin",
        "changedetection.io",
        "calibre-web",
        "mstream",
        "ubooquity",
        "nextcloud",
        "libreoffice",
        "bookstack",
        "piper",
        "faster-whisper",
        "weixin",
        "grav",
        "pairdrop"
    ];

    var runtimeOptions = {
        webtop: {
            label: "Webtop",
            imageRepos: runtimeRepoOptions("webtop"),
            versions: [
                "ubuntu-kde-34303aca-ls95",
                "debian-i3-af1a7a4b-ls95",
                "arch-i3-2025-04-25-ls95",
                "debian-kde-9012ccf5-ls95",
                "debian-openbox-2721e2f2-ls95",
                "debian-icewm-beff420a-ls95",
                "debian-xfce-68407472-ls95",
                "arch-mate-2023-10-06-ls95",
                "arch-kde-2023-08-18-ls95"
            ]
        },
        "code-server": {
            label: "code-server",
            imageRepos: runtimeRepoOptions("code-server"),
            versions: ["4.115.0-ls332"]
        },
        "nebula-code-server": {
            label: "nebula-code-server",
            imageRepos: [
                "nebula-code-server",
                "nebula-code-server:4.115.0-ls332",
                "lscr.io/linuxserver/code-server",
                "ghcr.io/linuxserver/code-server"
            ],
            versions: ["4.115.0-ls332"]
        },
        papermerge: {
            label: "papermerge",
            imageRepos: runtimeRepoOptions("papermerge"),
            versions: ["v2.0.1-ls60"]
        },
        joplin: {
            label: "joplin",
            imageRepos: runtimeRepoOptions("joplin"),
            versions: ["v3.5.13-ls43", "v3.5.13-ls42"]
        },
        "changedetection.io": {
            label: "changedetection.io",
            imageRepos: runtimeRepoOptions("changedetection.io"),
            versions: ["0.54.9-ls283"]
        },
        "calibre-web": {
            label: "calibre-web",
            imageRepos: runtimeRepoOptions("calibre-web"),
            versions: ["0.6.26-ls378", "nightly-08877896-ls343"]
        },
        mstream: {
            label: "mstream",
            imageRepos: runtimeRepoOptions("mstream"),
            versions: ["v6.2.0-ls227"]
        },
        ubooquity: {
            label: "ubooquity",
            imageRepos: runtimeRepoOptions("ubooquity"),
            versions: ["3.1.0-ls84"]
        },
        nextcloud: {
            label: "nextcloud",
            imageRepos: runtimeRepoOptions("nextcloud"),
            versions: ["33.0.2-ls425", "previous-32.0.8-ls90"]
        },
        libreoffice: {
            label: "libreoffice",
            imageRepos: runtimeRepoOptions("libreoffice"),
            versions: ["25.8.1.1-r5-ls188"]
        },
        bookstack: {
            label: "bookstack",
            imageRepos: runtimeRepoOptions("bookstack"),
            versions: ["v26.03.3-ls256"]
        },
        piper: {
            label: "piper",
            imageRepos: runtimeRepoOptions("piper"),
            versions: ["2.2.2-ls105"]
        },
        "faster-whisper": {
            label: "faster-whisper",
            imageRepos: runtimeRepoOptions("faster-whisper"),
            versions: ["gpu-v3.1.0-ls36"]
        },
        weixin: {
            label: "weixin",
            imageRepos: runtimeRepoOptions("weixin"),
            versions: ["962ea5cb-ls21"]
        },
        grav: {
            label: "grav",
            imageRepos: runtimeRepoOptions("grav"),
            versions: ["1.7.49.5-ls243"]
        },
        pairdrop: {
            label: "pairdrop",
            imageRepos: runtimeRepoOptions("pairdrop"),
            versions: ["v1.11.2-ls135"]
        }
    };
    runtimeOptions.vscode = runtimeOptions["code-server"];

    function normalizeRuntimeType(value) {
        value = String(value || "").toLowerCase().trim();
        if (value === "vscode" || value === "coder-server") {
            return "code-server";
        }
        if (!runtimeOptions[value]) {
            return "webtop";
        }
        return value;
    }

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

    function buildSearchText(item) {
        return [
            item.name,
            item.displayName,
            item.appType,
            item.description,
            item.owner,
            item.status,
            item.imageRepo,
            item.version,
            item.initScript,
            item.cpu,
            item.memory,
            item.disk
        ].join(" ").toLowerCase();
    }

    function normalizeStatusClass(status) {
        return status === "Draft" ? "warning" : "success";
    }

    function templateCard(item) {
        return '' +
            '<div class="template-item" data-search="' + escapeHtml(buildSearchText(item)) + '">' +
                '<div class="template-top">' +
                    '<div>' +
                        '<h3 class="template-heading">' + escapeHtml(item.displayName) + '</h3>' +
                        '<div class="template-key">模板标识 ' + escapeHtml(item.name) + '</div>' +
                    '</div>' +
                    '<span class="status-pill status-' + escapeHtml(item.statusClass || normalizeStatusClass(item.status)) + '">' + escapeHtml(item.status || "Active") + '</span>' +
                '</div>' +
                '<div class="template-description">' + escapeHtml(item.description || "未填写默认软件或启动后配置。") + '</div>' +
                '<div class="script-preview">' + escapeHtml(item.initScript || "#!/bin/sh\nset -e") + '</div>' +
                '<div class="template-meta-grid">' +
                    '<div>' +
                        '<div class="meta-label">镜像仓库</div>' +
                        '<div class="meta-value">' + escapeHtml(item.imageRepo) + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">运行时</div>' +
                        '<div class="meta-value">' + escapeHtml(item.appType || "webtop") + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">版本</div>' +
                        '<div class="meta-value">' + escapeHtml(item.version || "latest") + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">工作区数量</div>' +
                        '<div class="meta-value">' + escapeHtml(item.workspaces || 0) + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">CPU</div>' +
                        '<div class="meta-value">' + escapeHtml(item.cpu || "2") + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">内存</div>' +
                        '<div class="meta-value">' + escapeHtml(item.memory || "4Gi") + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">磁盘</div>' +
                        '<div class="meta-value">' + escapeHtml(item.disk || "20Gi") + '</div>' +
                    '</div>' +
                    '<div>' +
                        '<div class="meta-label">维护者</div>' +
                        '<div class="meta-value">' + escapeHtml(item.owner) + '</div>' +
                    '</div>' +
                '</div>' +
                '<div class="template-actions">' +
                    '<a href="#" class="btn btn-default btn-sm btn-edit-template" ' +
                        'data-name="' + escapeHtml(item.name) + '" ' +
                        'data-display-name="' + escapeHtml(item.displayName) + '" ' +
                        'data-app-type="' + escapeHtml(item.appType || "webtop") + '" ' +
                        'data-description="' + escapeHtml(item.description) + '" ' +
                        'data-image-repo="' + escapeHtml(item.imageRepo) + '" ' +
                        'data-init-script="' + escapeHtml(item.initScript) + '" ' +
                        'data-version="' + escapeHtml(item.version) + '" ' +
                        'data-cpu="' + escapeHtml(item.cpu) + '" ' +
                        'data-memory="' + escapeHtml(item.memory) + '" ' +
                        'data-disk="' + escapeHtml(item.disk) + '" ' +
                        'data-workspaces="' + escapeHtml(item.workspaces || 0) + '" ' +
                        'data-updated-at="' + escapeHtml(item.updatedAt || "") + '" ' +
                        'data-owner="' + escapeHtml(item.owner) + '" ' +
                        'data-status="' + escapeHtml(item.status || "Active") + '" ' +
                        'data-status-class="' + escapeHtml(item.statusClass || normalizeStatusClass(item.status)) + '">编辑</a> ' +
                    '<a href="#" class="btn btn-danger btn-sm btn-remove-template" data-name="' + escapeHtml(item.name) + '">删除</a>' +
                '</div>' +
            '</div>';
    }

    window.initCoderTemplates = function () {
        var mode = "add";

        function renderRuntimeTypeOptions(selected) {
            var html = "";
            selected = normalizeRuntimeType(selected);

            $.each(runtimeTypeOrder, function (_, key) {
                html += '<option value="' + escapeHtml(key) + '">' + escapeHtml(runtimeOptions[key].label) + '</option>';
            });

            $("#template-app-type").html(html).val(selected);
        }

        function updateSummary(templates) {
            var activeCount = 0;
            var primaryImageRepo = "";

            $.each(templates, function (_, item) {
                if ((item.status || "Active") === "Active") {
                    activeCount += 1;
                }
                if (!primaryImageRepo && item.imageRepo) {
                    primaryImageRepo = item.imageRepo;
                }
            });

            $("#template-count").text(templates.length);
            $("#active-count").text(activeCount);
            $("#primary-image-repo").text(primaryImageRepo || "lscr.io/linuxserver/webtop");
            $("#template-toolbar-meta").text("共 " + templates.length + " 个模板版本");
        }

        function applyTemplateFilter() {
            var keyword = $.trim($("#template-filter").val()).toLowerCase();
            var visibleCount = 0;

            $("#template-list-body .template-item").each(function () {
                var haystack = ($(this).attr("data-search") || "").toLowerCase();
                var matched = !keyword || haystack.indexOf(keyword) >= 0;
                $(this).toggle(matched);
                if (matched) {
                    visibleCount += 1;
                }
            });

            $("#template-empty").toggle(visibleCount === 0);
        }

        function openCreateModal() {
            mode = "add";
            $("#template-modal-title").text("新建模板");
            $("#template-form")[0].reset();
            $("#template-name").prop("readonly", false);
            renderRuntimeTypeOptions("webtop");
            applyRuntimeOptions("webtop", {
                version: runtimeOptions.webtop.versions[0],
                imageRepo: runtimeOptions.webtop.imageRepos[0]
            });
            $("#template-cpu").val("2");
            $("#template-memory").val("4Gi");
            $("#template-disk").val("20Gi");
            $("#template-init-script").val("#!/bin/sh\nset -e\n");
            $("#template-modal").modal("show");
        }

        function openEditModal(data) {
            var appType = normalizeRuntimeType(data.appType || "webtop");
            mode = "edit";
            $("#template-modal-title").text("编辑模板");
            $("#template-name").val(data.name).prop("readonly", true);
            $("#template-display-name").val(data.displayName);
            renderRuntimeTypeOptions(appType);
            $("#template-description").val(data.description);
            $("#template-init-script").val(data.initScript);
            applyRuntimeOptions(appType, {
                version: data.version,
                imageRepo: data.imageRepo
            });
            $("#template-cpu").val(data.cpu || "2");
            $("#template-memory").val(data.memory || "4Gi");
            $("#template-disk").val(data.disk || "20Gi");
            $("#template-modal").modal("show");
        }

        function applyRuntimeOptions(appType, current) {
            var runtime = runtimeOptions[normalizeRuntimeType(appType)] || runtimeOptions.webtop;
            var versionHtml = "";
            var repoHtml = "";

            $.each(runtime.versions, function (_, version) {
                versionHtml += '<option value="' + escapeHtml(version) + '">' + escapeHtml(version) + '</option>';
            });
            $.each(runtime.imageRepos, function (_, repo) {
                repoHtml += '<option value="' + escapeHtml(repo) + '"></option>';
            });

            $("#template-version").html(versionHtml).val((current && current.version) || runtime.versions[0]);
            $("#template-image-repo-options").html(repoHtml);
            $("#template-image-repo").val((current && current.imageRepo) || runtime.imageRepos[0]);
        }

        function bindTemplateActions() {
            $(".btn-edit-template").off("click").on("click", function (e) {
                e.preventDefault();
                openEditModal($(this).data());
            });

            $(".btn-remove-template").off("click").on("click", function (e) {
                var $button = $(this);
                e.preventDefault();
                var name = $button.data("name");
                if (!window.confirm("确认删除模板版本 " + name + " 吗？")) {
                    return;
                }
                $.post("/coder/api/template/remove", {name: name}).done(function (res) {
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

        function refreshTemplates() {
            $.get("/coder/api/templates", {_t: Date.now()}).done(function (res) {
                var templates;
                var html = "";

                if (res.code !== 0 || !res.data || !res.data.templates) {
                    showMessage(res.msg || "刷新失败");
                    return;
                }

                templates = res.data.templates;
                $.each(templates, function (_, item) {
                    html += templateCard(item);
                });

                $("#template-list-body").html(html);
                updateSummary(templates);
                bindTemplateActions();
                applyTemplateFilter();
            }).fail(function () {
                showMessage("刷新失败");
            });
        }

        function submitForm() {
            var url = mode === "add" ? "/coder/api/template/add" : "/coder/api/template/edit";
            var payload = {
                name: $("#template-name").val(),
                displayName: $("#template-display-name").val(),
                appType: normalizeRuntimeType($("#template-app-type").val()),
                description: $("#template-description").val(),
                imageRepo: $("#template-image-repo").val(),
                initScript: $("#template-init-script").val(),
                version: $("#template-version").val(),
                cpu: $("#template-cpu").val(),
                memory: $("#template-memory").val(),
                disk: $("#template-disk").val()
            };

            $.post(url, payload).done(function (res) {
                if (res.code === 0) {
                    $("#template-modal").modal("hide");
                    reloadListPage();
                    return;
                }
                showMessage(res.msg || "请求失败");
            }).fail(function (xhr) {
                showMessage((xhr.responseJSON && xhr.responseJSON.msg) || "请求失败");
            });
        }

        $("#btn-new-template").off("click").on("click", function (e) {
            e.preventDefault();
            openCreateModal();
        });

        $("#template-app-type").off("change").on("change", function () {
            applyRuntimeOptions(normalizeRuntimeType($(this).val()));
        });
        $("#template-filter").off("keyup").on("keyup", applyTemplateFilter);
        $("#template-form").off("submit").on("submit", function (e) {
            e.preventDefault();
            submitForm();
        });

        renderRuntimeTypeOptions("webtop");
        refreshTemplates();
    };
})(jQuery);
