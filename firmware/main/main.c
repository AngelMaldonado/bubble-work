// The Bubble Work collector: a small device on its person's desk that beeps
// when their Report waits for answers.
//
//   - Set up over USB from Settings → Devices (Web Serial): one `BW:{json}` line
//     with the Wi-Fi, the device's id and secret, the broker's host and port
//     and the CA to trust. Saved in NVS; then it restarts and connects.
//   - Wi-Fi, then MQTT over TLS to the instance's broker as bw/<id>.
//   - bw/<id>/in/report says how many questions wait; `beep` sounds it.
//   - BOOT: a short press silences; held 5 s, it forgets its settings.
//
// Wiring (ESP32 DevKit V1):
//   OLED    SDA -> D21, SCK -> D22, VDD -> 3V3, GND -> GND   (SSD1306 128x64, I2C 0x3C/0x3D)
//   Buzzer  + -> D23, - -> GND
//   Button  the board's BOOT button (GPIO0)

#include <ctype.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "driver/gpio.h"
#include "driver/i2c_master.h"
#include "driver/ledc.h"
#include "driver/uart.h"
#include "esp_crt_bundle.h"
#include "esp_event.h"
#include "esp_lcd_panel_io.h"
#include "esp_lcd_panel_ops.h"
#include "esp_lcd_panel_vendor.h"
#include "esp_log.h"
#include "esp_netif.h"
#include "esp_system.h"
#include "esp_wifi.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "mqtt_client.h"
#include "nvs.h"
#include "nvs_flash.h"

#define FW_VERSION "0.1.1"
static const char *TAG = "collector";

#define PIN_SDA 21
#define PIN_SCL 22
#define PIN_BUZZER 23
#define PIN_BUTTON 0 // BOOT
#define PIN_LED 2

#define OLED_W 128
#define OLED_H 64
#define BEEP_HZ 2000

// ── display ─────────────────────────────────────────────────────────────────────

