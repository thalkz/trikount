self.addEventListener("install", function () {
    self.skipWaiting();
});

self.addEventListener("activate", function (event) {
    event.waitUntil(self.clients.claim());
});

self.addEventListener("push", function (event) {
    var data = { title: "Trikount", body: "Nouvelle dépense ajoutée", url: "/" };
    if (event.data) {
        try {
            var parsed = event.data.json();
            if (parsed.title) data.title = parsed.title;
            if (parsed.body) data.body = parsed.body;
            if (parsed.url) data.url = parsed.url;
        } catch (e) {
            data.body = event.data.text() || data.body;
        }
    }

    event.waitUntil(
        self.registration.showNotification(data.title, {
            body: data.body,
            icon: "/assets/icons/icon-192.png",
            badge: "/assets/icons/icon-192.png",
            data: { url: data.url }
        })
    );
});

self.addEventListener("notificationclick", function (event) {
    event.notification.close();
    var targetUrl = (event.notification.data && event.notification.data.url) || "/";

    event.waitUntil(
        self.clients.matchAll({ type: "window", includeUncontrolled: true }).then(function (clientList) {
            var fullUrl = new URL(targetUrl, self.location.origin).href;
            for (var i = 0; i < clientList.length; i++) {
                var client = clientList[i];
                if (client.url === fullUrl && "focus" in client) {
                    return client.focus();
                }
            }
            if (self.clients.openWindow) {
                return self.clients.openWindow(targetUrl);
            }
        })
    );
});
