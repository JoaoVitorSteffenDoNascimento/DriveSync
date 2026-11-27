#include <arpa/inet.h>
#include <errno.h>
#include <gtk/gtk.h>
#include <libappindicator/app-indicator.h>
#include <netinet/in.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>

typedef struct {
    int pid;
    int port;
    char token[256];
} DaemonState;

static char g_state_path[1024];
static char g_launcher_path[1024];
static char g_icon_path[1024];

static int extract_json_int(const char *buf, const char *key) {
    char pat[128];
    snprintf(pat, sizeof(pat), "\"%s\"", key);
    const char *p = strstr(buf, pat);
    if (!p) return 0;
    p = strchr(p + strlen(pat), ':');
    if (!p) return 0;
    return atoi(p + 1);
}

static void extract_json_str(const char *buf, const char *key, char *out, size_t out_sz) {
    out[0] = '\0';
    char pat[128];
    snprintf(pat, sizeof(pat), "\"%s\"", key);
    const char *p = strstr(buf, pat);
    if (!p) return;
    p = strchr(p + strlen(pat), ':');
    if (!p) return;
    p = strchr(p + 1, '"');
    if (!p) return;
    p++;
    size_t i = 0;
    while (*p && *p != '"' && i + 1 < out_sz) {
        if (*p == '\\' && *(p + 1)) {
            p++;
        }
        out[i++] = *p++;
    }
    out[i] = '\0';
}

static gboolean read_daemon_state(DaemonState *st) {
    memset(st, 0, sizeof(*st));
    FILE *f = fopen(g_state_path, "r");
    if (!f) return FALSE;
    char buf[4096];
    size_t n = fread(buf, 1, sizeof(buf) - 1, f);
    fclose(f);
    buf[n] = '\0';
    st->pid = extract_json_int(buf, "pid");
    st->port = extract_json_int(buf, "port");
    extract_json_str(buf, "token", st->token, sizeof(st->token));
    return (st->pid > 0 && st->port > 0);
}

static gboolean is_pid_alive(int pid) {
    if (pid <= 0) return FALSE;
    return (kill((pid_t)pid, 0) == 0 || errno == EPERM);
}

static void trigger_sync_all_http(void) {
    DaemonState st;
    if (!read_daemon_state(&st)) return;

    int fd = socket(AF_INET, SOCK_STREAM, 0);
    if (fd < 0) return;

    struct timeval tv = {.tv_sec = 2, .tv_usec = 0};
    setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
    setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));

    struct sockaddr_in addr;
    memset(&addr, 0, sizeof(addr));
    addr.sin_family = AF_INET;
    addr.sin_port = htons((uint16_t)st.port);
    inet_pton(AF_INET, "127.0.0.1", &addr.sin_addr);

    if (connect(fd, (struct sockaddr *)&addr, sizeof(addr)) == 0) {
        char req[1024];
        int len = snprintf(
            req, sizeof(req),
            "POST /api/sync-all HTTP/1.1\r\n"
            "Host: 127.0.0.1:%d\r\n"
            "X-DriveSync-Token: %s\r\n"
            "Content-Length: 0\r\n"
            "Connection: close\r\n\r\n",
            st.port, st.token);
        if (len > 0) {
            ssize_t ignored = send(fd, req, (size_t)len, 0);
            (void)ignored;
            char resp[256];
            ignored = recv(fd, resp, sizeof(resp), 0);
            (void)ignored;
        }
    }
    close(fd);
}

static void on_open_window(GtkMenuItem *item, gpointer data) {
    (void)item;
    (void)data;
    gchar *argv[] = {g_launcher_path, "--window", NULL};
    g_spawn_async(NULL, argv, NULL, G_SPAWN_SEARCH_PATH, NULL, NULL, NULL, NULL);
}

static void on_sync_now(GtkMenuItem *item, gpointer data) {
    (void)item;
    (void)data;
    trigger_sync_all_http();
}