// The classic 5x7 font, ASCII 0x20..0x7E: one byte per column, bit 0 = top row.
static const uint8_t FONT[95][5] = {
    {0x00, 0x00, 0x00, 0x00, 0x00}, {0x00, 0x00, 0x5F, 0x00, 0x00}, {0x00, 0x07, 0x00, 0x07, 0x00}, {0x14, 0x7F, 0x14, 0x7F, 0x14},
    {0x24, 0x2A, 0x7F, 0x2A, 0x12}, {0x23, 0x13, 0x08, 0x64, 0x62}, {0x36, 0x49, 0x55, 0x22, 0x50}, {0x00, 0x05, 0x03, 0x00, 0x00},
    {0x00, 0x1C, 0x22, 0x41, 0x00}, {0x00, 0x41, 0x22, 0x1C, 0x00}, {0x08, 0x2A, 0x1C, 0x2A, 0x08}, {0x08, 0x08, 0x3E, 0x08, 0x08},
    {0x00, 0x50, 0x30, 0x00, 0x00}, {0x08, 0x08, 0x08, 0x08, 0x08}, {0x00, 0x60, 0x60, 0x00, 0x00}, {0x20, 0x10, 0x08, 0x04, 0x02},
    {0x3E, 0x51, 0x49, 0x45, 0x3E}, {0x00, 0x42, 0x7F, 0x40, 0x00}, {0x42, 0x61, 0x51, 0x49, 0x46}, {0x21, 0x41, 0x45, 0x4B, 0x31},
    {0x18, 0x14, 0x12, 0x7F, 0x10}, {0x27, 0x45, 0x45, 0x45, 0x39}, {0x3C, 0x4A, 0x49, 0x49, 0x30}, {0x01, 0x71, 0x09, 0x05, 0x03},
    {0x36, 0x49, 0x49, 0x49, 0x36}, {0x06, 0x49, 0x49, 0x29, 0x1E}, {0x00, 0x36, 0x36, 0x00, 0x00}, {0x00, 0x56, 0x36, 0x00, 0x00},
    {0x00, 0x08, 0x14, 0x22, 0x41}, {0x14, 0x14, 0x14, 0x14, 0x14}, {0x41, 0x22, 0x14, 0x08, 0x00}, {0x02, 0x01, 0x51, 0x09, 0x06},
    {0x32, 0x49, 0x79, 0x41, 0x3E}, {0x7E, 0x11, 0x11, 0x11, 0x7E}, {0x7F, 0x49, 0x49, 0x49, 0x36}, {0x3E, 0x41, 0x41, 0x41, 0x22},
    {0x7F, 0x41, 0x41, 0x22, 0x1C}, {0x7F, 0x49, 0x49, 0x49, 0x41}, {0x7F, 0x09, 0x09, 0x01, 0x01}, {0x3E, 0x41, 0x41, 0x51, 0x32},
    {0x7F, 0x08, 0x08, 0x08, 0x7F}, {0x00, 0x41, 0x7F, 0x41, 0x00}, {0x20, 0x40, 0x41, 0x3F, 0x01}, {0x7F, 0x08, 0x14, 0x22, 0x41},
    {0x7F, 0x40, 0x40, 0x40, 0x40}, {0x7F, 0x02, 0x04, 0x02, 0x7F}, {0x7F, 0x04, 0x08, 0x10, 0x7F}, {0x3E, 0x41, 0x41, 0x41, 0x3E},
    {0x7F, 0x09, 0x09, 0x09, 0x06}, {0x3E, 0x41, 0x51, 0x21, 0x5E}, {0x7F, 0x09, 0x19, 0x29, 0x46}, {0x46, 0x49, 0x49, 0x49, 0x31},
    {0x01, 0x01, 0x7F, 0x01, 0x01}, {0x3F, 0x40, 0x40, 0x40, 0x3F}, {0x1F, 0x20, 0x40, 0x20, 0x1F}, {0x7F, 0x20, 0x18, 0x20, 0x7F},
    {0x63, 0x14, 0x08, 0x14, 0x63}, {0x03, 0x04, 0x78, 0x04, 0x03}, {0x61, 0x51, 0x49, 0x45, 0x43}, {0x00, 0x00, 0x7F, 0x41, 0x41},
    {0x02, 0x04, 0x08, 0x10, 0x20}, {0x41, 0x41, 0x7F, 0x00, 0x00}, {0x04, 0x02, 0x01, 0x02, 0x04}, {0x40, 0x40, 0x40, 0x40, 0x40},
    {0x00, 0x01, 0x02, 0x04, 0x00}, {0x20, 0x54, 0x54, 0x54, 0x78}, {0x7F, 0x48, 0x44, 0x44, 0x38}, {0x38, 0x44, 0x44, 0x44, 0x20},
    {0x38, 0x44, 0x44, 0x48, 0x7F}, {0x38, 0x54, 0x54, 0x54, 0x18}, {0x08, 0x7E, 0x09, 0x01, 0x02}, {0x08, 0x14, 0x54, 0x54, 0x3C},
    {0x7F, 0x08, 0x04, 0x04, 0x78}, {0x00, 0x44, 0x7D, 0x40, 0x00}, {0x20, 0x40, 0x44, 0x3D, 0x00}, {0x00, 0x7F, 0x10, 0x28, 0x44},
    {0x00, 0x41, 0x7F, 0x40, 0x00}, {0x7C, 0x04, 0x18, 0x04, 0x78}, {0x7C, 0x08, 0x04, 0x04, 0x78}, {0x38, 0x44, 0x44, 0x44, 0x38},
    {0x7C, 0x14, 0x14, 0x14, 0x08}, {0x08, 0x14, 0x14, 0x18, 0x7C}, {0x7C, 0x08, 0x04, 0x04, 0x08}, {0x48, 0x54, 0x54, 0x54, 0x20},
    {0x04, 0x3F, 0x44, 0x40, 0x20}, {0x3C, 0x40, 0x40, 0x20, 0x7C}, {0x1C, 0x20, 0x40, 0x20, 0x1C}, {0x3C, 0x40, 0x30, 0x40, 0x3C},
    {0x44, 0x28, 0x10, 0x28, 0x44}, {0x0C, 0x50, 0x50, 0x50, 0x3C}, {0x44, 0x64, 0x54, 0x4C, 0x44}, {0x00, 0x08, 0x36, 0x41, 0x00},
    {0x00, 0x00, 0x7F, 0x00, 0x00}, {0x00, 0x41, 0x36, 0x08, 0x00}, {0x08, 0x08, 0x2A, 0x1C, 0x08},
};

// SSD1306 GDDRAM layout: 8 pages of 128 bytes, each byte is a vertical strip of 8 pixels.
static uint8_t fb[OLED_W * OLED_H / 8];

