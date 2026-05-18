(function ($) {
    function userRow(item) {
        return '' +
            '<tr data-search="' + [
                item.username,
                item.name,
                item.email,
                item.role,
                item.status,
                item.lastSeen
            ].join(' ').toLowerCase() + '">' +
            '<td>' +
            '<div class="user-name">' + item.name + '</div>' +
            '<div class="user-meta">@' + item.username + '</div>' +
            '<div class="user-meta" style="margin-top:4px;">' + item.email + '</div>' +
            '</td>' +
            '<td>' + item.role + '</td>' +
            '<td><span class="status-pill status-' + item.statusClass + '">' + item.status + '</span></td>' +
            '<td>' + item.workspaces + '</td>' +
            '<td>' + item.lastSeen + '</td>' +
            '<td class="text-right">' +
            '<a href="#" class="btn btn-default btn-xs btn-user-details" data-name="' + item.name + '" data-username="' + item.username + '" data-email="' + item.email + '" data-role="' + item.role + '" data-status="' + item.status + '" data-workspaces="' + item.workspaces + '" data-last-seen="' + item.lastSeen + '">详情</a> ' +
            '<a href="#" class="btn btn-primary btn-xs btn-user-manage" data-username="' + item.username + '">管理</a>' +
            '</td>' +
            '</tr>';
    }

    function showMessage(msg) {
        if (window.layer && layer.msg) {
            layer.msg(msg);
            return;
        }
        alert(msg);
    }

    window.initCoderUsers = function () {
        function applyUserFilter() {
            var keyword = $.trim($("#user-filter").val()).toLowerCase();
            $("#user-table-body tr").each(function () {
                var haystack = ($(this).attr("data-search") || "").toLowerCase();
                $(this).toggle(!keyword || haystack.indexOf(keyword) >= 0);
            });
        }

        function bindUserActions() {
            $(".btn-user-details").off("click").on("click", function (e) {
                e.preventDefault();
                var data = $(this).data();
                var lines = [
                    "用户：" + data.name + " (@" + data.username + ")",
                    "邮箱：" + data.email,
                    "角色：" + data.role,
                    "状态：" + data.status,
                    "工作区：" + data.workspaces,
                    "最后在线：" + data.lastSeen
                ];
                showMessage(lines.join("\n"));
            });

            $(".btn-user-manage").off("click").on("click", function (e) {
                e.preventDefault();
                var username = $(this).data("username");
                window.location.href = "/system/user/";
                showMessage("正在打开 @" + username + " 的系统用户管理");
            });
        }

        function refreshUsers() {
            $.get("/coder/api/users").done(function (res) {
                if (res.code !== 0 || !res.data || !res.data.users) {
                    showMessage(res.msg || "刷新失败");
                    return;
                }

                var html = "";
                $.each(res.data.users, function (_, item) {
                    html += userRow(item);
                });
                $("#user-table-body").html(html);
                $("#user-count-text").text(res.data.userCount + " 个用户 · " + res.data.ownerCount + " 个所有者");
                bindUserActions();
                applyUserFilter();
            }).fail(function () {
                showMessage("刷新失败");
            });
        }

        $("#btn-refresh-users").off("click").on("click", function (e) {
            e.preventDefault();
            refreshUsers();
        });

        $("#user-filter").off("keyup").on("keyup", applyUserFilter);

        bindUserActions();
    };
})(jQuery);