static void on_quit_all(GtkMenuItem *item, gpointer data) {
    (void)item;
    (void)data;
    DaemonState st;
    if (read_daemon_state(&st) && st.pid > 0) {
        kill((pid_t)st.pid, SIGTERM);
    }
    gchar *argv[] = {"pkill", "-TERM", "-f", "drivesync_ui\\.py", NULL};
    g_spawn_async(NULL, argv, NULL, G_SPAWN_SEARCH_PATH, NULL, NULL, NULL, NULL);
    gtk_main_quit();
}

static gboolean check_daemon_watchdog(gpointer data) {
    (void)data;
    DaemonState st;
    if (!read_daemon_state(&st) || !is_pid_alive(st.pid)) {
        gtk_main_quit();
        return G_SOURCE_REMOVE;
    }
    return G_SOURCE_CONTINUE;
}

static void handle_term_signal(int sig) {
    (void)sig;
    gtk_main_quit();
}

int main(int argc, char *argv[]) {
    signal(SIGTERM, handle_term_signal);
    signal(SIGINT, handle_term_signal);

    const char *home = getenv("HOME");
    if (!home) home = "/tmp";
    const char *xdg_cfg = getenv("XDG_CONFIG_HOME");
    const char *data_dir = getenv("DRIVESYNC_DATA_DIR");
    if (data_dir && data_dir[0]) {
        snprintf(g_state_path, sizeof(g_state_path), "%s/daemon.json", data_dir);
    } else if (xdg_cfg && xdg_cfg[0]) {
        snprintf(g_state_path, sizeof(g_state_path), "%s/DriveSync/daemon.json", xdg_cfg);
    } else {
        snprintf(g_state_path, sizeof(g_state_path), "%s/.config/DriveSync/daemon.json", home);
    }

    const char *launcher = getenv("DRIVESYNC_LAUNCHER");
    if (launcher && launcher[0]) {
        snprintf(g_launcher_path, sizeof(g_launcher_path), "%s", launcher);
    } else {
        snprintf(g_launcher_path, sizeof(g_launcher_path), "%s/.local/bin/drivesync", home);
    }

    const char *icon_env = getenv("DRIVESYNC_ICON");
    if (icon_env && icon_env[0]) {
        snprintf(g_icon_path, sizeof(g_icon_path), "%s", icon_env);
    } else {
        snprintf(g_icon_path, sizeof(g_icon_path), "drivesync");
    }

    gtk_init(&argc, &argv);

    AppIndicator *ind = app_indicator_new(
        "drivesync-tray",
        g_icon_path,
        APP_INDICATOR_CATEGORY_APPLICATION_STATUS);
    app_indicator_set_status(ind, APP_INDICATOR_STATUS_ACTIVE);
    app_indicator_set_title(ind, "DriveSync — Sincronização ativa");

    GtkWidget *menu = gtk_menu_new();

    GtkWidget *item_open = gtk_menu_item_new_with_label("Abrir DriveSync");
    g_signal_connect(item_open, "activate", G_CALLBACK(on_open_window), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), item_open);

    GtkWidget *item_sync = gtk_menu_item_new_with_label("Sincronizar Pastas Agora");
    g_signal_connect(item_sync, "activate", G_CALLBACK(on_sync_now), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), item_sync);

    gtk_menu_shell_append(GTK_MENU_SHELL(menu), gtk_separator_menu_item_new());

    GtkWidget *item_quit = gtk_menu_item_new_with_label("Sair do DriveSync");
    g_signal_connect(item_quit, "activate", G_CALLBACK(on_quit_all), NULL);
    gtk_menu_shell_append(GTK_MENU_SHELL(menu), item_quit);

    gtk_widget_show_all(menu);
    app_indicator_set_menu(ind, GTK_MENU(menu));
    app_indicator_set_secondary_activate_target(ind, item_open);

    g_timeout_add_seconds(3, check_daemon_watchdog, NULL);
    gtk_main();
    return 0;
}