static i2c_master_bus_handle_t bus;
static esp_lcd_panel_io_handle_t io;
static esp_lcd_panel_handle_t panel;

static void set_pixel(int x, int y)
{
    if (x < 0 || x >= OLED_W || y < 0 || y >= OLED_H) return;
    fb[(y / 8) * OLED_W + x] |= 1 << (y % 8);
}

// Draws text scaled by `s`, centred; each character takes 6*s px. Cut to fit.
static void text(const char *t, int y, int s)
{
    int max = OLED_W / (6 * s), n = (int)strlen(t);
    if (n > max) n = max;
    int x = (OLED_W - n * 6 * s) / 2;
    for (int i = 0; i < n; i++, x += 6 * s) {
        unsigned char c = (unsigned char)t[i];
        const uint8_t *g = FONT[(c < 0x20 || c > 0x7E) ? '?' - 0x20 : c - 0x20];
        for (int cx = 0; cx < 5; cx++)
            for (int cy = 0; cy < 7; cy++)
                if (g[cx] & (1 << cy))
                    for (int dx = 0; dx < s; dx++)
                        for (int dy = 0; dy < s; dy++) set_pixel(x + cx * s + dx, y + cy * s + dy);
    }
}

static void oled_close(void)
{
    if (panel) esp_lcd_panel_del(panel);
    if (io) esp_lcd_panel_io_del(io);
    panel = NULL;
    io = NULL;
}

// Probes 0x3C and 0x3D and opens the panel that answers.
static void oled_try_open(void)
{
    uint16_t addr = 0;
    if (i2c_master_probe(bus, 0x3C, 20) == ESP_OK) addr = 0x3C;
    else if (i2c_master_probe(bus, 0x3D, 20) == ESP_OK) addr = 0x3D;
    if (!addr) return;
    esp_lcd_panel_io_i2c_config_t io_cfg = {
        .dev_addr = addr, .scl_speed_hz = 400 * 1000, .control_phase_bytes = 1,
        .lcd_cmd_bits = 8, .lcd_param_bits = 8, .dc_bit_offset = 6,
    };
    esp_lcd_panel_ssd1306_config_t ssd_cfg = {.height = OLED_H};
    esp_lcd_panel_dev_config_t panel_cfg = {.bits_per_pixel = 1, .reset_gpio_num = -1, .vendor_config = &ssd_cfg};
    esp_err_t err = esp_lcd_new_panel_io_i2c(bus, &io_cfg, &io);
    if (err == ESP_OK) err = esp_lcd_new_panel_ssd1306(io, &panel_cfg, &panel);
    if (err == ESP_OK) err = esp_lcd_panel_reset(panel);
    if (err == ESP_OK) err = esp_lcd_panel_init(panel);
    if (err == ESP_OK) err = esp_lcd_panel_disp_on_off(panel, true);
    if (err != ESP_OK) oled_close();
}

// Three lines: a big one and two small ones.
static void screen(const char *big, const char *a, const char *b)
{
    if (!panel) oled_try_open();
    if (!panel) return;
    memset(fb, 0, sizeof(fb));
    text(big, 4, 2);
    text(a, 32, 1);
    text(b, 46, 1);
    if (esp_lcd_panel_draw_bitmap(panel, 0, 0, OLED_W, OLED_H, fb) != ESP_OK) oled_close();
}

// ── buzzer ──────────────────────────────────────────────────────────────────────

static void buzzer_init(void)
{
    ledc_timer_config_t timer = {
        .speed_mode = LEDC_LOW_SPEED_MODE, .timer_num = LEDC_TIMER_0, .duty_resolution = LEDC_TIMER_10_BIT,
        .freq_hz = BEEP_HZ, .clk_cfg = LEDC_AUTO_CLK,
    };
    ESP_ERROR_CHECK(ledc_timer_config(&timer));
    ledc_channel_config_t ch = {
        .speed_mode = LEDC_LOW_SPEED_MODE, .channel = LEDC_CHANNEL_0, .timer_sel = LEDC_TIMER_0, .gpio_num = PIN_BUZZER, .duty = 0,
    };
    ESP_ERROR_CHECK(ledc_channel_config(&ch));
}

static void tone(int ms)
{
    ledc_set_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0, 512); // 50% of 10 bits
    ledc_update_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0);
    vTaskDelay(pdMS_TO_TICKS(ms));
    ledc_set_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0, 0);
    ledc_update_duty(LEDC_LOW_SPEED_MODE, LEDC_CHANNEL_0);
}

