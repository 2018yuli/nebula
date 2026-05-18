(function ($) {
    function showMessage(msg) {
        if (window.layer && layer.msg) {
            layer.msg(msg);
            return;
        }
        alert(msg);
    }

    function settingCard(item) {
        return '' +
            '<div class="setting-card">' +
            '<div class="setting-name">' + item.name + '</div>' +
            '<div class="setting-value">' + item.value + '</div>' +
            '<div class="setting-desc">' + item.description + '</div>' +
            '</div>';
    }

    window.initCoderDeployment = function () {
        function refreshDeployment() {
            $.get("/coder/api/deployment").done(function (res) {
                if (res.code !== 0 || !res.data) {
                    showMessage(res.msg || "刷新失败");
                    return;
                }

                $("#deployment-health").removeClass().addClass("status-pill status-" + res.data.healthClass).text(res.data.health);
                $("#deployment-meta").text("模板族 " + res.data.templateFamily + " · 认证 " + res.data.userAuthMode);

                var html = "";
                $.each(res.data.settings || [], function (_, item) {
                    html += settingCard(item);
                });
                $("#deployment-settings").html(html);
            }).fail(function () {
                showMessage("刷新失败");
            });
        }

        $("#btn-refresh-deployment").off("click").on("click", function (e) {
            e.preventDefault();
            refreshDeployment();
        });
    };
})(jQuery);
