#include <gtk/gtk.h>
#include <webkit2/webkit2.h>

extern void goHiddenMessage(char *text);

void run_window(const char *url, const char *title) {
    g_set_prgname("insta-downloader"); /* matches the .desktop file */
    gtk_init(NULL, NULL);
    gtk_window_set_default_icon_name("insta-downloader");
    GtkWidget *window = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(window), title);
    gtk_window_set_default_size(GTK_WINDOW(window), 1020, 900);
    WebKitWebContext *context = webkit_web_context_new_ephemeral();
    GtkWidget *view = webkit_web_view_new_with_context(context);
    gtk_container_add(GTK_CONTAINER(window), view);
    g_signal_connect(window, "destroy", G_CALLBACK(gtk_main_quit), NULL);
    webkit_web_view_load_uri(WEBKIT_WEB_VIEW(view), url);
    gtk_widget_show_all(window);
    gtk_widget_grab_focus(view);
    gtk_main();
}

static WebKitWebView *hidden;

static void on_message(WebKitUserContentManager *manager, WebKitJavascriptResult *result, gpointer data) {
    char *text = jsc_value_to_string(webkit_javascript_result_get_js_value(result));
    goHiddenMessage(text);
    g_free(text);
}

void run_hidden(const char *url, const char *script) {
    gtk_init(NULL, NULL);
    WebKitUserContentManager *manager = webkit_user_content_manager_new();
    g_signal_connect(manager, "script-message-received::ig", G_CALLBACK(on_message), NULL);
    webkit_user_content_manager_register_script_message_handler(manager, "ig");
    webkit_user_content_manager_add_script(manager, webkit_user_script_new(
        script, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
        WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL));
    WebKitWebContext *context = webkit_web_context_new_ephemeral();
    hidden = WEBKIT_WEB_VIEW(g_object_new(WEBKIT_TYPE_WEB_VIEW,
        "user-content-manager", manager, "web-context", context, NULL));
    webkit_web_view_set_is_muted(hidden, TRUE);
    /* An offscreen window has no OpenGL; WebKit aborts if it tries to use it. */
    webkit_settings_set_hardware_acceleration_policy(
        webkit_web_view_get_settings(hidden), WEBKIT_HARDWARE_ACCELERATION_POLICY_NEVER);
    GtkWidget *window = gtk_offscreen_window_new();
    gtk_window_set_default_size(GTK_WINDOW(window), 1300, 1400);
    gtk_container_add(GTK_CONTAINER(window), GTK_WIDGET(hidden));
    gtk_widget_show_all(window);
    webkit_web_view_load_uri(hidden, url);
    gtk_main();
}

static gboolean navigate_idle(gpointer url) {
    webkit_web_view_load_uri(hidden, url);
    return G_SOURCE_REMOVE;
}

void hidden_navigate(const char *url) { g_idle_add(navigate_idle, (gpointer)url); }