// ── a little JSON ───────────────────────────────────────────────────────────────
// What arrives is a flat object of strings, numbers and booleans: found by key.

static const char *json_value(const char *js, const char *key)
{
    char want[48];
    snprintf(want, sizeof(want), "\"%s\"", key);
    for (const char *p = strstr(js, want); p; p = strstr(p + 1, want)) {
        const char *q = p + strlen(want);
        while (isspace((unsigned char)*q)) q++;
        if (*q != ':') continue;
        q++;
        while (isspace((unsigned char)*q)) q++;
        return q;
    }
    return NULL;
}

// json_str copies a string value, unescaping it. False if absent or too long.
static bool json_str(const char *js, const char *key, char *out, size_t n)
{
    const char *p = json_value(js, key);
    if (!p || *p != '"') return false;
    size_t i = 0;
    for (p++; *p && *p != '"'; p++) {
        char c = *p;
        if (c == '\\') {
            p++;
            switch (*p) {
            case 'n': c = '\n'; break;
            case 'r': c = '\r'; break;
            case 't': c = '\t'; break;
            case 'u': c = '?'; p += 4; break; // only ASCII is expected
            default: c = *p;
            }
        }
        if (i + 1 >= n) return false;
        out[i++] = c;
    }
    out[i] = 0;
    return *p == '"';
}

static long json_num(const char *js, const char *key, long def)
{
    const char *p = json_value(js, key);
    return p ? strtol(p, NULL, 10) : def;
}

static bool json_bool(const char *js, const char *key)
{
    const char *p = json_value(js, key);
    return p && strncmp(p, "true", 4) == 0;
}

// ── settings (NVS) ──────────────────────────────────────────────────────────────

static struct {
    char ssid[33], pass[65], id[32], secret[80], host[64];
    int port;
    char ca[4096];
} cfg;
static bool configured;

static void load_settings(void)
{
    nvs_handle_t h;
    if (nvs_open("bw", NVS_READONLY, &h) != ESP_OK) return;
    size_t n;
    bool ok = true;
    n = sizeof(cfg.ssid); ok &= nvs_get_str(h, "ssid", cfg.ssid, &n) == ESP_OK;
    n = sizeof(cfg.pass); if (nvs_get_str(h, "pass", cfg.pass, &n) != ESP_OK) cfg.pass[0] = 0;
    n = sizeof(cfg.id); ok &= nvs_get_str(h, "id", cfg.id, &n) == ESP_OK;
    n = sizeof(cfg.secret); ok &= nvs_get_str(h, "secret", cfg.secret, &n) == ESP_OK;
    n = sizeof(cfg.host); ok &= nvs_get_str(h, "host", cfg.host, &n) == ESP_OK;
    n = sizeof(cfg.ca); if (nvs_get_str(h, "ca", cfg.ca, &n) != ESP_OK) cfg.ca[0] = 0;
    int32_t port = 8883;
    nvs_get_i32(h, "port", &port);
    cfg.port = (int)port;
    nvs_close(h);
    configured = ok && cfg.ssid[0] && cfg.id[0] && cfg.secret[0] && cfg.host[0];
}

static esp_err_t save_settings(void)
{
    nvs_handle_t h;
    esp_err_t err = nvs_open("bw", NVS_READWRITE, &h);
    if (err != ESP_OK) return err;
    err = nvs_set_str(h, "ssid", cfg.ssid);
    if (err == ESP_OK) err = nvs_set_str(h, "pass", cfg.pass);
    if (err == ESP_OK) err = nvs_set_str(h, "id", cfg.id);
    if (err == ESP_OK) err = nvs_set_str(h, "secret", cfg.secret);
    if (err == ESP_OK) err = nvs_set_str(h, "host", cfg.host);
    if (err == ESP_OK) err = nvs_set_str(h, "ca", cfg.ca);
    if (err == ESP_OK) err = nvs_set_i32(h, "port", cfg.port);
    if (err == ESP_OK) err = nvs_commit(h);
    nvs_close(h);
    return err;
}

static void forget_settings(void)
{
    nvs_handle_t h;
    if (nvs_open("bw", NVS_READWRITE, &h) == ESP_OK) {
        nvs_erase_all(h);
        nvs_commit(h);
        nvs_close(h);
    }
}

// ── what the screen shows ───────────────────────────────────────────────────────

static volatile int wifi_state; // 0 off, 1 connecting, 2 connected
static volatile int wifi_reason; // why it last dropped (wifi_err_reason_t), 0 if none
static volatile bool mqtt_up;
static volatile int rep_waiting = -1, rep_required;
static volatile bool rep_published = true;
static volatile int beeps_due;
static char rep_day[12];

// ── provisioning over USB serial ────────────────────────────────────────────────
// The browser writes one line, `BW:{"cmd":"provision",...}`; the answer is a
// line of its own, `BW:{"ok":...}`, among the log.

static void reply(bool ok, const char *error)
{
    if (ok) printf("\nBW:{\"ok\":true,\"firmware\":\"%s\"}\n", FW_VERSION);
    else printf("\nBW:{\"ok\":false,\"error\":\"%s\"}\n", error);
    fflush(stdout);
}

static void provision(const char *js)
{
    char cmd[16];
    if (!json_str(js, "cmd", cmd, sizeof(cmd)) || strcmp(cmd, "provision") != 0) {
        reply(false, "unknown command");
        return;
    }
    if (!json_str(js, "ssid", cfg.ssid, sizeof(cfg.ssid)) || !cfg.ssid[0]) {
        reply(false, "no Wi-Fi name");
        return;
    }
    if (!json_str(js, "pass", cfg.pass, sizeof(cfg.pass))) cfg.pass[0] = 0;
    if (!json_str(js, "id", cfg.id, sizeof(cfg.id)) || !json_str(js, "secret", cfg.secret, sizeof(cfg.secret)) ||
        !json_str(js, "host", cfg.host, sizeof(cfg.host))) {
        reply(false, "missing id, secret or host");
        return;
    }
    if (!json_str(js, "ca", cfg.ca, sizeof(cfg.ca))) cfg.ca[0] = 0;
    cfg.port = (int)json_num(js, "port", 8883);
    if (save_settings() != ESP_OK) {
        reply(false, "could not save the settings");
        return;
    }
    reply(true, NULL);
    screen("Bubble", "Claimed!", "Restarting...");
    vTaskDelay(pdMS_TO_TICKS(800));
    esp_restart();
}

static void serial_task(void *arg)
{
    static char line[6144];
    size_t len = 0;
    uint8_t buf[128];
    for (;;) {
        int n = uart_read_bytes(UART_NUM_0, buf, sizeof(buf), pdMS_TO_TICKS(100));
        for (int i = 0; i < n; i++) {
            char c = (char)buf[i];
            if (c == '\n' || c == '\r') {
                line[len] = 0;
                if (len > 3 && strncmp(line, "BW:", 3) == 0) provision(line + 3);
                len = 0;
            } else if (len + 1 < sizeof(line)) {
                line[len++] = c;
            } else {
                len = 0; // too long: not ours
            }
        }
    }
}

// ── MQTT ────────────────────────────────────────────────────────────────────────

static esp_mqtt_client_handle_t mqtt;
static char topic_in[64], topic_state[64];

static void on_mqtt(void *arg, esp_event_base_t base, int32_t id, void *data)
{
    esp_mqtt_event_handle_t e = data;
    switch ((esp_mqtt_event_id_t)id) {
    case MQTT_EVENT_CONNECTED: {
        mqtt_up = true;
        esp_mqtt_client_subscribe(mqtt, topic_in, 1);
        char hello[64];
        snprintf(hello, sizeof(hello), "{\"online\":true,\"firmware\":\"%s\"}", FW_VERSION);
        esp_mqtt_client_publish(mqtt, topic_state, hello, 0, 1, 0);
        ESP_LOGI(TAG, "connected to the broker as %s", cfg.id);
        break;
    }
    case MQTT_EVENT_DISCONNECTED:
        mqtt_up = false;
        break;
    case MQTT_EVENT_DATA: {
        char t[96], d[512];
        int tl = e->topic_len < (int)sizeof(t) - 1 ? e->topic_len : (int)sizeof(t) - 1;
        int dl = e->data_len < (int)sizeof(d) - 1 ? e->data_len : (int)sizeof(d) - 1;
        memcpy(t, e->topic, tl);
        t[tl] = 0;
        memcpy(d, e->data, dl);
        d[dl] = 0;
        size_t n = strlen(t);
        if (n >= 10 && strcmp(t + n - 10, "/in/report") == 0) {
            rep_published = json_bool(d, "published");
            rep_waiting = (int)json_num(d, "waiting", 0);
            rep_required = (int)json_num(d, "required", 0);
            if (!json_str(d, "day", rep_day, sizeof(rep_day))) rep_day[0] = 0;
            if (json_bool(d, "beep") && !rep_published) beeps_due = 3;
        } else if (n >= 8 && strcmp(t + n - 8, "/in/beep") == 0) {
            beeps_due = 2;
        }
        break;
    }
    case MQTT_EVENT_ERROR:
        ESP_LOGW(TAG, "MQTT error");
        break;
    default:
        break;
    }
}

static void mqtt_start(void)
{
    if (mqtt) return; // it reconnects by itself
    static char uri[96];
    snprintf(uri, sizeof(uri), "mqtts://%s:%d", cfg.host, cfg.port);
    snprintf(topic_in, sizeof(topic_in), "bw/%s/in/#", cfg.id);
    snprintf(topic_state, sizeof(topic_state), "bw/%s/out/state", cfg.id);
    esp_mqtt_client_config_t c = {
        .broker.address.uri = uri,
        .credentials.username = cfg.id,
        .credentials.client_id = cfg.id,
        .credentials.authentication.password = cfg.secret,
        .session.keepalive = 30,
        .session.last_will.topic = topic_state,
        .session.last_will.msg = "{\"online\":false}",
        .session.last_will.qos = 1,
    };
    if (cfg.ca[0]) {
        // The instance's own CA, given at the claim: it alone is trusted. It is
        // private to the instance, so the name is not checked on top of it
        // (a dev broker is reached by its LAN address).
        c.broker.verification.certificate = cfg.ca;
        c.broker.verification.skip_cert_common_name_check = true;
    } else {
        c.broker.verification.crt_bundle_attach = esp_crt_bundle_attach; // a public certificate
    }
    mqtt = esp_mqtt_client_init(&c);
    esp_mqtt_client_register_event(mqtt, ESP_EVENT_ANY_ID, on_mqtt, NULL);
    esp_mqtt_client_start(mqtt);
}

// ── Wi-Fi ───────────────────────────────────────────────────────────────────────

static void on_wifi(void *arg, esp_event_base_t base, int32_t id, void *data)
{
    if (base == WIFI_EVENT && id == WIFI_EVENT_STA_START) {
        wifi_state = 1;
        esp_wifi_connect();
    } else if (base == WIFI_EVENT && id == WIFI_EVENT_STA_DISCONNECTED) {
        wifi_event_sta_disconnected_t *d = data;
        wifi_reason = d->reason;
        ESP_LOGW(TAG, "Wi-Fi dropped, reason %d", d->reason);
        wifi_state = 1;
        esp_wifi_connect();
    } else if (base == IP_EVENT && id == IP_EVENT_STA_GOT_IP) {
        wifi_reason = 0;
        wifi_state = 2;
        mqtt_start();
    }
}

static void wifi_start(void)
{
    ESP_ERROR_CHECK(esp_netif_init());
    ESP_ERROR_CHECK(esp_event_loop_create_default());
    esp_netif_create_default_wifi_sta();
    wifi_init_config_t init = WIFI_INIT_CONFIG_DEFAULT();
    ESP_ERROR_CHECK(esp_wifi_init(&init));
    ESP_ERROR_CHECK(esp_event_handler_register(WIFI_EVENT, ESP_EVENT_ANY_ID, on_wifi, NULL));
    ESP_ERROR_CHECK(esp_event_handler_register(IP_EVENT, IP_EVENT_STA_GOT_IP, on_wifi, NULL));
    wifi_config_t w = {0};
    strncpy((char *)w.sta.ssid, cfg.ssid, sizeof(w.sta.ssid));
    strncpy((char *)w.sta.password, cfg.pass, sizeof(w.sta.password));
    // WPA2 or WPA3, with protected management frames when the network offers
    // them: an access point that requires them refuses at the auth step.
    w.sta.threshold.authmode = cfg.pass[0] ? WIFI_AUTH_WPA2_PSK : WIFI_AUTH_OPEN;
    w.sta.pmf_cfg.capable = true;
    w.sta.pmf_cfg.required = false;
    w.sta.sae_pwe_h2e = WPA3_SAE_PWE_BOTH;
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_STA));
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_STA, &w));
    ESP_ERROR_CHECK(esp_wifi_start());
}

// ── main ────────────────────────────────────────────────────────────────────────

static void render(void)
{
    char a[24], b[24];
    if (!configured) {
        screen("Bubble", "Not set up yet", "Settings > Devices");
    } else if (wifi_state != 2) {
        // Why it keeps failing, in words, once it has failed.
        const char *why = cfg.ssid;
        switch (wifi_reason) {
        case 0: break;
        case WIFI_REASON_NO_AP_FOUND: why = "network not found"; break;
        case WIFI_REASON_AUTH_FAIL:
        case WIFI_REASON_4WAY_HANDSHAKE_TIMEOUT:
        case WIFI_REASON_HANDSHAKE_TIMEOUT: why = "wrong password?"; break;
        default: snprintf(b, sizeof(b), "refused (%d)", wifi_reason); why = b;
        }
        screen("Bubble", "Wi-Fi...", why);
    } else if (!mqtt_up) {
        screen("Bubble", "Connecting...", cfg.host);
    } else if (!rep_published && rep_waiting > 0) {
        snprintf(a, sizeof(a), "%d", rep_waiting);
        snprintf(b, sizeof(b), "%d required", rep_required);
        screen(a, rep_waiting == 1 ? "question waits" : "questions wait", rep_required ? b : "Report ready");
    } else if (!rep_published && rep_waiting == 0) {
        screen("Report", "ready to publish", rep_day);
    } else {
        screen("Bubble", "All clear", "No Report waiting");
    }
}

void app_main(void)
{
    esp_err_t err = nvs_flash_init();
    if (err == ESP_ERR_NVS_NO_FREE_PAGES || err == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        ESP_ERROR_CHECK(nvs_flash_erase());
        err = nvs_flash_init();
    }
    ESP_ERROR_CHECK(err);

    i2c_master_bus_config_t bus_cfg = {
        .clk_source = I2C_CLK_SRC_DEFAULT, .glitch_ignore_cnt = 7, .i2c_port = I2C_NUM_0,
        .sda_io_num = PIN_SDA, .scl_io_num = PIN_SCL, .flags.enable_internal_pullup = true,
    };
    ESP_ERROR_CHECK(i2c_new_master_bus(&bus_cfg, &bus));
    buzzer_init();
    gpio_config_t btn = {.pin_bit_mask = 1ULL << PIN_BUTTON, .mode = GPIO_MODE_INPUT, .pull_up_en = GPIO_PULLUP_ENABLE};
    ESP_ERROR_CHECK(gpio_config(&btn));
    gpio_config_t led = {.pin_bit_mask = 1ULL << PIN_LED, .mode = GPIO_MODE_OUTPUT};
    ESP_ERROR_CHECK(gpio_config(&led));

    // The serial port is also the log: the driver reads what the browser writes.
    ESP_ERROR_CHECK(uart_driver_install(UART_NUM_0, 8192, 0, 0, NULL, 0));
    xTaskCreate(serial_task, "provision", 4096, NULL, 5, NULL);

    load_settings();
    ESP_LOGI(TAG, "Bubble collector %s, %s", FW_VERSION, configured ? "set up" : "waiting to be claimed");
    if (configured) wifi_start();

    int held_ms = 0;
    TickType_t next = 0;
    for (;;) {
        bool down = gpio_get_level(PIN_BUTTON) == 0;
        if (down) {
            held_ms += 10;
            if (held_ms == 5000) {
                screen("Reset", "Settings forgotten", "Restarting...");
                forget_settings();
                tone(400);
                vTaskDelay(pdMS_TO_TICKS(800));
                esp_restart();
            }
        } else {
            if (held_ms >= 30 && held_ms < 5000) beeps_due = 0; // a short press silences
            held_ms = 0;
        }
        if (beeps_due > 0) {
            beeps_due--;
            tone(120);
            vTaskDelay(pdMS_TO_TICKS(120));
            tone(120);
            vTaskDelay(pdMS_TO_TICKS(500));
        }
        if ((int32_t)(xTaskGetTickCount() - next) >= 0) {
            next = xTaskGetTickCount() + pdMS_TO_TICKS(500);
            render();
            gpio_set_level(PIN_LED, !rep_published && rep_waiting >= 0);
        }
        vTaskDelay(pdMS_TO_TICKS(10));
    }
}
